package cloudflare

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"

	"github.com/aleogr/aleogr/api/internal/door"
	"github.com/aleogr/aleogr/api/internal/family"
)

// An address open to anyone (decision 77). Its guest list stays where it
// is, with who is on it, and stops asking: a policy of its own lets
// everyone by. Closing takes that policy off, and the same list asks again.
// The program of the door has to say so too, so neither alone opens
// anything.

// openPolicy is the name of what lets everyone by. A guest list never has a
// space in its name, so it is never taken for one.
func openPolicy(name string) string { return "open " + name }

// asks tells whether a guest list stops who is not on it.
func (a application) asks(policies []policy) bool {
	for _, on := range a.Policies {
		if on.Decision == "bypass" || slices.ContainsFunc(policies, func(p policy) bool { return p.ID == on.ID && p.Decision == "bypass" }) {
			return false
		}
	}
	return true
}

// redirects answers where a place of a door sends the visitor, as a whole
// address. Empty: it does not.
func redirects(lead any) string {
	m, _ := lead.(map[string]string)
	return m["to"]
}

// ownList finds the guest list that stands in front of the project's own
// domain, at the door that answers there.
func (c *Cloudflare) ownList(ctx context.Context, name, address string) (account string, own *application, at written, err error) {
	account, domain, err := c.place(ctx)
	switch {
	case err != nil:
		return "", nil, at, err
	case !doorName.MatchString(name) || !hostname.MatchString(address) || address == domain || under(address, domain):
		return "", nil, at, &family.Error{Kind: family.Refused, Detail: "only the address of an environment on the project's own domain opens to anyone"}
	}
	apps, err := c.applications(ctx, account)
	if err != nil {
		return "", nil, at, err
	}
	own, _ = ofDoor(apps, name)
	if own == nil || !own.covers(address) {
		return "", nil, at, &family.Error{Kind: family.NotFound, Detail: "the guest list " + name + " does not stand in front of " + address}
	}
	at, err = c.readDoor(ctx, account, name)
	if err != nil {
		return "", nil, at, err
	}
	if _, leads := at.leads[address].([]door.Route); !leads {
		return "", nil, at, &family.Error{Kind: family.NotFound, Detail: "the door " + name + " does not answer at " + address}
	}
	return account, own, at, nil
}

// Open opens an address to anyone. The door is told first, and the guest
// list stops asking last: until then nobody else enters.
func (c *Cloudflare) Open(ctx context.Context, name, address string) error {
	account, own, at, err := c.ownList(ctx, name, address)
	if err != nil {
		return err
	}
	if !slices.Contains(at.open, address) {
		at.open = append(at.open, address)
		if err := c.upload(ctx, account, name, at); err != nil {
			return err
		}
	}
	policies, err := c.policies(ctx, account)
	if err != nil {
		return err
	}
	id := ""
	for _, p := range policies {
		if p.Name != openPolicy(name) {
			continue
		}
		if p.Decision != "bypass" {
			return &family.Error{Kind: family.Refused, Detail: "the policy \"" + p.Name + "\" at the vendor is not the one that lets everyone by; the console does not change it"}
		}
		id = p.ID
	}
	if id == "" {
		var made policy
		if err := c.call(ctx, c.cfg.Token, http.MethodPost, "/accounts/"+account+"/access/policies", map[string]any{
			"name": openPolicy(name), "decision": "bypass", "include": []any{map[string]any{"everyone": map[string]any{}}}}, &made); err != nil {
			return err
		}
		if id = made.ID; id == "" {
			return &family.Error{Kind: family.Unavailable, Detail: "the vendor did not name the policy that lets everyone by"}
		}
	}
	return c.join(ctx, account, own, id)
}

// Shut puts the guest list in front of an address again, with who was on
// it. The list asks first; then the clean alias, which led here, no longer
// answers, and the door refuses who did not come through the list.
func (c *Cloudflare) Shut(ctx context.Context, name, address string) error {
	account, own, at, err := c.ownList(ctx, name, address)
	if err != nil {
		return err
	}
	if err := c.askAgain(ctx, account, name, own); err != nil {
		return err
	}
	project, _ := ofName(name)
	_, domain, err := c.place(ctx)
	if err != nil {
		return err
	}
	alias, changed := project+"."+domain, slices.Contains(at.open, address)
	if redirects(at.leads[alias]) != "" {
		if err := c.Detach(ctx, name, alias); err != nil {
			return err
		}
		delete(at.leads, alias)
		changed = true
	}
	if !changed {
		return nil
	}
	at.open = slices.DeleteFunc(at.open, func(a string) bool { return a == address })
	return c.upload(ctx, account, name, at)
}

// askAgain takes off a guest list what lets everyone by, and erases it. app
// nil: the list is gone, and what it left behind goes.
func (c *Cloudflare) askAgain(ctx context.Context, account, name string, app *application) error {
	policies, err := c.policies(ctx, account)
	if err != nil {
		return err
	}
	for _, p := range policies {
		if p.Name != openPolicy(name) || p.Decision != "bypass" {
			continue
		}
		if app != nil {
			if err := c.part(ctx, account, app, p.ID); err != nil {
				return err
			}
			app.leave(p.ID)
		}
		err := c.call(ctx, c.cfg.Token, http.MethodDelete, "/accounts/"+account+"/access/policies/"+url.PathEscape(p.ID), nil, nil)
		if err != nil && family.KindOf(err) != family.NotFound {
			return err
		}
	}
	return nil
}

// Redirect makes the clean alias of a project send the visitor to its own
// domain, once that is open (decision 78). It has no guest list: it says
// only where the project is. It is taken from no other door.
func (c *Cloudflare) Redirect(ctx context.Context, name, address string) error {
	account, own, at, err := c.ownList(ctx, name, address)
	if err != nil {
		return err
	}
	policies, err := c.policies(ctx, account)
	if err != nil {
		return err
	}
	if own.asks(policies) || !slices.Contains(at.open, address) {
		return &family.Error{Kind: family.Refused, Detail: address + " is not open to anyone, and the clean alias leads to it only when it is"}
	}
	_, domain, err := c.place(ctx)
	if err != nil {
		return err
	}
	project, _ := ofName(name)
	alias, to := project+"."+domain, "https://"+address
	held, err := c.heldBy(ctx, account, alias)
	if err != nil {
		return err
	}
	if held != "" && held != name {
		return heldByAnother(alias, held)
	}
	if redirects(at.leads[alias]) != to {
		at.leads[alias] = map[string]string{"to": to}
		if err := c.upload(ctx, account, name, at); err != nil {
			return err
		}
	}
	if held == name {
		return nil
	}
	return c.attach(ctx, account, name, alias, c.cfg.ZoneID)
}

func openSetting(open []string) string {
	if len(open) == 0 {
		return ""
	}
	open = slices.Clone(open)
	slices.Sort(open)
	raw, _ := json.Marshal(slices.Compact(open))
	return string(raw)
}
