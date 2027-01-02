package task

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/seal"
)

const (
	// A step is given this long. It is under the time the service has to
	// answer one call.
	stepTime = 4 * time.Minute
	// A step being worked on for longer than this was left by a call that
	// died: the next call takes it over.
	leaseFor = 5 * time.Minute
	// The name under which a task's access is sealed.
	accessSeal = "task access"
	// A task that runs and shows no step for this long was lost by the
	// queue: it stops holding what it is about.
	lostAfter = 24 * time.Hour
)

// Engine starts, continues and advances tasks.
type Engine struct {
	store  Store
	waker  Waker
	sealer *seal.Sealer
	now    func() time.Time
	kinds  map[string]Kind
	// release gives back, at the vendor, the accesses raised for a task.
	release func(ctx context.Context, access map[string]family.Access)
}

// New returns an engine over a notebook and a waker.
func New(store Store, waker Waker, sealer *seal.Sealer, now func() time.Time) *Engine {
	if now == nil {
		now = time.Now
	}
	return &Engine{store: store, waker: waker, sealer: sealer, now: now, kinds: map[string]Kind{}}
}

// Register makes a kind of task known.
func (e *Engine) Register(name string, k Kind) { e.kinds[name] = k }

// Kind returns a kind of task by its name.
func (e *Engine) Kind(name string) (Kind, bool) {
	k, ok := e.kinds[name]
	return k, ok
}

// SetWaker changes who wakes the service; for a waker that needs the engine.
func (e *Engine) SetWaker(w Waker) { e.waker = w }

// SetRelease tells how an access raised for a task is given back at its
// vendor. It is called when such a task ends or stops, after the notebook
// was written.
func (e *Engine) SetRelease(release func(ctx context.Context, access map[string]family.Access)) {
	e.release = release
}

// raised opens, from a task that is ending, the accesses to give back.
func (e *Engine) raised(t *Task) map[string]family.Access {
	if len(t.GiveBack) == 0 || t.Access == "" {
		return nil
	}
	all, back := map[string]family.Access{}, map[string]family.Access{}
	if e.sealer.Open(accessSeal, t.Access, &all) != nil {
		return nil
	}
	for _, key := range t.GiveBack {
		if a, ok := all[key]; ok {
			back[key] = a
		}
	}
	return back
}

// ended writes a task that ended or stopped, without its access, and
// gives back what was raised for it.
func (e *Engine) ended(ctx context.Context, t Task, version string) error {
	back := e.raised(&t)
	t.Access = ""
	if err := e.store.Update(ctx, t, version); err != nil {
		return err
	}
	if e.release != nil && len(back) > 0 {
		e.release(ctx, back)
	}
	return nil
}

// touch tells whether two tasks are about the same thing: the same
// environment, or a project and one of its environments. The shared
// platform is a project of its own here.
func touch(a, b Task) bool {
	return a.Project != "" && a.Project == b.Project &&
		(a.Environment == b.Environment || a.Environment == "" || b.Environment == "")
}

// lost tells whether a task that says it runs was left by the queue.
func (e *Engine) lost(t Task) bool {
	last := t.Started
	for _, s := range t.Steps {
		for _, at := range []*time.Time{s.Started, s.Ended} {
			if at != nil && at.After(last) {
				last = *at
			}
		}
	}
	return t.State == Running && e.now().Sub(last) > lostAfter
}

// free answers a *Held when another task holds what t is about. One that
// is stopped holds it too, until it is continued or given up; running asks
// only about the ones that run.
func (e *Engine) free(ctx context.Context, t Task, running bool) error {
	if t.Project == "" {
		return nil
	}
	open, err := e.store.Open(ctx)
	if err != nil {
		return err
	}
	for _, other := range open {
		if other.ID != t.ID && touch(t, other) && !e.lost(other) && (!running || other.State == Running) {
			return &Held{By: other}
		}
	}
	return nil
}

// Free answers a *Held when what a plan is about is held by a task.
func (e *Engine) Free(ctx context.Context, p Plan) error {
	return e.free(ctx, Task{Project: p.Project, Environment: p.Environment}, false)
}

// GiveUp ends a stopped task that will not be continued. Nothing is
// undone; what it held is free.
func (e *Engine) GiveUp(ctx context.Context, id string) (Task, error) {
	t, version, err := e.store.Get(ctx, id)
	if err != nil {
		return Task{}, err
	}
	if t.State != Stopped {
		return Task{}, ErrNotStopped
	}
	// Ended stays when it stopped: that is how long it worked.
	t.State, t.Notes = GivenUp, nil
	return t, e.store.Update(ctx, t, version)
}

