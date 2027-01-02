package cloudflare

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/aleogr/aleogr/api/internal/door"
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
	case !doorName.MatchString(name) || !hostname.MatchString(address) || address == domain:
		return &family.Error{Kind: family.Refused, Detail: "not the name of a door and one of its addresses"}
	}
	var at []struct {
		ID       string `json:"id"`
		Hostname string `json:"hostname"`
		Service  string `json:"service"`
		Zone     string `json:"zone_name"`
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
		if !under(address, domain) && a.Zone != address {
			return &family.Error{Kind: family.Refused, Detail: address + " is not an address the console gives: it is neither under " + domain + " nor the domain of a project"}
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
	if !doorName.MatchString(name) || !listName.MatchString(name+"-"+tenant) {
		return &family.Error{Kind: family.Refused, Detail: "not the name of a door and of a tenant"}
	}
	return c.removeList(ctx, name+"-"+tenant)
}

// RemoveList signs the guests of an environment out and erases its list.
// They stand at the address of every tenant too: those lists go first.
func (c *Cloudflare) RemoveList(ctx context.Context, name string) error {
	if !doorName.MatchString(name) {
		return &family.Error{Kind: family.Refused, Detail: "not the name of a door"}
	}
	return c.removeList(ctx, name)
}

func (c *Cloudflare) removeList(ctx context.Context, list string) error {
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
	if err := c.askAgain(ctx, account, list, app); err != nil {
		return err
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
			app.leave(p.ID)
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

// RemoveDoor erases a door that no longer answers at any address, its
// Worker.
func (c *Cloudflare) RemoveDoor(ctx context.Context, name string) error {
	if !doorName.MatchString(name) {
		return &family.Error{Kind: family.Refused, Detail: "not the name of a door"}
	}
	account, _, err := c.place(ctx)
	if err != nil {
		return err
	}
	var scripts []struct {
		ID   string   `json:"id"`
		Tags []string `json:"tags"`
	}
	if err := c.call(ctx, c.cfg.Token, http.MethodGet, "/accounts/"+account+"/workers/scripts", nil, &scripts); err != nil {
		return err
	}
	there := false
	for _, s := range scripts {
		if s.ID != name {
			continue
		}
		if !slices.Contains(s.Tags, Tag) {
			return &family.Error{Kind: family.MadeOutside, Detail: "the Worker " + name + " was not made by the console; it is never touched"}
		}
		there = true
	}
	if !there {
		return nil
	}
	var at []struct {
		Hostname string `json:"hostname"`
		Service  string `json:"service"`
	}
	if err := c.call(ctx, c.cfg.Token, http.MethodGet, "/accounts/"+account+"/workers/domains?service="+url.QueryEscape(name), nil, &at); err != nil {
		return err
	}
	for _, a := range at {
		if a.Service == name {
			return &family.Error{Kind: family.InUse, Detail: "the door " + name + " still answers at " + plain(a.Hostname)}
		}
	}
	err = c.call(ctx, c.cfg.Token, http.MethodDelete, "/accounts/"+account+"/workers/scripts/"+url.PathEscape(name), nil, nil)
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

// written is a door as it was uploaded: where it leads, by hostname (a
// list of places, the name of the address it follows, or where it sends the
// visitor), which are open to anyone, what the closed services trust and
// who it acts as. Not there: leads is nil.
type written struct {
	leads          map[string]any
	open           []string
	provider, acts string
}

// readDoor reads back the settings of a door made by the console.
func (c *Cloudflare) readDoor(ctx context.Context, account, name string) (written, error) {
	var out written
	if !doorName.MatchString(name) {
		return out, &family.Error{Kind: family.Refused, Detail: "not the name of a door"}
	}
	var scripts []struct {
		ID   string   `json:"id"`
		Tags []string `json:"tags"`
	}
	if err := c.call(ctx, c.cfg.Token, http.MethodGet, "/accounts/"+account+"/workers/scripts", nil, &scripts); err != nil {
		return out, err
	}
	there := false
	for _, s := range scripts {
		if s.ID != name {
			continue
		}
		if !slices.Contains(s.Tags, Tag) {
			return out, &family.Error{Kind: family.MadeOutside, Detail: "the Worker " + name + " was not made by the console; it is never touched"}
		}
		there = true
	}
	if !there {
		return out, nil
	}
	var said struct {
		Bindings []struct {
			Name string `json:"name"`
			Text string `json:"text"`
		} `json:"bindings"`
	}
	if err := c.call(ctx, c.cfg.Token, http.MethodGet, "/accounts/"+account+"/workers/scripts/"+url.PathEscape(name)+"/settings", nil, &said); err != nil {
		return out, err
	}
	var raw map[string]json.RawMessage
	for _, b := range said.Bindings {
		switch b.Name {
		case "ROUTES":
			_ = json.Unmarshal([]byte(b.Text), &raw)
		case "OPEN":
			if json.Unmarshal([]byte(b.Text), &out.open) != nil {
				return written{}, &family.Error{Kind: family.Unavailable, Detail: "the vendor did not say which addresses of the door " + name + " are open"}
			}
		case "PROVIDER":
			out.provider = b.Text
		case "ACCOUNT":
			out.acts = b.Text
		}
	}
	unread := &family.Error{Kind: family.Unavailable, Detail: "the vendor did not say where the door " + name + " leads"}
	if len(raw) == 0 || out.provider == "" || out.acts == "" {
		return written{}, unread
	}
	out.leads = map[string]any{}
	for address, value := range raw {
		var follows string
		var routes []door.Route
		var away map[string]string
		switch {
		case json.Unmarshal(value, &follows) == nil:
			out.leads[address] = follows
		case json.Unmarshal(value, &routes) == nil:
			out.leads[address] = routes
		case json.Unmarshal(value, &away) == nil && away["to"] != "":
			out.leads[address] = away
		default:
			return written{}, unread
		}
	}
	return out, nil
}

// Leads reads the places a door leads to. No such door: none.
func (c *Cloudflare) Leads(ctx context.Context, name string) ([]door.Route, error) {
	account, _, err := c.place(ctx)
	if err != nil {
		return nil, err
	}
	at, err := c.readDoor(ctx, account, name)
	if err != nil {
		return nil, err
	}
	var out []door.Route
	for _, value := range at.leads {
		routes, _ := value.([]door.Route)
		for _, r := range routes {
			if !slices.Contains(out, r) {
				out = append(out, r)
			}
		}
	}
	slices.SortFunc(out, func(a, b door.Route) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

// Unlead takes one place off a door; everything else in it stays as it
// was. The last place is never taken: the address would lead nowhere.
func (c *Cloudflare) Unlead(ctx context.Context, name, path string) error {
	account, _, err := c.place(ctx)
	if err != nil {
		return err
	}
	at, err := c.readDoor(ctx, account, name)
	if err != nil {
		return err
	}
	changed := false
	for address, value := range at.leads {
		routes, ok := value.([]door.Route)
		if !ok {
			continue
		}
		stay := slices.DeleteFunc(slices.Clone(routes), func(r door.Route) bool { return r.Path == path })
		if len(stay) == len(routes) {
			continue
		}
		if len(stay) == 0 {
			return &family.Error{Kind: family.Refused, Detail: address + " leads only to " + path + ", and without it leads nowhere"}
		}
		at.leads[address], changed = stay, true
	}
	if !changed {
		return nil
	}
	return c.upload(ctx, account, name, at)
}
