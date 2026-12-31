package task

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/seal"
)

// bench is an engine with a notebook in memory, a clock moved by hand and a
// queue that keeps the calls until the test delivers them.
type bench struct {
	t      *testing.T
	now    time.Time
	store  *Memory
	engine *Engine
	queue  []call
	refuse bool // the queue takes nothing
	saw    []string
}

type call struct {
	id    string
	at    int
	after time.Duration
}

func (b *bench) Wake(_ context.Context, id string, at int, after time.Duration) error {
	if b.refuse {
		return errors.New("queue unavailable")
	}
	b.queue = append(b.queue, call{id, at, after})
	return nil
}

func newBench(t *testing.T) *bench {
	b := &bench{t: t, now: time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC), store: NewMemory()}
	b.engine = New(b.store, b, seal.New([]byte("a key only for this test, 32 bytes long")), func() time.Time { return b.now })
	b.engine.Register("three", Kind{Needs: []Need{{Vendor: "github"}}, Plan: func(input json.RawMessage) (Plan, error) {
		var in struct {
			Fail  int  `json:"fail"`
			Waits bool `json:"waits"`
		}
		if err := json.Unmarshal(input, &in); err != nil {
			return Plan{}, err
		}
		step := func(n int) StepDef {
			return StepDef{Name: "Step " + string(rune('0'+n)), Vendor: "github", Do: func(_ context.Context, run *Run) (Result, error) {
				a, err := run.Access(Need{Vendor: "github"})
				if err != nil {
					return Result{}, err
				}
				b.saw = append(b.saw, a.Token)
				if in.Fail == n && run.Task.Continued == 0 {
					return Result{}, &family.Error{Kind: family.Refused, Detail: "no"}
				}
				if in.Waits && n == 2 && run.Note("asked") == "" {
					run.SetNote("asked", "yes")
					return Result{Wait: 30 * time.Second}, nil
				}
				return Result{Made: []Item{{Name: "item " + string(rune('0'+n))}}}, nil
			}}
		}
		return Plan{Name: "Three steps", Project: "loja", Environment: "dev", Steps: []StepDef{step(1), step(2), step(3)}}, nil
	}})
	return b
}

// deliver makes the oldest call of the queue.
func (b *bench) deliver() error {
	b.t.Helper()
	if len(b.queue) == 0 {
		b.t.Fatal("the queue is empty")
	}
	c := b.queue[0]
	b.queue = b.queue[1:]
	return b.engine.Advance(context.Background(), c.id, c.at)
}

func (b *bench) start(input string) Task {
	b.t.Helper()
	task, err := b.engine.Start(context.Background(), "three", json.RawMessage(input), map[string]family.Access{"github": {Token: "lent"}})
	if err != nil {
		b.t.Fatal(err)
	}
	return task
}

func (b *bench) get(id string) Task {
	b.t.Helper()
	task, err := b.engine.Get(context.Background(), id)
	if err != nil {
		b.t.Fatal(err)
	}
	return task
}

func TestATaskGoesStepByStepToTheEnd(t *testing.T) {
	b := newBench(t)
	task := b.start(`{}`)
	if task.State != Running || len(task.Steps) != 3 || len(b.queue) != 1 {
		t.Fatalf("started as %+v with %d calls", task, len(b.queue))
	}
	for i := 0; i < 3; i++ {
		if err := b.deliver(); err != nil {
			t.Fatal(err)
		}
		b.now = b.now.Add(time.Second)
	}
	done := b.get(task.ID)
	if done.State != Done || done.Ended == nil || len(b.queue) != 0 {
		t.Fatalf("ended as %+v with %d calls", done, len(b.queue))
	}
	for i, s := range done.Steps {
		if s.State != StepDone || len(s.Made) != 1 || s.Started == nil || s.Ended == nil {
			t.Errorf("step %d: %+v", i, s)
		}
	}
	if strings.Join(b.saw, ",") != "lent,lent,lent" {
		t.Errorf("the steps saw %v", b.saw)
	}
	if done.Access != "" {
		t.Error("a task that ended still carries an access")
	}
}

func TestTheAccessIsSealedInTheNotebook(t *testing.T) {
	b := newBench(t)
	task := b.start(`{}`)
	kept := b.get(task.ID)
	if kept.Access == "" || strings.Contains(kept.Access, "lent") {
		t.Fatalf("the notebook keeps the access as %q", kept.Access)
	}
	shown, _ := json.Marshal(kept.Shown())
	if strings.Contains(string(shown), kept.Access) || strings.Contains(string(shown), "input") {
		t.Errorf("the screen would receive %s", shown)
	}
}

