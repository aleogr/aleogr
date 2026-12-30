package cloudflare_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/door"
	"github.com/aleogr/aleogr/api/internal/door/cloudflare/cloudflaretest"
	"github.com/aleogr/aleogr/api/internal/family"
)

const (
	acmeList = name + "-acme"
	acmeAt   = "acme-" + address
)

// standing answers how many policies stand at each guest list, by name.
func standing(v *cloudflaretest.Vendor) map[string]int {
	out := map[string]int{}
	v.See(func() {
		for _, a := range v.Apps {
			on, _ := a["policies"].([]any)
			out[a["name"].(string)] = len(on)
		}
	})
	return out
}

func TestTheGuestsOfAnEnvironmentStandAtTheAddressesOfItsTenants(t *testing.T) {
	c, v := client(t)
	ctx := context.Background()
	// The list of the environment comes first.
	if _, err := c.EnsureTenantList(ctx, name, "acme", acmeAt); family.KindOf(err) != family.NotFound {
		t.Fatalf("without the environment: %v", err)
	}
	v.See(func() { v.Apps = nil })
	c.EnsureList(ctx, name, address)
	first, err := c.EnsureTenantList(ctx, name, "acme", acmeAt)
	if err != nil || !first.Made || first.Audience == "" {
		t.Fatalf("%+v %v", first, err)
	}
	if got := standing(v); got[name] != 0 || got[acmeList] != 0 {
		t.Fatalf("not born empty: %v", got)
	}
	// A guest of the environment goes to every address of it, and to no
	// other environment.
	c.EnsureList(ctx, "aleogr-uat-loja", "loja-uat."+cloudflaretest.Domain)
	if err := c.EnsureGuest(ctx, name, "ana@example.com"); err != nil {
		t.Fatal(err)
	}
	if got := standing(v); got[name] != 1 || got[acmeList] != 1 || got["aleogr-uat-loja"] != 0 {
		t.Fatalf("after the first guest: %v", got)
	}
	// A tenant that comes later gets them too; asked again, nothing changes.
	if _, err := c.EnsureTenantList(ctx, name, "bistro", "bistro-"+address); err != nil {
		t.Fatal(err)
	}
	wrote := v.Wrote()
	if again, err := c.EnsureTenantList(ctx, name, "bistro", "bistro-"+address); err != nil || again.Made || v.Wrote() != wrote {
		t.Fatalf("again: %+v %v", again, err)
	}
	if got := standing(v); got[name+"-bistro"] != 1 {
		t.Fatalf("the later tenant: %v", got)
	}
	// The last guest leaves: the policy leaves every address and is erased.
	left, err := c.RemoveGuest(ctx, name, "ana@example.com")
	if err != nil || len(left) != 0 {
		t.Fatalf("%v %v", left, err)
	}
	if got := standing(v); got[name] != 0 || got[acmeList] != 0 || got[name+"-bistro"] != 0 {
		t.Errorf("after the last guest: %v", got)
	}
	v.See(func() {
		if len(v.Policies) != 0 {
			t.Errorf("the policy stayed: %v", v.Policies)
		}
	})
}

func TestWhoWasTakenOffStandsAtNoNewTenant(t *testing.T) {
	c, v := client(t)
	ctx := context.Background()
	c.EnsureList(ctx, name, address)
	c.EnsureGuest(ctx, name, "ana@example.com")
	v.See(func() { v.Refuse = "/access/policies/" })
	c.RemoveGuest(ctx, name, "ana@example.com")
	v.See(func() { v.Refuse = "" })
	if _, err := c.EnsureTenantList(ctx, name, "acme", acmeAt); err != nil {
		t.Fatal(err)
	}
	if got := standing(v); got[acmeList] != 0 {
		t.Errorf("who was taken off came back at the tenant: %v", got)
	}
}

func TestAListOfATenantMadeOutsideIsNeverTouched(t *testing.T) {
	c, v := client(t)
	ctx := context.Background()
	c.EnsureList(ctx, name, address)
	v.See(func() {
		v.Apps = append(v.Apps, map[string]any{"id": "x", "aud": "a", "name": acmeList, "domain": acmeAt, "tags": []any{}, "policies": []any{}})
	})
	if _, err := c.EnsureTenantList(ctx, name, "acme", acmeAt); family.KindOf(err) != family.MadeOutside {
		t.Errorf("%v", err)
	}
	if err := c.EnsureGuest(ctx, name, "ana@example.com"); err != nil {
		t.Fatal(err)
	}
	if got := standing(v); got[acmeList] != 0 {
		t.Errorf("a guest was put on it: %v", got)
	}
	if signed, err := c.Signed(ctx, name); err != nil || len(signed) != 1 || signed[name] == "" {
		t.Errorf("signed: %v %v", signed, err)
	}
}

