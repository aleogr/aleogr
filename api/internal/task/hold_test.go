package task

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/aleogr/aleogr/api/internal/family"
)

// about registers a kind of one step that waits, on whatever its input
// says it is about.
func about(b *bench) {
	b.engine.Register("about", Kind{Plan: func(input json.RawMessage) (Plan, error) {
		var in struct{ Project, Environment string }
		if err := json.Unmarshal(input, &in); err != nil {
			return Plan{}, err
		}
		return Plan{Name: "Something", Project: in.Project, Environment: in.Environment, Steps: []StepDef{{Name: "Wait",
			Do: func(context.Context, *Run) (Result, error) { return Result{Wait: time.Second}, nil }}}}, nil
	}})
}

func (b *bench) try(input string) (Task, error) {
	return b.engine.Start(context.Background(), "about", json.RawMessage(input), nil)
}

func TestOneTaskAtATimeForWhatItHolds(t *testing.T) {
	const uat = `{"project":"loja","environment":"uat"}`
	for name, c := range map[string]struct {
		first, second string
		held          bool
	}{
		"the same environment":               {uat, uat, true},
		"another environment":                {uat, `{"project":"loja","environment":"dev"}`, false},
		"the project over its environment":   {uat, `{"project":"loja"}`, true},
		"an environment of the held project": {`{"project":"loja"}`, uat, true},
		"another project":                    {uat, `{"project":"acme","environment":"uat"}`, false},
		"the shared platform":                {`{"project":"shared"}`, `{"project":"shared"}`, true},
		"about nothing":                      {`{}`, `{}`, false},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			about(b)
			first, err := b.try(c.first)
			if err != nil {
				t.Fatal(err)
			}
			_, err = b.try(c.second)
			var held *Held
			if errors.As(err, &held) != c.held {
				t.Fatalf("the second task: %v", err)
			}
			if c.held && held.By.ID != first.ID {
				t.Errorf("held by %+v", held.By)
			}
			if tasks, _ := b.engine.List(context.Background(), 0); c.held && len(tasks) != 1 {
				t.Errorf("the refused task was written: %+v", tasks)
			}
		})
	}
}

func TestAStoppedTaskHoldsUntilItIsGivenUp(t *testing.T) {
	b := newBench(t)
	about(b)
	first := b.start(`{"fail":1}`) // about dev of loja
	_ = b.deliver()
	const dev = `{"project":"loja","environment":"dev"}`
	var held *Held
	if _, err := b.try(dev); !errors.As(err, &held) || held.By.ID != first.ID {
		t.Fatalf("with a stopped task on it: %v", err)
	}
	stoppedAt := *b.get(first.ID).Ended
	b.now = b.now.Add(time.Hour)
	if _, err := b.engine.GiveUp(context.Background(), first.ID); err != nil {
		t.Fatal(err)
	}
	given := b.get(first.ID)
	if given.State != GivenUp || given.Access != "" || len(given.Notes) != 0 || !given.Ended.Equal(stoppedAt) || given.Reason == "" {
		t.Errorf("given up: %+v", given)
	}
	if _, err := b.try(dev); err != nil {
		t.Errorf("after giving up: %v", err)
	}
	if _, err := b.engine.Continue(context.Background(), first.ID, nil); err != ErrNotStopped {
		t.Errorf("continuing a task given up: %v", err)
	}
	if _, err := b.engine.GiveUp(context.Background(), first.ID); err != ErrNotStopped {
		t.Errorf("giving it up again: %v", err)
	}
}

func TestATaskThatRunsIsNotGivenUp(t *testing.T) {
	b := newBench(t)
	first := b.start(`{}`)
	if _, err := b.engine.GiveUp(context.Background(), first.ID); err != ErrNotStopped {
		t.Fatalf("giving up: %v", err)
	}
}

func TestATaskTheQueueLostHoldsNothingAfterADay(t *testing.T) {
	b := newBench(t)
	about(b)
	const uat = `{"project":"loja","environment":"uat"}`
	if _, err := b.try(uat); err != nil {
		t.Fatal(err)
	}
	b.now = b.now.Add(23 * time.Hour)
	var held *Held
	if _, err := b.try(uat); !errors.As(err, &held) {
		t.Fatalf("within the day: %v", err)
	}
	b.now = b.now.Add(2 * time.Hour)
	if _, err := b.try(uat); err != nil {
		t.Fatalf("after the day: %v", err)
	}
}

// twin writes a rival in the notebook at the very moment a task is created.
type twin struct {
	*Memory
	rival *Task
}

func (s *twin) Create(ctx context.Context, t Task) error {
	if s.rival != nil {
		if err := s.Memory.Create(ctx, *s.rival); err != nil {
			return err
		}
		s.rival = nil
	}
	return s.Memory.Create(ctx, t)
}

func TestOfTwoTasksStartedAtTheSameMomentTheOneThatSeesTheOtherWithdraws(t *testing.T) {
	b := newBench(t)
	about(b)
	rival := Task{ID: "rival", Name: "Rival", Project: "loja", Environment: "uat", State: Running, Started: b.now,
		Steps: []Step{{Name: "Wait", State: ToCome}}}
	b.engine.store = &twin{Memory: b.store, rival: &rival}
	var held *Held
	if _, err := b.try(`{"project":"loja","environment":"uat"}`); !errors.As(err, &held) || held.By.ID != "rival" {
		t.Fatalf("started beside the other: %v", err)
	}
	if len(b.queue) != 0 {
		t.Error("the withdrawn task was put in the queue")
	}
	for _, got := range func() []Task { l, _ := b.store.List(context.Background(), 0); return l }() {
		if got.ID != "rival" && (got.State != GivenUp || got.Access != "") {
			t.Errorf("the withdrawn task: %+v", got)
		}
	}
}

func TestContinueWaitsForATaskThatRunsOnTheSameThing(t *testing.T) {
	// Two stopped tasks on one environment, from before this rule.
	b := newBench(t)
	at := b.now
	for _, id := range []string{"one", "two"} {
		_ = b.store.Create(context.Background(), Task{ID: id, Kind: "three", Project: "loja", Environment: "dev", State: Stopped,
			Input: json.RawMessage(`{}`), Started: at, Ended: &at, Steps: []Step{{State: StepStopped}, {State: ToCome}, {State: ToCome}}})
	}
	lent := map[string]family.Access{"github": {Token: "lent"}}
	if _, err := b.engine.Continue(context.Background(), "one", lent); err != nil {
		t.Fatalf("beside another that is stopped: %v", err)
	}
	var held *Held
	if _, err := b.engine.Continue(context.Background(), "two", lent); !errors.As(err, &held) || held.By.ID != "one" {
		t.Fatalf("beside another that runs: %v", err)
	}
}
