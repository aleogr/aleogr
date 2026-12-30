package cloudflare_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/door/cloudflare"
	"github.com/aleogr/aleogr/api/internal/door/cloudflare/cloudflaretest"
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

func seated(emails ...string) []map[string]any {
	var users []map[string]any
	for _, e := range emails {
		users = append(users, map[string]any{"email": e, "seat_uid": "seat-" + e, "access_seat": true, "gateway_seat": false})
	}
	return users
}

func TestAGuestIsTakenOffSignedOutAndTheSeatIsFreed(t *testing.T) {
	c, v := client(t)
	ctx := context.Background()
	c.EnsureList(ctx, name, address)
	c.EnsureGuest(ctx, name, "ana@example.com")
	c.EnsureGuest(ctx, name, "bia@example.com")
	v.See(func() {
		v.Users = seated("ana@example.com", "bia@example.com")
		v.Policies[0]["require"] = []any{map[string]any{"geo": map[string]any{"country_code": "BR"}}}
		v.Calls = nil
	})
	// Written another way, it is still the same person.
	left, err := c.RemoveGuest(ctx, name, "Ana@example.com")
	if err != nil || len(left) != 0 {
		t.Fatalf("got %v %v", left, err)
	}
	got, _ := c.GuestsOf(ctx, name)
	if len(got.Guests) != 1 || got.Guests[0].Email != "bia@example.com" || got.Used != 1 {
		t.Errorf("who stays: %+v", got)
	}
	v.See(func() {
		if !strings.HasPrefix(v.Calls[0], "PUT ") {
			t.Errorf("the list does not come first: %v", v.Calls)
		}
		if !slices.Equal(v.Out, []string{"ana@example.com"}) {
			t.Errorf("signed out: %v", v.Out)
		}
		if v.Policies[0]["require"] == nil {
			t.Error("what narrows the list was lost")
		}
	})
}

func TestTheLastGuestLeavesTheListAsItIsBorn(t *testing.T) {
	c, v := client(t)
	ctx := context.Background()
	c.EnsureList(ctx, name, address)
	c.EnsureGuest(ctx, name, "ana@example.com")
	// Never came in: nothing to sign out of, no seat to free.
	left, err := c.RemoveGuest(ctx, name, "ana@example.com")
	if err != nil || len(left) != 0 {
		t.Fatalf("got %v %v", left, err)
	}
	v.See(func() {
		if len(v.Policies) != 0 || len(v.Apps) != 1 || len(v.Apps[0]["policies"].([]any)) != 0 {
			t.Errorf("policies %v, apps %v", v.Policies, v.Apps)
		}
	})
	if err := c.EnsureGuest(ctx, name, "bia@example.com"); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.GuestsOf(ctx, name); len(got.Guests) != 1 {
		t.Errorf("after: %+v", got)
	}
}

func TestWhoWasTakenOffDoesNotComeBackWithTheNextGuest(t *testing.T) {
	c, v := client(t)
	ctx := context.Background()
	c.EnsureList(ctx, name, address)
	c.EnsureGuest(ctx, name, "ana@example.com")
	// The policy off the application, and the erasing refused.
	v.See(func() { v.Refuse = "/access/policies/" })
	left, err := c.RemoveGuest(ctx, name, "ana@example.com")
	if err != nil || len(left) != 1 || left[0] != cloudflare.NotErased {
		t.Fatalf("got %v %v", left, err)
	}
	v.See(func() { v.Refuse = "" })
	if err := c.EnsureGuest(ctx, name, "bia@example.com"); err != nil {
		t.Fatal(err)
	}
	if got, _ := c.GuestsOf(ctx, name); len(got.Guests) != 1 || got.Guests[0].Email != "bia@example.com" {
		t.Errorf("got %+v", got)
	}
}

func TestAGuestOfAnotherListKeepsTheSeat(t *testing.T) {
	c, v := client(t)
	ctx := context.Background()
	c.EnsureList(ctx, name, address)
	c.EnsureList(ctx, "aleogr-uat-loja", "loja-uat."+cloudflaretest.Domain)
	c.EnsureGuest(ctx, name, "ana@example.com")
	c.EnsureGuest(ctx, "aleogr-uat-loja", "ana@example.com")
	v.See(func() { v.Users = seated("ana@example.com") })
	if left, err := c.RemoveGuest(ctx, name, "ana@example.com"); err != nil || len(left) != 0 {
		t.Fatalf("got %v %v", left, err)
	}
	if got, _ := c.GuestsOf(ctx, "aleogr-uat-loja"); len(got.Guests) != 1 || got.Used != 1 {
		t.Errorf("the other list: %+v", got)
	}
}

func TestWithoutThePermissionsTheGuestIsStillTakenOff(t *testing.T) {
	c, v := client(t)
	ctx := context.Background()
	c.EnsureList(ctx, name, address)
	c.EnsureGuest(ctx, name, "ana@example.com")
	c.EnsureGuest(ctx, name, "bia@example.com")
	v.See(func() { v.Users = seated("ana@example.com"); v.Refuse = "/access/users" })
	left, err := c.RemoveGuest(ctx, name, "ana@example.com")
	if err != nil || !slices.Equal(left, []string{cloudflare.NotFreed}) {
		t.Errorf("users not read: %v %v", left, err)
	}
	v.See(func() { v.Refuse = "/access/organizations/revoke_user" })
	left, err = c.RemoveGuest(ctx, name, "ana@example.com")
	if err != nil || !slices.Equal(left, []string{cloudflare.NotSignedOut}) {
		t.Errorf("not signed out: %v %v", left, err)
	}
	// The list itself refused: nothing else is done, and nobody is named.
	v.See(func() { v.Refuse = "/access/policies/"; v.Calls = nil })
	_, err = c.RemoveGuest(ctx, name, "bia@example.com")
	if err != nil {
		t.Errorf("the last guest leaves by the application: %v", err)
	}
	v.See(func() { v.Refuse = "/access/apps" })
	if _, err = c.RemoveGuest(ctx, name, "bia@example.com"); family.KindOf(err) != family.Refused || strings.Contains(err.Error(), "bia") {
		t.Errorf("refused: %v", err)
	}
}
