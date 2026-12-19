package cloudflare_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/door"
	"github.com/aleogr/aleogr/api/internal/door/cloudflare"
	"github.com/aleogr/aleogr/api/internal/door/cloudflare/cloudflaretest"
	"github.com/aleogr/aleogr/api/internal/family"
)

const (
	name    = "aleogr-dev-loja"
	address = "loja-dev." + cloudflaretest.Domain
)

func client(t *testing.T) (*cloudflare.Cloudflare, *cloudflaretest.Vendor) {
	v := cloudflaretest.New(t)
	return cloudflare.New(cloudflare.Config{Token: cloudflaretest.Token, ReadToken: cloudflaretest.ReadToken,
		ZoneID: cloudflaretest.Zone, BaseURL: v.Server.URL}), v
}

func TestConfigured(t *testing.T) {
	if (*cloudflare.Cloudflare)(nil).Configured() {
		t.Error("no client is configured")
	}
	if cloudflare.New(cloudflare.Config{Token: "a", ReadToken: "b", ZoneID: "not a zone"}).Configured() {
		t.Error("a zone that is not one is configured")
	}
	if c, _ := client(t); !c.Configured() {
		t.Error("a whole configuration is not configured")
	}
}

func TestWhereTheDoorsAre(t *testing.T) {
	c, _ := client(t)
	ctx := context.Background()
	if d, err := c.Domain(ctx); err != nil || d != cloudflaretest.Domain {
		t.Errorf("domain = %q, %v", d, err)
	}
	if team, err := c.Team(ctx); err != nil || team != cloudflaretest.Team {
		t.Errorf("team = %q, %v", team, err)
	}
}

func TestListIsBornEmptyAndIsNotMadeTwice(t *testing.T) {
	c, v := client(t)
	ctx := context.Background()
	first, err := c.EnsureList(ctx, name, address)
	if err != nil || !first.Made || first.Audience == "" {
		t.Fatalf("first = %+v, %v", first, err)
	}
	v.See(func() {
		if len(v.Apps) != 1 {
			t.Fatalf("apps = %d", len(v.Apps))
		}
		app := v.Apps[0]
		if app["type"] != "self_hosted" || app["domain"] != address || app["name"] != name {
			t.Errorf("app = %v", app)
		}
		if policies, _ := app["policies"].([]any); len(policies) != 0 {
			t.Errorf("the list is not born empty: %v", policies)
		}
		if !slices.Contains(v.Tags, cloudflare.Tag) {
			t.Errorf("the tag was not made first: %v", v.Tags)
		}
	})
	wrote := v.Wrote()
	again, err := c.EnsureList(ctx, name, address)
	if err != nil || again.Made || again.Audience != first.Audience || again.ID != first.ID {
		t.Errorf("again = %+v, %v", again, err)
	}
	if v.Wrote() != wrote {
		t.Errorf("the second time wrote: %v", v.Calls[wrote:])
	}
}

func TestListMadeOutsideIsNeverTouched(t *testing.T) {
	c, v := client(t)
	v.Apps = []map[string]any{{"id": "x", "aud": "a", "name": "someone's", "domain": address, "tags": []any{}}}
	_, err := c.EnsureList(context.Background(), name, address)
	if family.KindOf(err) != family.MadeOutside {
		t.Errorf("err = %v", err)
	}
	if v.Wrote() != 0 {
		t.Errorf("wrote: %v", v.Calls)
	}
}

func TestListOnlyUnderTheDomain(t *testing.T) {
	c, v := client(t)
	for _, bad := range []string{"loja-dev.other.dev", cloudflaretest.Domain, "a.b." + cloudflaretest.Domain, "UPPER." + cloudflaretest.Domain} {
		if _, err := c.EnsureList(context.Background(), name, bad); family.KindOf(err) != family.Refused {
			t.Errorf("%s: err = %v", bad, err)
		}
	}
	if _, err := c.EnsureList(context.Background(), "console", address); family.KindOf(err) != family.Refused {
		t.Errorf("a name that is not a door's: %v", err)
	}
	if v.Wrote() != 0 {
		t.Errorf("wrote: %v", v.Calls)
	}
}

