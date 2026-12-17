package cloudtasks

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/aleogr/aleogr/api/internal/own"
	"github.com/aleogr/aleogr/api/internal/own/owntest"
	"github.com/aleogr/aleogr/api/internal/seal"
)

func TestACallIsQueuedSealedAndForLater(t *testing.T) {
	v := owntest.New(t)
	sealer := seal.New([]byte("a key only for this test, 32 bytes long"))
	now := time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)
	q := New(Config{Identity: &own.Identity{BaseURL: v.Srv.URL}, Sealer: sealer, Queue: owntest.Queue,
		Target: "https://console.example/api/tasks/wake", BaseURL: v.Srv.URL, Now: func() time.Time { return now }})
	if !q.Configured() {
		t.Fatal("a queue with a right name counts as not configured")
	}
	ctx := context.Background()
	if err := q.Wake(ctx, "20260101t090000-a", 3, 0); err != nil {
		t.Fatal(err)
	}
	if err := q.Wake(ctx, "20260101t090000-a", 3, 30*time.Second); err != nil {
		t.Fatal(err)
	}
	calls := v.Take()
	if len(calls) != 2 || calls[0].Schedule != "" || calls[1].Schedule != "2026-01-01T09:00:30Z" {
		t.Fatalf("the queue holds %+v", calls)
	}
	if calls[0].URL != "https://console.example/api/tasks/wake" || strings.Contains(string(calls[0].Body), "20260101t090000-a") {
		t.Fatalf("the call: %s %s", calls[0].URL, calls[0].Body)
	}
	var body Body
	var call Call
	if err := json.Unmarshal(calls[0].Body, &body); err != nil {
		t.Fatal(err)
	}
	if err := sealer.Open(WakeSeal, body.Wake, &call); err != nil || call.ID != "20260101t090000-a" || call.At != 3 {
		t.Errorf("the call opens as %+v, %v", call, err)
	}
}

func TestAQueueThatDoesNotAnswerAndANameThatIsNotOne(t *testing.T) {
	v := owntest.New(t)
	sealer := seal.New([]byte("a key only for this test, 32 bytes long"))
	q := New(Config{Identity: &own.Identity{BaseURL: v.Srv.URL}, Sealer: sealer, Queue: owntest.Queue, Target: "https://console.example/w", BaseURL: v.Srv.URL})
	v.Down = true
	if err := q.Wake(context.Background(), "a", 0, 0); err == nil || !strings.Contains(err.Error(), "503") {
		t.Errorf("the error: %v", err)
	}
	if New(Config{Queue: "tasks", Target: "x"}).Configured() || New(Config{Queue: owntest.Queue}).Configured() {
		t.Error("a queue without a full name or without a target counts as configured")
	}
}
