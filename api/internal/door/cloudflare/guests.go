package cloudflare

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aleogr/aleogr/api/internal/family"
)

// Seats is how many guests the free plan takes, over every list of the
// account (docs/facts.md).
const Seats = 50

// Guest is one person on a guest list. The address is someone's personal
// data: it is answered to the list's own screen and written nowhere.
type Guest struct {
	Email string `json:"email"`
	// LastSignIn is absent for a guest who never came in.
	LastSignIn *time.Time `json:"lastSignIn,omitempty"`
}

// Guests is the guest list of an environment, or of a tenant of it.
type Guests struct {
	Guests []Guest `json:"guests"`
	// Others counts what else lets people in at the vendor and is not one
	// e-mail: the console did not write it, and says it is there.
	Others int `json:"others"`
	// Environment counts, on the list of a tenant, the guests of its
	// environment: they stand at this address too, and are on their own list.
	Environment int `json:"environment,omitempty"`
	// SignIns: the last sign-ins and the seats were read. They take a
	// permission the token may not have; the list is read without them.
	SignIns bool `json:"signIns"`
	Used    int  `json:"used"`
	Seats   int  `json:"seats"`
}

// list finds a guest list made by the console, by its name.
func (c *Cloudflare) list(ctx context.Context, account, name string) (*application, error) {
	if !listName.MatchString(name) {
		return nil, &family.Error{Kind: family.Refused, Detail: "not the name of a guest list"}
	}
	apps, err := c.applications(ctx, account)
	if err != nil {
		return nil, err
	}
	for i := range apps {
		if apps[i].Name == name && slices.Contains(apps[i].Tags, Tag) {
			return &apps[i], nil
		}
	}
	return nil, &family.Error{Kind: family.NotFound, Detail: "the guest list " + name + " is not there"}
}

func (c *Cloudflare) policies(ctx context.Context, account string) ([]policy, error) {
	var all []policy
	for page := 1; page <= 20; page++ {
		var got []policy
		if err := c.call(ctx, c.cfg.Token, http.MethodGet, "/accounts/"+account+"/access/policies?per_page=100&page="+strconv.Itoa(page), nil, &got); err != nil {
			return nil, err
		}
		all = append(all, got...)
		if len(got) < 100 {
			return all, nil
		}
	}
	return nil, &family.Error{Kind: family.Unavailable, Detail: "the account has more policies than the console reads"}
}

type user struct {
	Email   string `json:"email"`
	Seat    string `json:"seat_uid"`
	Access  bool   `json:"access_seat"`
	Gateway bool   `json:"gateway_seat"`
	Last    string `json:"last_successful_login"`
}

func (c *Cloudflare) users(ctx context.Context, account string) ([]user, error) {
	var all []user
	for page := 1; page <= 20; page++ {
		var got []user
		if err := c.call(ctx, c.cfg.Token, http.MethodGet, "/accounts/"+account+"/access/users?per_page=100&page="+strconv.Itoa(page), nil, &got); err != nil {
			return nil, err
		}
		all = append(all, got...)
		if len(got) < 100 {
			return all, nil
		}
	}
	return nil, &family.Error{Kind: family.Unavailable, Detail: "the account has more users than the console reads"}
}

// GuestsOf reads who is on the guest list of a door. It only reads.
func (c *Cloudflare) GuestsOf(ctx context.Context, name string) (Guests, error) {
	out := Guests{Guests: []Guest{}, Seats: Seats}
	account, _, err := c.place(ctx)
	if err != nil {
		return out, err
	}
	app, err := c.list(ctx, account, name)
	if err != nil {
		return out, err
	}
	policies, err := c.policies(ctx, account)
	if err != nil {
		return out, err
	}
	for _, on := range app.Policies {
		i := slices.IndexFunc(policies, func(p policy) bool { return p.ID == on.ID })
		if i < 0 {
			// Attached and not among the reusable ones: made at the vendor.
			out.Others++
			continue
		}
		if strings.HasPrefix(name, policies[i].Name+"-") && doorName.MatchString(policies[i].Name) && policies[i].Decision == "allow" {
			out.Environment += len(policies[i].Include)
			continue
		}
		if policies[i].Name == openPolicy(name) && policies[i].Decision == "bypass" {
			// The address is open: that is said where the address is.
			continue
		}
		if policies[i].Name != name || policies[i].Decision != "allow" {
			// Not the console's: it cannot take anyone off it.
			out.Others++
			continue
		}
		for _, raw := range policies[i].Include {
			var r rule
			if json.Unmarshal(raw, &r) != nil || r.Email == nil || r.Email.Email == "" {
				out.Others++
				continue
			}
			if !slices.ContainsFunc(out.Guests, func(g Guest) bool { return strings.EqualFold(g.Email, r.Email.Email) }) {
				out.Guests = append(out.Guests, Guest{Email: r.Email.Email})
			}
		}
	}
	users, err := c.users(ctx, account)
	if err != nil {
		// The list was read: what is missing is said, not hidden behind an
		// error.
		return out, nil
	}
	out.SignIns = true
	for _, u := range users {
		if u.Access || u.Gateway {
			out.Used++
		}
		last, err := time.Parse(time.RFC3339, u.Last)
		if err != nil || last.IsZero() {
			continue
		}
		for i := range out.Guests {
			if strings.EqualFold(out.Guests[i].Email, u.Email) {
				out.Guests[i].LastSignIn = &last
			}
		}
	}
	return out, nil
}