func TestAStepThatFailsStopsTheTaskAndContinueGoesOn(t *testing.T) {
	b := newBench(t)
	task := b.start(`{"fail":2}`)
	_ = b.deliver()
	if err := b.deliver(); err != nil {
		t.Fatal(err)
	}
	stopped := b.get(task.ID)
	if stopped.State != Stopped || stopped.At != 1 || stopped.Steps[1].State != StepStopped || stopped.Steps[1].Detail == "" {
		t.Fatalf("stopped as %+v", stopped)
	}
	if stopped.Reason == "" || stopped.Access != "" || stopped.Ended == nil || len(b.queue) != 0 {
		t.Fatalf("reason %q, access %q, %d calls", stopped.Reason, stopped.Access, len(b.queue))
	}
	if stopped.Steps[0].State != StepDone || stopped.Steps[2].State != ToCome {
		t.Errorf("the other steps: %+v", stopped.Steps)
	}

	if _, err := b.engine.Continue(context.Background(), task.ID, map[string]family.Access{"github": {Token: "again"}}); err != nil {
		t.Fatal(err)
	}
	if again := b.get(task.ID).Steps[1]; again.Started != nil || again.Ended != nil {
		t.Errorf("the step that goes on kept its times: the wait for the operator would count as its own: %+v", again)
	}
	_ = b.deliver()
	_ = b.deliver()
	done := b.get(task.ID)
	if done.State != Done || done.Continued != 1 || done.Reason != "" {
		t.Fatalf("after continuing: %+v", done)
	}
	if got := strings.Join(b.saw, ","); got != "lent,lent,again,again" {
		t.Errorf("the steps saw %s: a step that was done ran again, or the access was not taken again", got)
	}
	if done.Idle != 0 {
		t.Errorf("continued at once, it says it was idle for %d seconds", done.Idle)
	}
	if _, err := b.engine.Continue(context.Background(), task.ID, nil); err != ErrNotStopped {
		t.Errorf("continuing a task that is done: %v", err)
	}
}

func TestATaskKeepsHowLongItWasStoppedEachTime(t *testing.T) {
	b := newBench(t)
	task := b.start(`{}`)
	for _, hours := range []time.Duration{9, 2} {
		b.engine.stop(context.Background(), task.ID, "stopped by the test")
		b.now = b.now.Add(hours * time.Hour)
		if _, err := b.engine.Continue(context.Background(), task.ID, map[string]family.Access{"github": {Token: "again"}}); err != nil {
			t.Fatal(err)
		}
		b.now = b.now.Add(time.Minute)
	}
	if got := b.get(task.ID).Idle; got != 11*60*60 {
		t.Errorf("idle for %d seconds, want the 9 and the 2 hours", got)
	}
}

func TestAStepThatWaitsIsCalledAgainLater(t *testing.T) {
	b := newBench(t)
	task := b.start(`{"waits":true}`)
	_ = b.deliver()
	_ = b.deliver()
	if len(b.queue) != 1 || b.queue[0].at != 1 || b.queue[0].after != 30*time.Second {
		t.Fatalf("the queue holds %+v", b.queue)
	}
	waiting := b.get(task.ID)
	if waiting.State != Running || waiting.Steps[1].State != StepRunning || !waiting.Lease.IsZero() {
		t.Fatalf("while waiting: %+v", waiting)
	}
	_ = b.deliver()
	_ = b.deliver()
	if done := b.get(task.ID); done.State != Done || len(done.Steps[1].Made) != 1 {
		t.Fatalf("ended as %+v", done)
	}
}

func TestACallThatComesTwiceOrLateDoesNothing(t *testing.T) {
	b := newBench(t)
	task := b.start(`{}`)
	first := b.queue[0]
	_ = b.deliver()
	if err := b.engine.Advance(context.Background(), first.id, first.at); err != nil {
		t.Fatal(err)
	}
	if len(b.saw) != 1 || len(b.queue) != 1 {
		t.Fatalf("a late call did something: saw %v, %d calls", b.saw, len(b.queue))
	}
	if err := b.engine.Advance(context.Background(), "20260101t000000-none", 0); err != nil {
		t.Errorf("a call for a task that is not in the notebook: %v", err)
	}
	_ = task
}

