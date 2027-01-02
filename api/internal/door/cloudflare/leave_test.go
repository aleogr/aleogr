package cloudflare_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/door"
	"github.com/aleogr/aleogr/api/internal/door/cloudflare"
	"github.com/aleogr/aleogr/api/internal/door/cloudflare/cloudflaretest"
	"github.com/aleogr/aleogr/api/internal/family"
)

// withTenants stands a door with the addresses of two tenants, Ana on the
// list of the environment and on acme's, Bia on acme's and bistro's, and
// Caio on acme's alone.
func withTenants(t *testing.T) (*cloudflare.Cloudflare, *cloudflaretest.Vendor) {
	t.Helper()
	c, v := client(t)
	ctx := context.Background()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := c.EnsureList(ctx, name, address)
	must(err)
	for _, tenant := range []string{"acme", "bistro"} {
		_, err := c.EnsureTenantList(ctx, name, tenant, tenant+"-"+address)
		must(err)
	}
	must(c.EnsureDoor(ctx, cloudflare.Door{Name: name, Routes: door.Routes{address: {{Path: "/", Origin: "https://web.example"}}}, Same: address,
		Also: []string{acmeAt, "bistro-" + address}, Provider: "//provider", Account: "door@example"}))
	must(c.EnsureGuest(ctx, name, "ana@example.com"))
	must(c.EnsureGuest(ctx, acmeList, "ana@example.com"))
	must(c.EnsureGuest(ctx, acmeList, "bia@example.com"))
	must(c.EnsureGuest(ctx, acmeList, "caio@example.com"))
	must(c.EnsureGuest(ctx, name+"-bistro", "bia@example.com"))
	v.See(func() {
		for _, who := range []string{"ana", "bia", "caio"} {
			v.Users = append(v.Users, map[string]any{"email": who + "@example.com", "seat_uid": "seat-" + who, "access_seat": true, "gateway_seat": false})
		}
	})
	return c, v
}

func TestAnAddressIsTakenOffItsDoorAlone(t *testing.T) {
	c, v := withTenants(t)
	ctx := context.Background()
	if err := c.Detach(ctx, name, acmeAt); err != nil {
		t.Fatal(err)
	}
	v.See(func() {
		if len(v.Domains) != 2 || v.Domains[acmeAt] != "" || v.Domains[address] == "" {
			t.Errorf("the addresses: %v", v.Domains)
		}
	})
	// What is gone is done.
	wrote := v.Wrote()
	if err := c.Detach(ctx, name, acmeAt); err != nil || v.Wrote() != wrote {
		t.Errorf("again: %v", err)
	}
	// Held by a program that is not this door, or by one made outside.
	v.See(func() { v.Domains[acmeAt] = "someone-else" })
	if err := c.Detach(ctx, name, acmeAt); family.KindOf(err) != family.MadeOutside {
		t.Errorf("another Worker: %v", err)
	}
	v.See(func() { v.Domains[acmeAt], v.Scripts[name].Tags = name, nil })
	if err := c.Detach(ctx, name, acmeAt); family.KindOf(err) != family.MadeOutside {
		t.Errorf("no mark: %v", err)
	}
	if v.Wrote() != wrote {
		t.Errorf("something was touched: %v", v.Calls[wrote:])
	}
}

func TestTheListOfATenantGoesWithItsGuests(t *testing.T) {
	c, v := withTenants(t)
	ctx := context.Background()
	if err := c.RemoveTenantList(ctx, name, "acme"); err != nil {
		t.Fatal(err)
	}
	if got := standing(v); len(got) != 2 || got[name] != 1 || got[name+"-bistro"] != 2 {
		t.Errorf("the lists: %v", got)
	}
	v.See(func() {
		if len(v.Policies) != 2 {
			t.Errorf("the policies: %v", v.Policies)
		}
		slices.Sort(v.Out)
		if strings.Join(v.Out, " ") != "ana@example.com bia@example.com caio@example.com" {
			t.Errorf("signed out: %v", v.Out)
		}
		// Only who is on no other list gives the seat back.
		for i, seat := range []bool{true, true, false} {
			if v.Users[i]["access_seat"] != seat {
				t.Errorf("the seat of %v: %v", v.Users[i]["email"], v.Users[i]["access_seat"])
			}
		}
	})
	wrote := v.Wrote()
	if err := c.RemoveTenantList(ctx, name, "acme"); err != nil || v.Wrote() != wrote {
		t.Errorf("again: %v", err)
	}
}

