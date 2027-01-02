// Package task runs what the console does that takes more than a moment:
// a list of steps, one at a time, each written in the notebook as it
// happens (decisions 8 and 60). The service sleeps between its answers, so
// nothing runs by itself: a queue wakes the service once per step, and the
// tab may be closed meanwhile.
package task

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/aleogr/aleogr/api/internal/family"
)

// The states of a task.
const (
	Running = "running"
	Stopped = "stopped" // it needs the operator; nothing is undone by itself
	Done    = "done"
	// GivenUp: the operator will not continue it. What it made stays.
	GivenUp = "given up"
)

// The states of a step.
const (
	ToCome      = "to come"
	StepRunning = "running"
	StepDone    = "done"
	StepStopped = "stopped"
)

// Item is something a step made, named for the operator.
type Item struct {
	Name string `json:"name"`
	Kind string `json:"kind,omitempty"`
	Link string `json:"link,omitempty"` // its place in the console
}

// Line is one thing a task will do, as it is shown before it starts
// (docs/layout.md, "Before it starts"): what, where, and its cost.
type Line struct {
	What  string `json:"what"`
	Where string `json:"where"`
	// Cost is the amount, written; empty: it costs nothing.
	Cost string `json:"cost,omitempty"`
	// Now is the amount before the task, where the plan compares a month
	// now and after; Cost is then the one after.
	Now string `json:"now,omitempty"`
	// After is how the thing is once the task ends, and Now how it is
	// before, where a line is a change and not an amount.
	After string `json:"after,omitempty"`
	// Worst is the amount of a month when everything goes as far as it may;
	// Cost is then the one expected (docs/layout.md, "Launching").
	Worst string `json:"worst,omitempty"`
	// Back says, of what goes, whether it can come back; Until, of what
	// stays, for how long (docs/layout.md, "Removing").
	Back  string `json:"back,omitempty"`
	Until string `json:"until,omitempty"`
}

// Step is one step of a task, as the notebook keeps it.
type Step struct {
	Name    string     `json:"name"`
	Vendor  string     `json:"vendor,omitempty"`
	State   string     `json:"state"`
	Made    []Item     `json:"made"`
	Started *time.Time `json:"started,omitempty"`
	Ended   *time.Time `json:"ended,omitempty"`
	// Detail is what was answered when the step stopped; never a secret.
	Detail string `json:"detail,omitempty"`
}

// Task is one entry of the notebook.
type Task struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Name        string `json:"name"`
	Project     string `json:"project,omitempty"`
	Environment string `json:"environment,omitempty"`

	State     string     `json:"state"`
	Reason    string     `json:"reason,omitempty"` // why it stopped, in one sentence
	Steps     []Step     `json:"steps"`
	At        int        `json:"at"` // the step being done, from 0
	Started   time.Time  `json:"started"`
	Ended     *time.Time `json:"ended,omitempty"`
	Continued int        `json:"continued"`
	// Idle is for how many seconds it was stopped before it was continued,
	// all the times together: that time is not the task's own.
	Idle int64 `json:"idle,omitempty"`
	// Before is what was shown before it started.
	Before []Line `json:"before,omitempty"`
	// Stays is what a removal said would not go.
	Stays []Line `json:"stays,omitempty"`
	// Monthly is what was said the thing would cost each month, expected
	// and at worst; the last line is the total.
	Monthly []Line `json:"monthly,omitempty"`
	// Cost is the total that was shown with it, and CostNote where the
	// prices came from. Empty: the kind gave none.
	Cost     string `json:"cost,omitempty"`
	CostNote string `json:"costNote,omitempty"`
	// GiveBack names the accesses that were raised for this task: they are
	// given back at the vendor when it ends or stops.
	GiveBack []string `json:"giveBack,omitempty"`
	// AsksGuest: stopped, it forgot a guest a step to come would use.
	// Told to the screen and never kept.
	AsksGuest bool `json:"asksGuest,omitempty"`

	// What follows never leaves the service.

	Input json.RawMessage `json:"input,omitempty"`
	// Access is what the task took with it, sealed with the service's key.
	// It is there only while the task runs.
	Access string `json:"access,omitempty"`
	// Lease is since when a step is being worked on, so that two calls of
	// the queue never work on it together.
	Lease time.Time `json:"lease,omitzero"`
	// Notes is what a step remembers between two calls; never a secret.
	Notes map[string]string `json:"notes,omitempty"`
}