func TestAStepBeingWorkedOnIsNotTakenTwice(t *testing.T) {
	b := newBench(t)
	task := b.start(`{}`)
	// A call that died after taking the step leaves the lease behind.
	kept, version, _ := b.store.Get(context.Background(), task.ID)
	kept.Lease = b.now
	_ = b.store.Update(context.Background(), kept, version)

	if err := b.deliver(); err != ErrBusy {
		t.Fatalf("a second call while the first works: %v", err)
	}
	if len(b.saw) != 0 {
		t.Fatal("the step ran twice at once")
	}
	b.now = b.now.Add(leaseFor + time.Second)
	if err := b.engine.Advance(context.Background(), task.ID, 0); err != nil {
		t.Fatal(err)
	}
	if len(b.saw) != 1 {
		t.Error("the step left by a call that died was not taken over")
	}
}

func TestAQueueThatRefusesStopsTheTask(t *testing.T) {
	b := newBench(t)
	task := b.start(`{}`)
	b.refuse = true
	if err := b.deliver(); err != nil {
		t.Fatal(err)
	}
	stopped := b.get(task.ID)
	if stopped.State != Stopped || !strings.Contains(stopped.Reason, "queue") || stopped.Access != "" {
		t.Fatalf("with a queue that refuses: %+v", stopped)
	}
	if _, err := b.engine.Start(context.Background(), "three", json.RawMessage(`{}`), nil); err == nil {
		t.Error("a task started with a queue that takes nothing")
	}
}

func TestErasingTheNotebookLeavesNothingToGoOnWith(t *testing.T) {
	b := newBench(t)
	b.start(`{}`)
	b.store.Erase()
	if err := b.deliver(); err != nil {
		t.Fatal(err)
	}
	if list, _ := b.engine.List(context.Background(), 10); len(list) != 0 {
		t.Errorf("after erasing: %+v", list)
	}
}

func TestWhatCannotBeLaidOutIsNotStarted(t *testing.T) {
	b := newBench(t)
	if _, err := b.engine.Start(context.Background(), "unknown", nil, nil); !errors.Is(err, ErrBadInput) {
		t.Errorf("an unknown kind: %v", err)
	}
	if _, err := b.engine.Start(context.Background(), "three", json.RawMessage(`not json`), nil); !errors.Is(err, ErrBadInput) {
		t.Errorf("an input that is not valid: %v", err)
	}
}

func TestTheNewestTasksComeFirst(t *testing.T) {
	b := newBench(t)
	first := b.start(`{"fail":1}`)
	_ = b.deliver()
	if _, err := b.engine.GiveUp(context.Background(), first.ID); err != nil {
		t.Fatal(err)
	}
	b.now = b.now.Add(time.Minute)
	second := b.start(`{}`)
	list, err := b.engine.List(context.Background(), 1)
	if err != nil || len(list) != 1 || list[0].ID != second.ID {
		t.Fatalf("the list: %+v, %v", list, err)
	}
	if first.ID >= second.ID {
		t.Errorf("identifiers do not sort by time: %s, %s", first.ID, second.ID)
	}
}

func TestAnAccessRaisedForATaskIsGivenBackWhenItEndsOrStops(t *testing.T) {
	b := newBench(t)
	var back []string
	b.engine.SetRelease(func(_ context.Context, access map[string]family.Access) {
		for key, a := range access {
			back = append(back, key+"="+a.Token)
		}
	})
	both := func(token string) map[string]family.Access {
		return map[string]family.Access{"github": {Token: "reads"}, "github write": {Token: token}}
	}
	task, err := b.engine.Start(context.Background(), "three", json.RawMessage(`{"fail":2}`), both("first"), "github write")
	if err != nil {
		t.Fatal(err)
	}
	_ = b.deliver()
	if len(back) != 0 {
		t.Fatalf("given back while running: %v", back)
	}
	_ = b.deliver()
	if got := strings.Join(back, ","); got != "github write=first" {
		t.Fatalf("when it stopped: %s", got)
	}
	if shown := b.get(task.ID).Shown(); len(shown.GiveBack) != 1 || shown.Access != "" {
		t.Fatalf("shown: %+v", shown)
	}
	if _, err := b.engine.Continue(context.Background(), task.ID, both("second"), "github write"); err != nil {
		t.Fatal(err)
	}
	_ = b.deliver()
	_ = b.deliver()
	if got := strings.Join(back, ","); got != "github write=first,github write=second" || b.get(task.ID).State != Done {
		t.Fatalf("when it ended: %s", got)
	}

	// One the operator raised by hand stays as it is.
	back = nil
	other, _ := b.engine.Start(context.Background(), "three", json.RawMessage(`{}`), both("by hand"))
	for range 3 {
		_ = b.deliver()
	}
	if b.get(other.ID).State != Done || len(back) != 0 {
		t.Fatalf("given back: %v", back)
	}
}
