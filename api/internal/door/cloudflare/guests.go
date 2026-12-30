package cloudflare

import (
	"context"
	"encoding/json"
	"net/http"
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

// Guests is the guest list of an environment.
type Guests struct {
	Guests []Guest `json:"guests"`
	// Others counts what else lets people in at the vendor and is not one
	// e-mail: the console did not write it, and says it is there.
	Others int `json:"others"`
	// SignIns: the last sign-ins and the seats were read. They take a
	// permission the token may not have; the list is read without them.
	SignIns bool `json:"signIns"`
	Used    int  `json:"used"`
	Seats   int  `json:"seats"`
}

// list finds the guest list of a door, made by the console.
func (c *Cloudflare) list(ctx context.Context, account, name string) (*application, error) {
	if !doorName.MatchString(name) {
		return nil, &family.Error{Kind: family.Refused, Detail: "not the name of a door"}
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
		if policies[i].Decision != "allow" {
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