// Shown returns the task as the screen receives it: without its input, its
// access and its notes.
func (t Task) Shown() Task {
	t.Input, t.Access, t.Notes, t.Lease = nil, "", nil, time.Time{}
	return t
}

// Need is an access a kind of task takes with it.
type Need struct {
	Vendor string // the representative: github, gcp
	Write  bool
}

// Key names a need among the accesses a task carries.
func (n Need) Key() string {
	if n.Write {
		return n.Vendor + " write"
	}
	return n.Vendor
}

// Result is what a step answers when nothing went wrong.
type Result struct {
	Made []Item
	// Wait: the step is not over; call it again after this long.
	Wait time.Duration
}

// Run is what a step receives.
type Run struct {
	Task   Task
	access map[string]family.Access
}

// Access returns an access the task took with it.
func (r *Run) Access(n Need) (family.Access, error) {
	a, ok := r.access[n.Key()]
	if !ok {
		return family.Access{}, &family.Error{Kind: family.NotConnected, Detail: "the task did not take this access"}
	}
	return a, nil
}

// Note reads what a step remembered.
func (r *Run) Note(key string) string { return r.Task.Notes[key] }

// SetNote remembers a value until the task ends. Never a secret.
func (r *Run) SetNote(key, value string) {
	if r.Task.Notes == nil {
		r.Task.Notes = map[string]string{}
	}
	r.Task.Notes[key] = value
}

// StepDef is a step of a kind of task: its name and what it does. Do must
// be safe to repeat (docs/families.md): it may be called again after a
// call that did not finish.
type StepDef struct {
	Name   string
	Vendor string
	Do     func(ctx context.Context, run *Run) (Result, error)
	// Guest: the step uses the guest the task took with it. Stopped at it
	// or before it, the task asks for the guest again.
	Guest bool
}

// Plan is a task laid out from its input, before anything is done.
type Plan struct {
	Name        string
	Project     string
	Environment string
	// Before is what the task will create or change, for the operator to
	// see before it starts.
	Before []Line
	// Stays is, for a removal, what does not go.
	Stays []Line
	// Monthly is what the thing will cost each month once it is there,
	// expected and at worst, when the task itself costs nothing yet. The
	// last line is the total.
	Monthly []Line
	// Cost is what all of it costs, when it costs: shown under the lines.
	// CostNote says where the prices came from.
	Cost     string
	CostNote string
	Steps    []StepDef
	// Also is what this plan needs beyond what its kind always needs: an
	// access only some inputs ask for.
	Also []Need
	// Guest: the task takes the address of one guest with it, beside its
	// input and never inside it: it is someone's personal data, carried
	// sealed like an access and forgotten when the task ends.
	Guest bool
}

// TheGuest names, among what a task carries, the address of the guest.
var TheGuest = Need{Vendor: "guest"}

// Kind is a kind of task: what it needs and how it is laid out. Plan must
// answer the same for the same input, since it is asked again at each step.
type Kind struct {
	Needs []Need
	Plan  func(input json.RawMessage) (Plan, error)
}

// The errors of the notebook and of the engine.
var (
	ErrNotFound = errors.New("task: not found")
	// ErrChanged: the entry was written by someone else since it was read.
	ErrChanged = errors.New("task: changed meanwhile")
	// ErrBusy: the step is being worked on by another call; try later.
	ErrBusy = errors.New("task: the step is being worked on")
	// ErrBadInput: the task cannot be laid out from what was asked.
	ErrBadInput = errors.New("task: not a valid request")
	// ErrNotStopped: only a stopped task is continued.
	ErrNotStopped = errors.New("task: not stopped")
)

// Held says that another task holds what this one is about: only one works
// on an environment at a time (decision 75).
type Held struct{ By Task }

func (h *Held) Error() string {
	return "task: \"" + h.By.Name + "\" holds what this one is about"
}

// Store is the notebook. Erasing it loses nothing about the projects.
type Store interface {
	Create(ctx context.Context, t Task) error
	// Get returns the entry and its version, for Update.
	Get(ctx context.Context, id string) (Task, string, error)
	// Update writes the entry if it still is at that version.
	Update(ctx context.Context, t Task, version string) error
	// List returns the newest entries first.
	List(ctx context.Context, limit int) ([]Task, error)
	// Open returns every entry that runs or is stopped, however old, the
	// newest first.
	Open(ctx context.Context) ([]Task, error)
}

// Waker asks for the service to be called again for a step of a task.
type Waker interface {
	Wake(ctx context.Context, id string, at int, after time.Duration) error
}
