package cloudflare_test

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/aleogr/aleogr/api/internal/door"
	"github.com/aleogr/aleogr/api/internal/door/cloudflare"
	"github.com/aleogr/aleogr/api/internal/door/cloudflare/cloudflaretest"
	"github.com/aleogr/aleogr/api/internal/family"
)

const (
	aliasAt  = "loja." + cloudflaretest.Domain
	other    = "aleogr-uat-loja"
	otherAt  = "loja-uat." + cloudflaretest.Domain
	aliasApp = "https://web.example"
)

// leadsOf is where a door was told to lead, by hostname.
func leadsOf(t *testing.T, v *cloudflaretest.Vendor, name string) (out map[string]any) {
	t.Helper()
	v.See(func() { _ = json.Unmarshal([]byte(v.Scripts[name].Bindings["ROUTES"]), &out) })
	return out
}

// closing is which guest lists stand in front of an address.
func closing(v *cloudflaretest.Vendor, address string) (out []string) {
	v.See(func() {
		for _, a := range v.Apps {
			for _, d := range a["destinations"].([]any) {
				if d.(map[string]any)["uri"] == address {
					out = append(out, a["name"].(string))
				}
			}
		}
	})
	return out
}

func TestTheCleanAliasStandsBehindTheListOfItsEnvironment(t *testing.T) {
	c, v := withTenants(t)
	ctx := context.Background()
	if at, err := c.AliasAt(ctx, "loja"); err != nil || len(at) != 0 {
		t.Fatalf("before: %v %v", at, err)
	}
	before := standing(v)
	if err := c.EnsureAlias(ctx, name); err != nil {
		t.Fatal(err)
	}
	if got := closing(v, aliasAt); !reflect.DeepEqual(got, []string{name}) {
		t.Errorf("closed by %v", got)
	}
	if got := closing(v, address); !reflect.DeepEqual(got, []string{name}) {
		t.Errorf("the address of the environment is closed by %v", got)
	}
	if got := standing(v); !reflect.DeepEqual(got, before) {
		t.Errorf("who is let in changed: %v, and was %v", got, before)
	}
	leads := leadsOf(t, v, name)
	if leads[aliasAt] != address || leads[acmeAt] != address {
		t.Errorf("leads: %v", leads)
	}
	v.See(func() {
		if v.Domains[aliasAt] != name || len(v.Domains) != 4 {
			t.Errorf("the addresses: %v", v.Domains)
		}
	})
	if at, err := c.AliasAt(ctx, "loja"); err != nil || !reflect.DeepEqual(at, map[string]bool{"dev": true}) {
		t.Errorf("read back: %v %v", at, err)
	}
	// Again, nothing is written.
	wrote := v.Wrote()
	if err := c.EnsureAlias(ctx, name); err != nil || v.Wrote() != wrote {
		t.Errorf("again: %v %v", err, v.Calls[wrote:])
	}
	// The door written whole keeps it.
	if err := c.EnsureDoor(ctx, cloudflare.Door{Name: name, Routes: door.Routes{address: {{Path: "/", Origin: aliasApp}}}, Same: address,
		Provider: "//provider", Account: "door@example"}); err != nil {
		t.Fatal(err)
	}
	if leads := leadsOf(t, v, name); leads[aliasAt] != address {
		t.Errorf("the alias no longer leads: %v", leads)
	}
}

func TestTheCleanAliasMovesAndLeaves(t *testing.T) {
	c, v := withTenants(t)
	ctx := context.Background()
	if _, err := c.EnsureList(ctx, other, otherAt); err != nil {
		t.Fatal(err)
	}
	if err := c.EnsureDoor(ctx, cloudflare.Door{Name: other, Routes: door.Routes{otherAt: {{Path: "/", Origin: aliasApp}}}, Same: otherAt,
		Provider: "//provider", Account: "door@example"}); err != nil {
		t.Fatal(err)
	}
	if err := c.EnsureAlias(ctx, name); err != nil {
		t.Fatal(err)
	}
	// It is never taken from the other by surprise.
	wrote := v.Wrote()
	if err := c.EnsureAlias(ctx, other); err == nil || v.Wrote() != wrote {
		t.Errorf("taken from the other: %v", err)
	}
	if err := c.RemoveAlias(ctx, name); err != nil {
		t.Fatal(err)
	}
	if got := closing(v, aliasAt); len(got) != 0 {
		t.Errorf("still closed by %v", got)
	}
	v.See(func() {
		if v.Domains[aliasAt] != "" || v.Domains[address] != name {
			t.Errorf("the addresses: %v", v.Domains)
		}
	})
	wrote = v.Wrote()
	if err := c.RemoveAlias(ctx, name); err != nil || v.Wrote() != wrote {
		t.Errorf("again: %v", err)
	}
	if err := c.EnsureAlias(ctx, other); err != nil {
		t.Fatal(err)
	}
	if at, err := c.AliasAt(ctx, "loja"); err != nil || !reflect.DeepEqual(at, map[string]bool{"uat": true}) {
		t.Errorf("read back: %v %v", at, err)
	}
	// Half done: the address no longer answers, and the list still has it.
	v.See(func() { delete(v.Domains, aliasAt) })
	if at, err := c.AliasAt(ctx, "loja"); err != nil || !reflect.DeepEqual(at, map[string]bool{"uat": false}) {
		t.Errorf("half done: %v %v", at, err)
	}
}

func TestTheCleanAliasIsNotTakenFromWhatTheConsoleDidNotMake(t *testing.T) {
	c, v := withTenants(t)
	ctx := context.Background()
	wrote := v.Wrote()
	v.See(func() { v.Domains[aliasAt] = "someone-else" })
	if err := c.EnsureAlias(ctx, name); family.KindOf(err) != family.MadeOutside {
		t.Errorf("another Worker: %v", err)
	}
	v.See(func() {
		delete(v.Domains, aliasAt)
		v.Apps = append(v.Apps, map[string]any{"id": "x", "name": "Mine", "domain": aliasAt, "destinations": []any{map[string]any{"type": "public", "uri": aliasAt}}})
	})
	if err := c.EnsureAlias(ctx, name); family.KindOf(err) != family.MadeOutside {
		t.Errorf("another list: %v", err)
	}
	v.See(func() { v.Apps = nil })
	if err := c.EnsureAlias(ctx, name); family.KindOf(err) != family.NotFound {
		t.Errorf("no list, so it would be open: %v", err)
	}
	if v.Wrote() != wrote {
		t.Errorf("something was touched: %v", v.Calls[wrote:])
	}
}
