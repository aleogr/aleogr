package cloudflare_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/aleogr/aleogr/api/internal/door"
	"github.com/aleogr/aleogr/api/internal/door/cloudflare"
	"github.com/aleogr/aleogr/api/internal/door/cloudflare/cloudflaretest"
	"github.com/aleogr/aleogr/api/internal/family"
)

const ana = "ana@example.org"

// closedOwn is prd at the project's own domain, closed, with one guest.
func closedOwn(t *testing.T) (*cloudflare.Cloudflare, *cloudflaretest.Vendor) {
	t.Helper()
	c, v := client(t)
	ctx := context.Background()
	v.Zones[own] = "active"
	if _, err := c.EnsureList(ctx, launched, own); err != nil {
		t.Fatal(err)
	}
	if err := c.EnsureDoor(ctx, ownDoor(own)); err != nil {
		t.Fatal(err)
	}
	if err := c.EnsureGuest(ctx, launched, ana); err != nil {
		t.Fatal(err)
	}
	return c, v
}

func standsAt(t *testing.T, c *cloudflare.Cloudflare, address string) cloudflare.Standing {
	t.Helper()
	doors, err := c.Doors(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range doors {
		if d.Address == address {
			return d
		}
	}
	return cloudflare.Standing{}
}

func openTo(v *cloudflaretest.Vendor) (out string) {
	v.See(func() { out = v.Scripts[launched].Bindings["OPEN"] })
	return out
}

func TestAnAddressOpensAndClosesAndKeepsItsGuestList(t *testing.T) {
	c, v := closedOwn(t)
	ctx := context.Background()
	before, _ := c.GuestsOf(ctx, launched)
	signed, _ := c.Signed(ctx, launched)
	for range 2 {
		if err := c.Open(ctx, launched, own); err != nil {
			t.Fatal(err)
		}
	}
	if at := standsAt(t, c, own); at.Closed || !at.Own || openTo(v) != `["loja.com.br"]` {
		t.Fatalf("open: %+v, the door says %s", at, openTo(v))
	}
	// The list is kept behind it, and one more guest may be put on it.
	if got, err := c.GuestsOf(ctx, launched); err != nil || !reflect.DeepEqual(got, before) {
		t.Errorf("the guests: %+v, were %+v (%v)", got, before, err)
	}
	if err := c.EnsureGuest(ctx, launched, "bia@example.org"); err != nil || standsAt(t, c, own).Closed {
		t.Errorf("a guest put on the list of an open address: %v", err)
	}
	// Writing the door again, for a path, does not close it.
	d := ownDoor(own)
	d.Routes[own] = append(d.Routes[own], door.Route{Path: "/help", Origin: "https://help.example.app"})
	if err := c.EnsureDoor(ctx, d); err != nil || standsAt(t, c, own).Closed || openTo(v) != `["loja.com.br"]` {
		t.Errorf("written again: %v %s", err, openTo(v))
	}
	if err := c.Unlead(ctx, launched, "/help"); err != nil || openTo(v) != `["loja.com.br"]` {
		t.Errorf("a path taken off: %v %s", err, openTo(v))
	}
	for range 2 {
		if err := c.Shut(ctx, launched, own); err != nil {
			t.Fatal(err)
		}
	}
	if at := standsAt(t, c, own); !at.Closed || openTo(v) != "" {
		t.Errorf("closed: %+v, the door says %s", at, openTo(v))
	}
	if got, err := c.GuestsOf(ctx, launched); err != nil || len(got.Guests) != 2 || got.Others != 0 {
		t.Errorf("the guests: %+v (%v)", got, err)
	}
	// What the services trust is the same list: nothing is made again there.
	if again, _ := c.Signed(ctx, launched); !reflect.DeepEqual(again, signed) {
		t.Errorf("signed for %v, was %v", again, signed)
	}
	v.See(func() {
		if len(v.Policies) != 1 {
			t.Errorf("left at the vendor: %v", v.Policies)
		}
	})
}

func TestOnlyTheDomainOfAProjectBehindItsListIsOpened(t *testing.T) {
	c, v := closedOwn(t)
	ctx := context.Background()
	if _, err := c.EnsureList(ctx, other, otherAt); err != nil {
		t.Fatal(err)
	}
	if err := c.EnsureDoor(ctx, cloudflare.Door{Name: other, Routes: door.Routes{otherAt: {{Path: "/", Origin: aliasApp}}}, Same: otherAt, Provider: "p", Account: "a"}); err != nil {
		t.Fatal(err)
	}
	wrote := v.Wrote()
	if err := c.Open(ctx, other, otherAt); family.KindOf(err) != family.Refused {
		t.Errorf("under the console's domain: %v", err)
	}
	v.See(func() { v.Apps = v.Apps[1:] })
	if err := c.Open(ctx, launched, own); family.KindOf(err) != family.NotFound {
		t.Errorf("with its list missing: %v", err)
	}
	if v.Wrote() != wrote {
		t.Errorf("wrote %v", v.Calls[wrote:])
	}
}

func TestTheCleanAliasLeadsToTheDomainWhileItIsOpen(t *testing.T) {
	c, v := closedOwn(t)
	ctx := context.Background()
	if err := c.Redirect(ctx, launched, own); family.KindOf(err) != family.Refused {
		t.Errorf("to a closed address: %v", err)
	}
	if err := c.Open(ctx, launched, own); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := c.Redirect(ctx, launched, own); err != nil {
			t.Fatal(err)
		}
	}
	if at := standsAt(t, c, aliasAt); at.To != own || at.Name != launched || at.Own {
		t.Errorf("%+v", at)
	}
	if err := c.EnsureDoor(ctx, ownDoor(own)); err != nil {
		t.Fatal(err)
	}
	to := map[string]any{"to": "https://" + own}
	if got := leadsOf(t, v, launched)[aliasAt]; !reflect.DeepEqual(got, to) {
		t.Errorf("written again: %v", got)
	}
	if got, err := c.Leads(ctx, launched); err != nil || len(got) != 1 {
		t.Errorf("leads: %v %v", got, err)
	}
	// Closing takes it off: it would only lead to a sign-in page.
	if err := c.Shut(ctx, launched, own); err != nil {
		t.Fatal(err)
	}
	if at := standsAt(t, c, aliasAt); at.Address != "" {
		t.Errorf("after closing: %+v", at)
	}
	if got := leadsOf(t, v, launched)[aliasAt]; got != nil {
		t.Errorf("the door still says %v", got)
	}
}

func TestTheCleanAliasOfAnotherEnvironmentIsNotTakenByTheRedirect(t *testing.T) {
	c, v := closedOwn(t)
	ctx := context.Background()
	if err := c.Open(ctx, launched, own); err != nil {
		t.Fatal(err)
	}
	v.See(func() { v.Domains[aliasAt] = other })
	if err := c.Redirect(ctx, launched, own); family.KindOf(err) != family.MadeOutside {
		t.Errorf("%v", err)
	}
}

func TestTheListOfAnOpenAddressLeavesWhole(t *testing.T) {
	c, v := closedOwn(t)
	ctx := context.Background()
	if err := c.Open(ctx, launched, own); err != nil {
		t.Fatal(err)
	}
	if err := c.Detach(ctx, launched, own); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveList(ctx, launched); err != nil {
		t.Fatal(err)
	}
	v.See(func() {
		if len(v.Apps)+len(v.Policies) != 0 {
			t.Errorf("left: %v %v", v.Apps, v.Policies)
		}
	})
}