func TestGuestGoesOnTheListOnce(t *testing.T) {
	c, v := client(t)
	ctx := context.Background()
	if _, err := c.EnsureList(ctx, name, address); err != nil {
		t.Fatal(err)
	}
	if err := c.EnsureGuest(ctx, name, "ana@example.com"); err != nil {
		t.Fatal(err)
	}
	wrote := v.Wrote()
	if err := c.EnsureGuest(ctx, name, "ana@example.com"); err != nil {
		t.Fatal(err)
	}
	if v.Wrote() != wrote {
		t.Errorf("the second time wrote: %v", v.Calls[wrote:])
	}
	if err := c.EnsureGuest(ctx, name, "bia@example.com"); err != nil {
		t.Fatal(err)
	}
	v.See(func() {
		if len(v.Policies) != 1 || v.Policies[0]["decision"] != "allow" {
			t.Fatalf("policies = %v", v.Policies)
		}
		raw, _ := json.Marshal(v.Policies[0]["include"])
		if string(raw) != `[{"email":{"email":"ana@example.com"}},{"email":{"email":"bia@example.com"}}]` {
			t.Errorf("include = %s", raw)
		}
		on, _ := v.Apps[0]["policies"].([]any)
		if len(on) != 1 || on[0].(map[string]any)["id"] != v.Policies[0]["id"] {
			t.Errorf("the policy is not on the list: %v", on)
		}
		if v.Apps[0]["domain"] != address || v.Apps[0]["name"] != name {
			t.Errorf("the list lost what it was: %v", v.Apps[0])
		}
	})
}

func TestNoErrorCarriesTheGuest(t *testing.T) {
	c, v := client(t)
	ctx := context.Background()
	if _, err := c.EnsureList(ctx, name, address); err != nil {
		t.Fatal(err)
	}
	v.Refuse = "/access/policies"
	err := c.EnsureGuest(ctx, name, "ana@example.com")
	if family.KindOf(err) != family.Refused || strings.Contains(err.Error(), "ana") {
		t.Errorf("err = %v", err)
	}
	if err := c.EnsureGuest(ctx, name, "not an address"); err == nil || strings.Contains(err.Error(), "not an address") {
		t.Errorf("err = %v", err)
	}
}

func theDoor() cloudflare.Door {
	return cloudflare.Door{Name: name, Provider: "//iam.googleapis.com/projects/1/locations/global/workloadIdentityPools/door/providers/access",
		Account: "aleogr-door@aleogr-dev-loja-k7m2.iam.gserviceaccount.com",
		Routes:  door.Routes{address: {{Path: "/", Origin: "https://loja-web.example.run.app"}, {Path: "/api", Origin: "https://loja-api.example.run.app"}}}}
}

func TestDoorIsUploadedClosedAndStoodAtItsAddress(t *testing.T) {
	c, v := client(t)
	ctx := context.Background()
	if err := c.EnsureDoor(ctx, theDoor()); err != nil {
		t.Fatal(err)
	}
	v.See(func() {
		s := v.Scripts[name]
		if s == nil || s.Module != string(door.Worker) || !slices.Contains(s.Tags, cloudflare.Tag) {
			t.Fatalf("script = %+v", s)
		}
		if s.Subdomain {
			t.Error("the vendor's own address was left on: it goes around the guest list")
		}
		var routes door.Routes
		if json.Unmarshal([]byte(s.Bindings["ROUTES"]), &routes) != nil || len(routes[address]) != 2 {
			t.Errorf("ROUTES = %s", s.Bindings["ROUTES"])
		}
		if s.Bindings["PROVIDER"] != theDoor().Provider || s.Bindings["ACCOUNT"] != theDoor().Account {
			t.Errorf("bindings = %v", s.Bindings)
		}
		if v.Domains[address] != name {
			t.Errorf("domains = %v", v.Domains)
		}
	})
	// Again: the program is sent again, the address is not asked for again.
	wrote := v.Wrote()
	if err := c.EnsureDoor(ctx, theDoor()); err != nil {
		t.Fatal(err)
	}
	for _, call := range v.Calls[wrote:] {
		if strings.HasSuffix(call, "/workers/domains") {
			t.Errorf("the address was asked for again: %s", call)
		}
	}
}