// Stopped anywhere, the list is still there to be found, and asked again it
// goes on: nobody is forgotten signed in.
func TestAListThatStoppedLeavingGoesOn(t *testing.T) {
	for _, refused := range []string{"revoke_user", "/access/seats", "/access/policies/", "/access/apps/"} {
		c, v := withTenants(t)
		ctx := context.Background()
		v.See(func() { v.Refuse = refused })
		err := c.RemoveTenantList(ctx, name, "acme")
		if err == nil || strings.Contains(err.Error(), "@") {
			t.Fatalf("%s: %v", refused, err)
		}
		if _, there := standing(v)[acmeList]; !there {
			t.Fatalf("%s: the list is no longer found", refused)
		}
		v.See(func() { v.Refuse = "" })
		if err := c.RemoveTenantList(ctx, name, "acme"); err != nil {
			t.Fatalf("%s, again: %v", refused, err)
		}
		v.See(func() {
			if len(v.Apps) != 2 || len(v.Policies) != 2 || !slices.Contains(v.Out, "caio@example.com") || v.Users[2]["access_seat"] != false {
				t.Errorf("%s: left %v %v", refused, v.Apps, v.Policies)
			}
		})
	}
}

func TestAListMadeOutsideIsNotRemoved(t *testing.T) {
	c, v := withTenants(t)
	ctx := context.Background()
	wrote := v.Wrote()
	v.See(func() { v.Apps[1]["tags"] = []any{} })
	if err := c.RemoveTenantList(ctx, name, "acme"); family.KindOf(err) != family.MadeOutside {
		t.Errorf("no mark: %v", err)
	}
	v.See(func() {
		v.Apps[1]["tags"] = []any{cloudflare.Tag}
		// The policy of the list also lets people in somewhere else.
		v.Apps = append(v.Apps, map[string]any{"id": "x", "name": "by hand", "policies": v.Apps[1]["policies"]})
	})
	if err := c.RemoveTenantList(ctx, name, "acme"); family.KindOf(err) != family.InUse {
		t.Errorf("used elsewhere: %v", err)
	}
	if v.Wrote() != wrote {
		t.Errorf("something was touched: %v", v.Calls[wrote:])
	}
}

func TestTheListsOfTenantsAreRead(t *testing.T) {
	c, _ := withTenants(t)
	ctx := context.Background()
	c.Detach(ctx, name, acmeAt)
	got, err := c.TenantLists(ctx)
	if err != nil || len(got) != 2 || got[0] != (cloudflare.TenantList{Project: "loja", Environment: "dev", Tenant: "acme", Address: acmeAt}) {
		t.Errorf("%+v %v", got, err)
	}
}

