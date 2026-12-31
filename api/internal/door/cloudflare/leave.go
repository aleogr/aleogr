package cloudflare

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/aleogr/aleogr/api/internal/family"
)

// What leaves a door (docs/families.md, "Door family, removing and
// opening"). The address stops answering first, then its guest list goes;
// what is already gone is done.

// Detach takes one address off a door made by the console. The door goes on
// answering at its other addresses.
func (c *Cloudflare) Detach(ctx context.Context, name, address string) error {
	account, domain, err := c.place(ctx)
	switch {
	case err != nil:
		return err
	case !doorName.MatchString(name) || !under(address, domain):
		return &family.Error{Kind: family.Refused, Detail: "not the name of a door and an address under the domain"}
	}
	var at []struct {
		ID       string `json:"id"`
		Hostname string `json:"hostname"`
		Service  string `json:"service"`
	}
	if err := c.call(ctx, c.cfg.Token, http.MethodGet, "/accounts/"+account+"/workers/domains?hostname="+url.QueryEscape(address), nil, &at); err != nil {
		return err
	}
	id := ""
	for _, a := range at {
		if a.Hostname != address {
			continue
		}
		if a.Service != name {
			return &family.Error{Kind: family.MadeOutside, Detail: address + " is held by another Worker at the vendor (" + plain(a.Service) + "); it is never taken from it"}
		}
		if id = a.ID; id == "" {
			return &family.Error{Kind: family.Unavailable, Detail: "the vendor did not say how to name " + address}
		}
	}
	if id == "" {
		return nil
	}
	var scripts []struct {
		ID   string   `json:"id"`
		Tags []string `json:"tags"`
	}
	if err := c.call(ctx, c.cfg.Token, http.MethodGet, "/accounts/"+account+"/workers/scripts", nil, &scripts); err != nil {
		return err
	}
	for _, s := range scripts {
		if s.ID == name && !slices.Contains(s.Tags, Tag) {
			return &family.Error{Kind: family.MadeOutside, Detail: "the Worker " + name + " was not made by the console; it is never touched"}
		}
	}
	err = c.call(ctx, c.cfg.Token, http.MethodDelete, "/accounts/"+account+"/workers/domains/"+url.PathEscape(id), nil, nil)
	if family.KindOf(err) == family.NotFound {
		return nil
	}
	return err
}

// RemoveTenantList signs the guests of a tenant out and erases its list.
// The guests of the environment, who also stand at the address, are on
// their own list and stay on it. The list itself goes last: stopped in the
// middle, it is still found, and asked again it goes on. No error carries
// the address of a guest.
func (c *Cloudflare) RemoveTenantList(ctx context.Context, name, tenant string) error {
	list := name + "-" + tenant
	if !doorName.MatchString(name) || !listName.MatchString(list) {
		return &family.Error{Kind: family.Refused, Detail: "not the name of a door and of a tenant"}
	}
	account, _, err := c.place(ctx)
	if err != nil {
		return err
	}
	apps, err := c.applications(ctx, account)
	if err != nil {
		return err
	}
	var app *application
	for i := range apps {
		if apps[i].Name != list {
			continue
		}
		if !slices.Contains(apps[i].Tags, Tag) {
			return &family.Error{Kind: family.MadeOutside, Detail: "the guest list " + list + " was not made by the console; it is never touched"}
		}
		app = &apps[i]
	}
	policies, err := c.policies(ctx, account)
	if err != nil {
		return err
	}
	var own []policy
	for _, p := range policies {
		if p.Name != list {
			continue
		}
		if p.Decision != "allow" {
			return &family.Error{Kind: family.Refused, Detail: "the policy " + list + " does not let guests in; the console does not change it"}
		}
		for _, a := range apps {
			if a.Name != list && a.has(p.ID) {
				return &family.Error{Kind: family.InUse, Detail: "the guests of " + list + " were also let in at " + plain(a.Name) + ", at the vendor; take them off there first"}
			}
		}
		own = append(own, p)
	}
	if app == nil && len(own) == 0 {
		return nil
	}
	users, unread := c.users(ctx, account)
	for _, p := range own {
		for _, raw := range p.Include {
			var r rule
			if json.Unmarshal(raw, &r) != nil || r.Email == nil || r.Email.Email == "" {
				continue
			}
			guest := r.Email.Email
			elsewhere := slices.ContainsFunc(policies, func(o policy) bool { return o.Name != list && o.Decision == "allow" && o.lets(guest) })
			// Until all are out the list is kept: it is what says who they are.
			if left := c.signOut(ctx, account, guest, users, unread, elsewhere); len(left) > 0 {
				return &family.Error{Kind: family.Unavailable, Detail: "a guest of " + list + " could not be signed out, or kept a seat; the list stays until every one is out"}
			}
		}
	}
	for _, p := range own {
		if app != nil {
			if err := c.part(ctx, account, app, p.ID); err != nil {
				return quiet(err)
			}
			// What is sent back next no longer has it.
			app.Policies = slices.DeleteFunc(app.Policies, func(on struct {
				ID string `json:"id"`
			}) bool {
				return on.ID == p.ID
			})
		}
		err := c.call(ctx, c.cfg.Token, http.MethodDelete, "/accounts/"+account+"/access/policies/"+url.PathEscape(p.ID), nil, nil)
		if err != nil && family.KindOf(err) != family.NotFound {
			return quiet(err)
		}
	}
	if app == nil {
		return nil
	}
	err = c.call(ctx, c.cfg.Token, http.MethodDelete, "/accounts/"+account+"/access/apps/"+url.PathEscape(app.ID), nil, nil)
	if family.KindOf(err) == family.NotFound {
		return nil
	}
	return err
}

// TenantList is the guest list of a tenant, made by the console: it may
// stand with no address left, when a removal stopped in the middle.
type TenantList struct {
	Project     string `json:"project"`
	Environment string `json:"environment"`
	Tenant      string `json:"tenant"`
	Address     string `json:"address"`
}

// TenantLists reads the guest lists of tenants, of every environment. It
// only reads.
func (c *Cloudflare) TenantLists(ctx context.Context) ([]TenantList, error) {
	account, _, err := c.place(ctx)
	if err != nil {
		return nil, err
	}
	apps, err := c.applications(ctx, account)
	if err != nil {
		return nil, err
	}
	out := []TenantList{}
	for _, a := range apps {
		// aleogr-<environment>-<project>-<tenant>: none has a hyphen.
		parts := strings.Split(a.Name, "-")
		if len(parts) == 4 && listName.MatchString(a.Name) && slices.Contains(a.Tags, Tag) {
			out = append(out, TenantList{Project: parts[2], Environment: parts[1], Tenant: parts[3], Address: a.Domain})
		}
	}
	slices.SortFunc(out, func(a, b TenantList) int { return strings.Compare(a.Address, b.Address) })
	return out, nil
}