func TestDoorNeverReplacesWhatItDidNotMake(t *testing.T) {
	c, v := client(t)
	v.Scripts[name] = &cloudflaretest.Script{}
	if err := c.EnsureDoor(context.Background(), theDoor()); family.KindOf(err) != family.MadeOutside {
		t.Errorf("a Worker of the same name: %v", err)
	}
	if v.Wrote() != 0 {
		t.Errorf("wrote: %v", v.Calls)
	}
	delete(v.Scripts, name)
	v.Scripts["other"] = &cloudflaretest.Script{}
	v.Domains[address] = "other"
	if err := c.EnsureDoor(context.Background(), theDoor()); family.KindOf(err) != family.MadeOutside {
		t.Errorf("an address held by another: %v", err)
	}
	if v.Domains[address] != "other" {
		t.Error("the address was taken")
	}
}

func TestDoorRefusesWhatIsNotOne(t *testing.T) {
	c, v := client(t)
	d := theDoor()
	d.Routes = door.Routes{"loja-dev.other.dev": d.Routes[address]}
	if err := c.EnsureDoor(context.Background(), d); family.KindOf(err) != family.Refused {
		t.Errorf("err = %v", err)
	}
	d = theDoor()
	d.Account = ""
	if err := c.EnsureDoor(context.Background(), d); family.KindOf(err) != family.Refused {
		t.Errorf("err = %v", err)
	}
	if v.Wrote() != 0 {
		t.Errorf("wrote: %v", v.Calls)
	}
}

func TestDoorsAreReadByNameAndMark(t *testing.T) {
	c, v := client(t)
	ctx := context.Background()
	if doors, err := c.Doors(ctx); err != nil || len(doors) != 0 {
		t.Fatalf("with nothing there: %v, %v", doors, err)
	}
	if _, err := c.EnsureList(ctx, name, address); err != nil {
		t.Fatal(err)
	}
	if err := c.EnsureDoor(ctx, theDoor()); err != nil {
		t.Fatal(err)
	}
	v.See(func() {
		// Made outside: the name of a door without the mark, and a Worker
		// of another name; and a door with the mark and no guest list.
		v.Scripts["aleogr-uat-loja"] = &cloudflaretest.Script{}
		v.Domains["loja-uat."+cloudflaretest.Domain] = "aleogr-uat-loja"
		v.Scripts["other"] = &cloudflaretest.Script{Tags: []string{cloudflare.Tag}}
		v.Domains["other."+cloudflaretest.Domain] = "other"
		v.Scripts["aleogr-dev-acme"] = &cloudflaretest.Script{Tags: []string{cloudflare.Tag}}
		v.Domains["acme-dev."+cloudflaretest.Domain] = "aleogr-dev-acme"
	})
	wrote := v.Wrote()
	doors, err := c.Doors(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []cloudflare.Standing{
		{Address: "acme-dev." + cloudflaretest.Domain, Name: "aleogr-dev-acme", Project: "acme", Environment: "dev"},
		{Address: address, Name: name, Project: "loja", Environment: "dev", Closed: true},
	}
	if !slices.Equal(doors, want) {
		t.Errorf("doors = %+v", doors)
	}
	if v.Wrote() != wrote {
		t.Error("reading the doors wrote at the vendor")
	}
}