func TestADoorStopsLeadingToOnePlace(t *testing.T) {
	c, v := withTenants(t)
	ctx := context.Background()
	three := []door.Route{{Path: "/", Origin: "https://web.example"}, {Path: "/api", Origin: "https://api.example"}, {Path: "/help", Origin: "https://help.example"}}
	if err := c.EnsureDoor(ctx, cloudflare.Door{Name: name, Routes: door.Routes{address: three}, Same: address, Provider: "//provider", Account: "door@example"}); err != nil {
		t.Fatal(err)
	}
	got, err := c.Leads(ctx, name)
	if err != nil || !slices.Equal(got, three) {
		t.Fatalf("%v %v", got, err)
	}
	if err := c.Unlead(ctx, name, "/help"); err != nil {
		t.Fatal(err)
	}
	if got, err := c.Leads(ctx, name); err != nil || !slices.Equal(got, three[:2]) {
		t.Fatalf("%v %v", got, err)
	}
	v.See(func() {
		s := v.Scripts[name]
		// The tenants still lead where the environment does, and the rest of
		// the door is as it was.
		if !strings.Contains(s.Bindings["ROUTES"], `"`+acmeAt+`":"`+address+`"`) || s.Bindings["PROVIDER"] != "//provider" || s.Bindings["ACCOUNT"] != "door@example" ||
			s.Subdomain || !slices.Contains(s.Tags, cloudflare.Tag) || len(v.Domains) != 3 {
			t.Errorf("the door: %+v %v", s.Bindings, v.Domains)
		}
	})
	wrote := v.Wrote()
	if err := c.Unlead(ctx, name, "/help"); err != nil || v.Wrote() != wrote {
		t.Errorf("again: %v", err)
	}
	if err := c.Unlead(ctx, name, "/"); err != nil {
		t.Fatal(err)
	}
	// The last place is not taken: the address would lead nowhere.
	if err := c.Unlead(ctx, name, "/api"); family.KindOf(err) != family.Refused {
		t.Errorf("the last: %v", err)
	}
	// No door, nothing to do; one made outside is neither read nor touched.
	if got, err := c.Leads(ctx, "aleogr-prd-loja"); err != nil || got != nil {
		t.Errorf("no door: %v %v", got, err)
	}
	if err := c.Unlead(ctx, "aleogr-prd-loja", "/"); err != nil {
		t.Errorf("no door: %v", err)
	}
	v.See(func() { v.Scripts[name].Tags = nil })
	if _, err := c.Leads(ctx, name); family.KindOf(err) != family.MadeOutside {
		t.Errorf("made outside: %v", err)
	}
	if err := c.Unlead(ctx, name, "/api"); family.KindOf(err) != family.MadeOutside {
		t.Errorf("made outside: %v", err)
	}
}

// The whole environment: its own list goes after the ones of its tenants,
// and the door after the last address.
func TestTheDoorOfAnEnvironmentGoesWhole(t *testing.T) {
	c, v := withTenants(t)
	ctx := context.Background()
	if err := c.RemoveDoor(ctx, name); family.KindOf(err) != family.InUse {
		t.Fatalf("with addresses: %v", err)
	}
	if err := c.RemoveList(ctx, name); family.KindOf(err) != family.InUse {
		t.Fatalf("with tenants: %v", err)
	}
	for _, at := range []string{acmeAt, "bistro-" + address, address} {
		if err := c.Detach(ctx, name, at); err != nil {
			t.Fatal(err)
		}
	}
	for _, tenant := range []string{"acme", "bistro"} {
		if err := c.RemoveTenantList(ctx, name, tenant); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.RemoveList(ctx, name); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveDoor(ctx, name); err != nil {
		t.Fatal(err)
	}
	v.See(func() {
		if len(v.Apps)+len(v.Policies)+len(v.Domains)+len(v.Scripts) != 0 || !slices.Contains(v.Out, "ana@example.com") {
			t.Errorf("left: %v %v %v %v, out %v", v.Apps, v.Policies, v.Domains, v.Scripts, v.Out)
		}
	})
	// What is gone is done.
	wrote := v.Wrote()
	if err := c.RemoveList(ctx, name); err != nil || v.Wrote() != wrote {
		t.Errorf("the list again: %v", err)
	}
	if err := c.RemoveDoor(ctx, name); err != nil || v.Wrote() != wrote {
		t.Errorf("the door again: %v", err)
	}
}

func TestADoorTheConsoleDidNotMakeStays(t *testing.T) {
	c, v := withTenants(t)
	ctx := context.Background()
	v.See(func() {
		v.Domains, v.Scripts[name].Tags = map[string]string{}, nil
		for _, a := range v.Apps {
			a["tags"] = []any{}
		}
	})
	wrote := v.Wrote()
	if err := c.RemoveDoor(ctx, name); family.KindOf(err) != family.MadeOutside {
		t.Errorf("the door: %v", err)
	}
	if err := c.RemoveList(ctx, name); family.KindOf(err) != family.MadeOutside {
		t.Errorf("the list: %v", err)
	}
	if err := c.RemoveDoor(ctx, "aleogr"); family.KindOf(err) != family.Refused {
		t.Errorf("not a door: %v", err)
	}
	if v.Wrote() != wrote {
		t.Error("something was touched")
	}
}
