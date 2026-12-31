package firestore

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/aleogr/aleogr/api/internal/own"
	"github.com/aleogr/aleogr/api/internal/own/owntest"
	"github.com/aleogr/aleogr/api/internal/task"
)

func entry(id string, at time.Time) task.Task {
	return task.Task{ID: id, Kind: "test", Name: "A task", State: task.Running, Started: at,
		Steps: []task.Step{{Name: "One", State: task.ToCome, Made: []task.Item{}}}, Access: "sealed"}
}

func TestTheNotebookKeepsReadsAndUpdatesAnEntry(t *testing.T) {
	v := owntest.New(t)
	s := New(&own.Identity{BaseURL: v.Srv.URL}, v.Srv.URL)
	ctx := context.Background()
	at := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)

	if err := s.Create(ctx, entry("20260101t090000-a", at)); err != nil {
		t.Fatal(err)
	}
	got, version, err := s.Get(ctx, "20260101t090000-a")
	if err != nil || got.Name != "A task" || !got.Started.Equal(at) || got.Access != "sealed" || version == "" {
		t.Fatalf("read back %+v, version %q, %v", got, version, err)
	}

	got.State = task.Done
	if err := s.Update(ctx, got, version); err != nil {
		t.Fatal(err)
	}
	// The same version a second time: someone wrote meanwhile.
	if err := s.Update(ctx, got, version); err != task.ErrChanged {
		t.Fatalf("writing over a newer entry: %v", err)
	}
	again, _, _ := s.Get(ctx, "20260101t090000-a")
	if again.State != task.Done {
		t.Errorf("after the update: %+v", again)
	}
	if v.Tokens != 1 {
		t.Errorf("the service's own access was asked %d times", v.Tokens)
	}
}

func TestAnEntryThatIsNotThere(t *testing.T) {
	v := owntest.New(t)
	s := New(&own.Identity{BaseURL: v.Srv.URL}, v.Srv.URL)
	if _, _, err := s.Get(context.Background(), "none"); err != task.ErrNotFound {
		t.Errorf("reading: %v", err)
	}
}

func TestTheListComesNewestFirstAndAnEmptyNotebookIsEmpty(t *testing.T) {
	v := owntest.New(t)
	s := New(&own.Identity{BaseURL: v.Srv.URL}, v.Srv.URL)
	ctx := context.Background()
	if list, err := s.List(ctx, 10); err != nil || len(list) != 0 {
		t.Fatalf("an empty notebook: %+v, %v", list, err)
	}
	at := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	_ = s.Create(ctx, entry("20260101t090000-a", at))
	_ = s.Create(ctx, entry("20260101t100000-b", at.Add(time.Hour)))
	_ = s.Create(ctx, entry("20260101t110000-c", at.Add(2*time.Hour)))
	list, err := s.List(ctx, 2)
	if err != nil || len(list) != 2 || list[0].ID != "20260101t110000-c" || list[1].ID != "20260101t100000-b" {
		t.Fatalf("the list: %+v, %v", list, err)
	}
	v.Erase()
	if list, _ := s.List(ctx, 10); len(list) != 0 {
		t.Errorf("after erasing: %+v", list)
	}
}

func TestTheTasksThatHoldSomethingAreFoundHoweverOld(t *testing.T) {
	v := owntest.New(t)
	s := New(&own.Identity{BaseURL: v.Srv.URL}, v.Srv.URL)
	ctx := context.Background()
	at := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	for id, state := range map[string]string{"a": task.Running, "b": task.Stopped, "c": task.Done, "d": task.GivenUp} {
		e := entry("20260101t090000-"+id, at)
		e.State = state
		if err := s.Create(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	open, err := s.Open(ctx)
	if err != nil || len(open) != 2 || open[0].State != task.Stopped || open[1].State != task.Running {
		t.Fatalf("the open tasks: %+v, %v", open, err)
	}
}

func TestAVendorThatDoesNotAnswerIsSaidWithoutTheRequest(t *testing.T) {
	v := owntest.New(t)
	s := New(&own.Identity{BaseURL: v.Srv.URL}, v.Srv.URL)
	v.Down = true
	err := s.Create(context.Background(), entry("20260101t090000-a", time.Now()))
	if err == nil || !strings.Contains(err.Error(), "503") || strings.Contains(err.Error(), "sealed") {
		t.Errorf("the error: %v", err)
	}
}
