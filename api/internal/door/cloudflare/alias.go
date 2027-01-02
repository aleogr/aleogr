package cloudflare

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/aleogr/aleogr/api/internal/door"
	"github.com/aleogr/aleogr/api/internal/family"
)

// The clean alias of a project (decisions 23 and 78): one more address of
// the door of the environment it points to, behind the same guest list. Its
// name is the one of the project alone, so there is one at most.

// ofName takes the name of a door apart, aleogr-<environment>-<project>:
// neither has a hyphen.
func ofName(name string) (project, environment string) {
	parts := strings.Split(name, "-")
	return parts[2], parts[1]
}

// AliasAt tells at which environments of a project its clean alias is, and
// whether each has it whole: the door answers at it and the guest list
// closes it. What stopped in the middle is there and not whole.
func (c *Cloudflare) AliasAt(ctx context.Context, project string) (map[string]bool, error) {
	account, domain, err := c.place(ctx)
	if err != nil {
		return nil, err
	}
	doors, err := c.Doors(ctx)
	if err != nil {
		return nil, err
	}
	apps, err := c.applications(ctx, account)
	if err != nil {
		return nil, err
	}
	alias := project + "." + domain
	out := map[string]bool{}
	for _, d := range doors {
		if d.Address == alias {
			out[d.Environment] = false
		}
	}
	for _, a := range apps {
		if !a.covers(alias) || !slices.Contains(a.Tags, Tag) || !doorName.MatchString(a.Name) {
			continue
		}
		_, environment := ofName(a.Name)
		_, stands := out[environment]
		out[environment] = stands
	}
	return out, nil
}

// EnsureAlias gives the clean alias to the door of an environment: the
// guest list closes it first, and only then the door answers at it. It is
// taken from no other: RemoveAlias comes before.
func (c *Cloudflare) EnsureAlias(ctx context.Context, name string) error {
	account, domain, err := c.place(ctx)
	switch {
	case err != nil:
		return err
	case !doorName.MatchString(name):
		return &family.Error{Kind: family.Refused, Detail: "not the name of a door"}
	}
	project, environment := ofName(name)
	alias, main := project+"."+domain, project+"-"+environment+"."+domain
	apps, err := c.applications(ctx, account)
	if err != nil {
		return err
	}
	own, _ := ofDoor(apps, name)
	if own == nil {
		return &family.Error{Kind: family.NotFound, Detail: "the guest list " + name + " is not there, and an address is not opened without one"}
	}
	for _, a := range apps {
		if a.ID != own.ID && a.covers(alias) {
			return &family.Error{Kind: family.MadeOutside, Detail: "the guest list " + plain(a.Name) + " stands in front of " + alias + " at the vendor; it is never taken from it"}
		}
	}
	held, err := c.heldBy(ctx, account, alias)
	if err != nil {
		return err
	}
	if held != "" && held != name {
		return heldByAnother(alias, held)
	}
	at, err := c.readDoor(ctx, account, name)
	if err != nil {
		return err
	}
	if _, leads := at.leads[main].([]door.Route); !leads {
		return &family.Error{Kind: family.NotFound, Detail: "the door " + name + " does not answer at " + main + ", and the clean alias leads where it does"}
	}
	if !own.covers(alias) {
		own.Destinations = append(own.Destinations, destination{Type: "public", URI: alias})
		if err := c.stand(ctx, account, own, own.policies()); err != nil {
			return err
		}
	}
	if at.leads[alias] != main {
		at.leads[alias] = main
		if err := c.upload(ctx, account, name, at.leads, at.provider, at.acts); err != nil {
			return err
		}
	}
	if held == name {
		return nil
	}
	return c.attach(ctx, account, name, alias, c.cfg.ZoneID)
}

// RemoveAlias takes the clean alias off the door of an environment, and
// then off its guest list. The environment goes on as it is.
func (c *Cloudflare) RemoveAlias(ctx context.Context, name string) error {
	account, domain, err := c.place(ctx)
	switch {
	case err != nil:
		return err
	case !doorName.MatchString(name):
		return &family.Error{Kind: family.Refused, Detail: "not the name of a door"}
	}
	project, _ := ofName(name)
	alias := project + "." + domain
	if err := c.Detach(ctx, name, alias); err != nil {
		return err
	}
	apps, err := c.applications(ctx, account)
	if err != nil {
		return err
	}
	own, _ := ofDoor(apps, name)
	if own == nil || !own.covers(alias) {
		return nil
	}
	own.Destinations = slices.DeleteFunc(own.Destinations, func(d destination) bool { return d.URI == alias })
	return c.stand(ctx, account, own, own.policies())
}

// policies are the ones that stand at an application, in their order.
func (a application) policies() []string {
	ids := []string{}
	for _, p := range a.Policies {
		ids = append(ids, p.ID)
	}
	return ids
}

// heldBy answers which Worker holds an address. None: empty.
func (c *Cloudflare) heldBy(ctx context.Context, account, address string) (string, error) {
	var at []struct {
		Hostname string `json:"hostname"`
		Service  string `json:"service"`
	}
	if err := c.call(ctx, c.cfg.Token, http.MethodGet, "/accounts/"+account+"/workers/domains?hostname="+url.QueryEscape(address), nil, &at); err != nil {
		return "", err
	}
	held := ""
	for _, a := range at {
		if a.Hostname == address {
			held = a.Service
		}
	}
	return held, nil
}

func heldByAnother(address, held string) error {
	return &family.Error{Kind: family.MadeOutside, Detail: address + " is held by another Worker at the vendor (" + plain(held) + "); it is never taken from it"}
}

// attach stands a door at an address nobody holds, in the domain it is of.
func (c *Cloudflare) attach(ctx context.Context, account, name, address, zone string) error {
	return c.call(ctx, c.cfg.Token, http.MethodPut, "/accounts/"+account+"/workers/domains", map[string]any{
		"hostname": address, "service": name, "zone_id": zone, "environment": "production"}, nil)
}