// withdraw gives up a task that was written and not started yet.
func (e *Engine) withdraw(ctx context.Context, id string) {
	t, version, err := e.store.Get(ctx, id)
	if err != nil {
		return
	}
	now := e.now().UTC()
	t.State, t.Reason, t.Ended = GivenUp, "Another task started on the same thing at the same moment. Nothing was done.", &now
	_ = e.ended(ctx, t, version)
}

// Start lays a task out, writes it in the notebook with the access it
// takes, and asks for its first step.
// giveBack names the accesses that were raised for it.
func (e *Engine) Start(ctx context.Context, kind string, input json.RawMessage, access map[string]family.Access, giveBack ...string) (Task, error) {
	k, ok := e.kinds[kind]
	if !ok {
		return Task{}, fmt.Errorf("%w: unknown kind of task", ErrBadInput)
	}
	plan, err := k.Plan(input)
	if err != nil {
		return Task{}, fmt.Errorf("%w: %v", ErrBadInput, err)
	}
	if len(plan.Steps) == 0 {
		return Task{}, fmt.Errorf("%w: nothing to do", ErrBadInput)
	}
	now := e.now().UTC()
	t := Task{ID: newID(now), Kind: kind, Name: plan.Name, Project: plan.Project, Environment: plan.Environment,
		State: Running, Started: now, Input: input, GiveBack: giveBack, Before: plan.Before, Stays: plan.Stays,
		Monthly: plan.Monthly, Cost: plan.Cost, CostNote: plan.CostNote}
	for _, s := range plan.Steps {
		t.Steps = append(t.Steps, Step{Name: s.Name, Vendor: s.Vendor, State: ToCome, Made: []Item{}})
	}
	if err := e.free(ctx, t, false); err != nil {
		return Task{}, err
	}
	if t.Access, err = e.sealer.Seal(accessSeal, access); err != nil {
		return Task{}, err
	}
	if err := e.store.Create(ctx, t); err != nil {
		return Task{}, err
	}
	// Asked again now that it is written: of two started at the same
	// moment, at least one sees the other here.
	if err := e.free(ctx, t, false); err != nil {
		e.withdraw(ctx, t.ID)
		return Task{}, err
	}
	if err := e.waker.Wake(ctx, t.ID, 0, 0); err != nil {
		e.stop(ctx, t.ID, "The queue did not take the first step: "+err.Error())
		return Task{}, err
	}
	return t, nil
}

// Continue puts a stopped task back to work, from the step where it
// stopped, with an access taken again.
func (e *Engine) Continue(ctx context.Context, id string, access map[string]family.Access, giveBack ...string) (Task, error) {
	t, version, err := e.store.Get(ctx, id)
	if err != nil {
		return Task{}, err
	}
	if t.State != Stopped {
		return Task{}, ErrNotStopped
	}
	if err := e.free(ctx, t, true); err != nil {
		return Task{}, err
	}
	if t.Access, err = e.sealer.Seal(accessSeal, access); err != nil {
		return Task{}, err
	}
	if t.Ended != nil {
		t.Idle += int64(e.now().Sub(*t.Ended) / time.Second)
	}
	t.State, t.Reason, t.Ended, t.Lease, t.GiveBack = Running, "", nil, time.Time{}, giveBack
	t.Continued++
	// The step starts again: the time it waited for the operator is not its own.
	t.Steps[t.At].State, t.Steps[t.At].Detail, t.Steps[t.At].Started, t.Steps[t.At].Ended = ToCome, "", nil, nil
	if err := e.store.Update(ctx, t, version); err != nil {
		return Task{}, err
	}
	if err := e.waker.Wake(ctx, t.ID, t.At, 0); err != nil {
		e.stop(ctx, t.ID, "The queue did not take the step: "+err.Error())
		return Task{}, err
	}
	return t, nil
}

// Get returns one task.
func (e *Engine) Get(ctx context.Context, id string) (Task, error) {
	t, _, err := e.store.Get(ctx, id)
	return t, err
}

// List returns the newest tasks first.
func (e *Engine) List(ctx context.Context, limit int) ([]Task, error) {
	return e.store.List(ctx, limit)
}