func TestTheDoorKeepsTheTenantsThatStandAtIt(t *testing.T) {
	c, v := client(t)
	ctx := context.Background()
	d := theDoor()
	d.Same, d.Also = address, []string{acmeAt}
	if err := c.EnsureDoor(ctx, d); err != nil {
		t.Fatal(err)
	}
	// Asked for another tenant, and for none: acme goes on answering.
	d.Also = []string{"bistro-" + address}
	if err := c.EnsureDoor(ctx, d); err != nil {
		t.Fatal(err)
	}
	d.Also = nil
	if err := c.EnsureDoor(ctx, d); err != nil {
		t.Fatal(err)
	}
	v.See(func() {
		var routes map[string]any
		if json.Unmarshal([]byte(v.Scripts[name].Bindings["ROUTES"]), &routes) != nil || len(routes) != 3 || routes[acmeAt] != address || routes["bistro-"+address] != address {
			t.Errorf("ROUTES = %s", v.Scripts[name].Bindings["ROUTES"])
		}
		if v.Domains[acmeAt] != name || v.Domains["bistro-"+address] != name {
			t.Errorf("domains = %v", v.Domains)
		}
	})
	// One that leads nowhere is not a door.
	d.Also, d.Same = []string{acmeAt}, "other."+cloudflaretest.Domain
	if err := c.EnsureDoor(ctx, d); family.KindOf(err) != family.Refused {
		t.Errorf("leading nowhere: %v", err)
	}
	// What does not fit in the setting is said before anything is written.
	d = theDoor()
	for i := range 60 {
		d.Routes[address] = append(d.Routes[address], door.Route{Path: "/" + strings.Repeat("a", i+1), Origin: "https://" + strings.Repeat("a", 60) + ".example.run.app"})
	}
	wrote := v.Wrote()
	if err := c.EnsureDoor(ctx, d); family.KindOf(err) != family.Refused || v.Wrote() != wrote {
		t.Errorf("too much: %v", err)
	}
}

func TestAGuestOfATenantOpensOnlyItsAddress(t *testing.T) {
	c, v := client(t)
	ctx := context.Background()
	c.EnsureList(ctx, name, address)
	c.EnsureTenantList(ctx, name, "acme", acmeAt)
	c.EnsureTenantList(ctx, name, "bistro", "bistro-"+address)
	if err := c.EnsureGuest(ctx, name, "ana@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := c.EnsureGuest(ctx, acmeList, "bia@example.com"); err != nil {
		t.Fatal(err)
	}
	if got := standing(v); got[name] != 1 || got[acmeList] != 2 || got[name+"-bistro"] != 1 {
		t.Fatalf("where the lists stand: %v", got)
	}
	// Each list says its own guests; the tenant's counts the others.
	acme, err := c.GuestsOf(ctx, acmeList)
	if err != nil || len(acme.Guests) != 1 || acme.Guests[0].Email != "bia@example.com" || acme.Environment != 1 || acme.Others != 0 {
		t.Errorf("of the tenant: %+v %v", acme, err)
	}
	own, err := c.GuestsOf(ctx, name)
	if err != nil || len(own.Guests) != 1 || own.Guests[0].Email != "ana@example.com" || own.Environment != 0 || own.Others != 0 {
		t.Errorf("of the environment: %+v %v", own, err)
	}
	// Taken off the tenant, the guests of the environment stay everywhere.
	if left, err := c.RemoveGuest(ctx, acmeList, "bia@example.com"); err != nil || len(left) != 0 {
		t.Fatalf("%v %v", left, err)
	}
	if got := standing(v); got[name] != 1 || got[acmeList] != 1 || got[name+"-bistro"] != 1 {
		t.Errorf("after the removal: %v", got)
	}
	if acme, err := c.GuestsOf(ctx, acmeList); err != nil || len(acme.Guests) != 0 || acme.Environment != 1 {
		t.Errorf("the list of the tenant after: %+v %v", acme, err)
	}
	// The address made again keeps the list of the tenant as it is.
	c.EnsureGuest(ctx, acmeList, "bia@example.com")
	c.EnsureTenantList(ctx, name, "acme", acmeAt)
	if got := standing(v); got[acmeList] != 2 {
		t.Errorf("made again: %v", got)
	}
}
