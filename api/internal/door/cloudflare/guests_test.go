package cloudflare_test

import (
	"context"
	"testing"

	"github.com/aleogr/aleogr/api/internal/family"
)

func TestTheListSaysWhoIsOnItAndWhenTheyCameIn(t *testing.T) {
	c, v := client(t)
	ctx := context.Background()
	if _, err := c.GuestsOf(ctx, name); family.KindOf(err) != family.NotFound {
		t.Errorf("before the list is made: %v", err)
	}
	if _, err := c.EnsureList(ctx, name, address); err != nil {
		t.Fatal(err)
	}
	got, err := c.GuestsOf(ctx, name)
	if err != nil || len(got.Guests) != 0 || got.Guests == nil || !got.SignIns || got.Seats != 50 {
		t.Fatalf("born empty: %+v %v", got, err)
	}
	for _, g := range []string{"ana@example.com", "bia@example.com"} {
		if err := c.EnsureGuest(ctx, name, g); err != nil {
			t.Fatal(err)
		}
	}
	v.See(func() {
		v.Users = []map[string]any{
			{"email": "Ana@example.com", "access_seat": true, "last_successful_login": "2026-01-02T03:04:05Z"},
			{"email": "someone@example.org", "access_seat": true, "last_successful_login": "2026-01-01T00:00:00Z"},
			{"email": "gone@example.org", "access_seat": false},
		}
	})
	wrote := v.Wrote()
	got, err = c.GuestsOf(ctx, name)
	if err != nil || len(got.Guests) != 2 || got.Used != 2 || got.Others != 0 {
		t.Fatalf("got %+v %v", got, err)
	}
	if g := got.Guests[0]; g.Email != "ana@example.com" || g.LastSignIn == nil || g.LastSignIn.Year() != 2026 {
		t.Errorf("ana: %+v", g)
	}
	if g := got.Guests[1]; g.Email != "bia@example.com" || g.LastSignIn != nil {
		t.Errorf("bia never came in: %+v", g)
	}
	if v.Wrote() != wrote {
		t.Error("reading the list wrote")
	}
}

func TestWithoutThePermissionOfTheUsersTheListIsStillRead(t *testing.T) {
	c, v := client(t)
	ctx := context.Background()
	c.EnsureList(ctx, name, address)
	c.EnsureGuest(ctx, name, "ana@example.com")
	v.See(func() { v.Refuse = "/access/users" })
	got, err := c.GuestsOf(ctx, name)
	if err != nil || len(got.Guests) != 1 || got.SignIns || got.Used != 0 {
		t.Errorf("got %+v %v", got, err)
	}
}

func TestWhatElseLetsPeopleInIsCounted(t *testing.T) {
	c, v := client(t)
	ctx := context.Background()
	c.EnsureList(ctx, name, address)
	c.EnsureGuest(ctx, name, "ana@example.com")
	v.See(func() {
		include := v.Policies[0]["include"].([]any)
		v.Policies[0]["include"] = append(include, map[string]any{"email_domain": map[string]any{"domain": "example.org"}})
		on := v.Apps[0]["policies"].([]any)
		v.Apps[0]["policies"] = append(on, map[string]any{"id": "by-hand"})
	})
	got, err := c.GuestsOf(ctx, name)
	if err != nil || len(got.Guests) != 1 || got.Others != 2 {
		t.Errorf("got %+v %v", got, err)
	}
}