// Advance works on one step of a task: the one the call was made for. An
// error means the call should be made again later; nil, that there is
// nothing more for this call to do.
func (e *Engine) Advance(ctx context.Context, id string, at int) error {
	t, version, err := e.store.Get(ctx, id)
	if err == ErrNotFound {
		return nil // the notebook was erased: nothing to go on with
	}
	if err != nil {
		return err
	}
	if t.State != Running || t.At != at {
		return nil // a call that came late, or twice
	}
	now := e.now().UTC()
	if !t.Lease.IsZero() && now.Sub(t.Lease) < leaseFor {
		return ErrBusy
	}
	step := &t.Steps[at]
	t.Lease, step.State = now, StepRunning
	if step.Started == nil {
		step.Started = &now
	}
	if err := e.store.Update(ctx, t, version); err != nil {
		if err == ErrChanged {
			return ErrBusy // another call took the step
		}
		return err
	}

	result, err := e.do(ctx, &t, at)

	// The step may have taken long: the entry is read again for its
	// version, and written with what the step left.
	_, version, getErr := e.store.Get(ctx, id)
	if getErr != nil {
		return getErr
	}
	now = e.now().UTC()
	step = &t.Steps[at]
	t.Lease = time.Time{}
	switch {
	case err != nil:
		// What it made before it stopped is shown: nothing is undone.
		step.Made = append(step.Made, result.Made...)
		step.State, step.Detail, step.Ended = StepStopped, err.Error(), &now
		t.State, t.Reason, t.Ended = Stopped, reasonOf(step.Name, err), &now
		return e.ended(ctx, t, version)
	case result.Wait > 0:
		if err := e.store.Update(ctx, t, version); err != nil {
			return err
		}
		return e.wake(ctx, t.ID, at, result.Wait)
	}
	step.State, step.Ended = StepDone, &now
	step.Made = append(step.Made, result.Made...)
	t.At++
	if t.At == len(t.Steps) {
		t.At = len(t.Steps) - 1
		t.State, t.Ended, t.Notes = Done, &now, nil
		return e.ended(ctx, t, version)
	}
	if err := e.store.Update(ctx, t, version); err != nil {
		return err
	}
	return e.wake(ctx, t.ID, t.At, 0)
}

// do calls the step, with the access the task carries.
func (e *Engine) do(ctx context.Context, t *Task, at int) (Result, error) {
	k, ok := e.kinds[t.Kind]
	if !ok {
		return Result{}, fmt.Errorf("this kind of task is not known to this version of the console")
	}
	plan, err := k.Plan(t.Input)
	if err != nil || at >= len(plan.Steps) {
		return Result{}, fmt.Errorf("the task cannot be laid out again as it was")
	}
	run := &Run{Task: *t, access: map[string]family.Access{}}
	if err := e.sealer.Open(accessSeal, t.Access, &run.access); err != nil {
		return Result{}, &family.Error{Kind: family.NotConnected, Detail: "the access the task took cannot be read"}
	}
	ctx, cancel := context.WithTimeout(ctx, stepTime)
	defer cancel()
	result, err := safely(ctx, plan.Steps[at].Do, run)
	t.Notes = run.Task.Notes
	return result, err
}

// safely calls a step and turns a crash of its code into a stop.
func safely(ctx context.Context, do func(context.Context, *Run) (Result, error), run *Run) (result Result, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("the step failed inside the console: %v", r)
		}
	}()
	return do(ctx, run)
}

// wake asks for the next call. When the queue does not take it, the task
// stops, for the operator to continue it: otherwise nobody would.
func (e *Engine) wake(ctx context.Context, id string, at int, after time.Duration) error {
	var err error
	for try := 0; try < 3; try++ {
		if err = e.waker.Wake(ctx, id, at, after); err == nil {
			return nil
		}
	}
	e.stop(ctx, id, "The queue did not take the next step: "+err.Error())
	return nil
}

// stop marks a task as stopped, outside a step.
func (e *Engine) stop(ctx context.Context, id, reason string) {
	t, version, err := e.store.Get(ctx, id)
	if err != nil || t.State != Running {
		return
	}
	now := e.now().UTC()
	t.State, t.Reason, t.Lease, t.Ended = Stopped, reason, time.Time{}, &now
	t.Steps[t.At].State, t.Steps[t.At].Detail, t.Steps[t.At].Ended = StepStopped, reason, &now
	_ = e.ended(ctx, t, version)
}

// reasonOf says in one sentence why a task stopped.
func reasonOf(step string, err error) string {
	switch family.KindOf(err) {
	case family.Expired, family.NotConnected:
		return "The access the task took ended at \"" + step + "\". Continue takes it again."
	case family.NeedsWrite:
		return "\"" + step + "\" needs an access that can write."
	case family.MadeOutside:
		return "\"" + step + "\" found something made outside the console. Nothing was changed."
	case family.Refused:
		return "The vendor refused \"" + step + "\"."
	case family.TooManyCalls:
		return "The vendor asked to slow down at \"" + step + "\"."
	}
	return "\"" + step + "\" did not finish."
}

// newID returns an identifier that sorts by when the task started.
func newID(now time.Time) string {
	b := make([]byte, 4)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return now.Format("20060102t150405") + "-" + hex.EncodeToString(b)
}