// What may be left to do for a guest who is already off the list.
const (
	NotErased    = "erase"    // the emptied policy is still at the vendor, in front of nothing
	NotSignedOut = "sign out" // a session of theirs may still be open
	NotFreed     = "seat"     // they still take a seat
)

// RemoveGuest takes one guest off the list of a door, signs them out and
// gives their seat back when no other list names them. The list comes
// first, so that a stop in the middle never leaves the door open to them.
// What could not be done after it comes back by name; asked again, only
// what is missing is done.
func (c *Cloudflare) RemoveGuest(ctx context.Context, name, guest string) ([]string, error) {
	left, err := c.removeGuest(ctx, name, guest)
	return left, quiet(err)
}

func (c *Cloudflare) removeGuest(ctx context.Context, name, guest string) ([]string, error) {
	account, _, err := c.place(ctx)
	switch {
	case err != nil:
		return nil, err
	case !listName.MatchString(name) || !Mail(guest):
		return nil, &family.Error{Kind: family.Refused, Detail: "not the name of a guest list and the e-mail of a guest"}
	}
	apps, err := c.applications(ctx, account)
	if err != nil {
		return nil, err
	}
	app, tenants := ofDoor(apps, name)
	if app == nil {
		return nil, &family.Error{Kind: family.NotFound, Detail: "the guest list " + name + " is not there"}
	}
	policies, err := c.policies(ctx, account)
	if err != nil {
		return nil, err
	}
	left := []string{}
	elsewhere := false
	for _, p := range policies {
		if p.Name != name {
			elsewhere = elsewhere || p.Decision == "allow" && p.lets(guest)
			continue
		}
		if p.Decision != "allow" {
			return nil, &family.Error{Kind: family.Refused, Detail: "the policy " + name + " does not let guests in; the console does not change it"}
		}
		at := "/accounts/" + account + "/access/policies/" + url.PathEscape(p.ID)
		stay := slices.DeleteFunc(slices.Clone(p.Include), func(raw json.RawMessage) bool { return isGuest(raw, guest) })
		switch {
		case app.has(p.ID) && len(stay) == len(p.Include):
			// Not on it.
		case app.has(p.ID) && len(stay) > 0:
			if err := c.call(ctx, c.cfg.Token, http.MethodPut, at, p.with(stay), nil); err != nil {
				return nil, err
			}
		default:
			// Nobody stays: the list goes back to how it is born. It leaves
			// the addresses of the tenants first: stopped in the middle, the
			// guest still shows on the list, to be taken off again.
			for _, a := range append(tenants, app) {
				if err := c.part(ctx, account, a, p.ID); err != nil {
					return nil, err
				}
			}
			if c.call(ctx, c.cfg.Token, http.MethodDelete, at, nil, nil) != nil {
				left = append(left, NotErased)
			}
		}
	}

	users, unread := c.users(ctx, account)
	return append(left, c.signOut(ctx, account, guest, users, unread, elsewhere)...), nil
}

// signOut ends the sessions of one who left a list, and gives their seat
// back when no other list names them. What could not be done comes back by
// name.
func (c *Cloudflare) signOut(ctx context.Context, account, guest string, users []user, unread error, elsewhere bool) []string {
	var left []string
	who := slices.IndexFunc(users, func(u user) bool { return strings.EqualFold(u.Email, guest) })
	spelled := guest
	if who >= 0 {
		spelled = users[who].Email
	}
	out := false
	err := c.call(ctx, c.cfg.Token, http.MethodPost, "/accounts/"+account+"/access/organizations/revoke_user", map[string]any{"email": spelled}, &out)
	if (err != nil || !out) && (unread != nil || who >= 0) {
		// One who never came in has nothing to be signed out of.
		left = append(left, NotSignedOut)
	}
	switch {
	case elsewhere:
	case unread != nil:
		left = append(left, NotFreed)
	case who >= 0 && users[who].Access && !users[who].Gateway:
		if c.call(ctx, c.cfg.Token, http.MethodPatch, "/accounts/"+account+"/access/seats",
			[]map[string]any{{"seat_uid": users[who].Seat, "access_seat": false, "gateway_seat": false}}, nil) != nil {
			left = append(left, NotFreed)
		}
	}
	return left
}
