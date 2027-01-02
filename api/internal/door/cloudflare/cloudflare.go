// Package cloudflare is the representative of the door family at
// Cloudflare (docs/families.md): a Worker with the address as its custom
// domain, and an Access application in front of it with the guest list.
// It writes with the second token, the one the operator made for it and
// keeps in the secret store; the account is read with the first.
package cloudflare

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aleogr/aleogr/api/internal/door"
	"github.com/aleogr/aleogr/api/internal/family"
)

// Tag marks, at the vendor, what the console made. An application takes
// only letters and digits in a tag (docs/facts.md).
const Tag = "aleogrmanaged"

// The date of the runtime the door was written for.
const compatibility = "2025-01-01"

// settingSize is what one setting of a Worker holds on the free plan
// (docs/facts.md).
const settingSize = 5000

// Config is what the console needs to make doors. It comes from the
// service's settings, never from the repository.
type Config struct {
	Token     string // the token that writes, from the secret store
	ReadToken string // the first token: it reads the domain
	ZoneID    string
	BaseURL   string
	HTTP      *http.Client
}

type Cloudflare struct {
	cfg Config

	mu      sync.Mutex
	account string
	domain  string
}

var (
	zoneID   = regexp.MustCompile(`^[0-9a-f]{32}$`)
	hostname = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)
	doorName = regexp.MustCompile(`^aleogr-[a-z0-9]+-[a-z0-9]+$`)
	// A guest list is of an environment, as its door, or of a tenant of it.
	listName = regexp.MustCompile(`^aleogr-[a-z0-9]+-[a-z0-9]+(-[a-z0-9]+)?$`)
	mail     = regexp.MustCompile(`^[^\s@<>"',;]+@[a-z0-9.-]+\.[a-z]{2,}$`)
)

// Mail tells whether text has the shape of an e-mail address.
func Mail(text string) bool { return len(text) <= 254 && mail.MatchString(text) }

func New(cfg Config) *Cloudflare {
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.cloudflare.com/client/v4"
	}
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: 30 * time.Second}
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	return &Cloudflare{cfg: cfg}
}

// Configured tells whether the settings are all there and well formed.
func (c *Cloudflare) Configured() bool {
	return c != nil && c.cfg.Token != "" && c.cfg.ReadToken != "" && zoneID.MatchString(c.cfg.ZoneID)
}

// place reads, once, the account and the domain the settings point at.
func (c *Cloudflare) place(ctx context.Context) (account, domain string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.account == "" {
		var zone struct {
			Name    string `json:"name"`
			Account struct {
				ID string `json:"id"`
			} `json:"account"`
		}
		if err := c.call(ctx, c.cfg.ReadToken, http.MethodGet, "/zones/"+c.cfg.ZoneID, nil, &zone); err != nil {
			return "", "", err
		}
		if !zoneID.MatchString(zone.Account.ID) || !hostname.MatchString(zone.Name) {
			return "", "", &family.Error{Kind: family.Unavailable, Detail: "the vendor did not say which account holds the domain"}
		}
		c.account, c.domain = zone.Account.ID, zone.Name
	}
	return c.account, c.domain, nil
}

// Domain answers the domain the doors are made under.
func (c *Cloudflare) Domain(ctx context.Context) (string, error) {
	_, domain, err := c.place(ctx)
	return domain, err
}

// under tells whether an address is one level under the domain.
func under(address, domain string) bool {
	name, ok := strings.CutSuffix(address, "."+domain)
	return ok && name != "" && !strings.Contains(name, ".") && hostname.MatchString(address)
}

// zoneOf answers the domain an address is made in, by its identifier: the
// console's own for an address one level under it, or another domain of the
// same account for that domain itself, where a project is launched. Anything
// else is refused.
func (c *Cloudflare) zoneOf(ctx context.Context, address string) (string, error) {
	account, domain, err := c.place(ctx)
	switch {
	case err != nil:
		return "", err
	case under(address, domain):
		return c.cfg.ZoneID, nil
	case !hostname.MatchString(address) || address == domain || strings.HasSuffix(address, "."+domain):
		return "", &family.Error{Kind: family.Refused, Detail: address + " is not an address under " + domain + " nor the domain of a project"}
	}
	var zones []struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Status  string `json:"status"`
		Paused  bool   `json:"paused"`
		Account struct {
			ID string `json:"id"`
		} `json:"account"`
	}
	if err := c.call(ctx, c.cfg.ReadToken, http.MethodGet, "/zones?name="+url.QueryEscape(address), nil, &zones); err != nil {
		return "", err
	}
	for _, z := range zones {
		if z.Name != address || z.Account.ID != account || !zoneID.MatchString(z.ID) {
			continue
		}
		if z.Status != "active" || z.Paused {
			return "", &family.Error{Kind: family.Refused, Detail: address + " is not active at Cloudflare: it does not answer for it"}
		}
		return z.ID, nil
	}
	return "", &family.Error{Kind: family.Refused, Detail: address + " is not a domain the console reaches at Cloudflare"}
}

// Team answers the address the guests sign in at: the one whose tokens a
// closed service is told to trust.
func (c *Cloudflare) Team(ctx context.Context) (string, error) {
	account, _, err := c.place(ctx)
	if err != nil {
		return "", err
	}
	var org struct {
		Domain string `json:"auth_domain"`
	}
	if err := c.call(ctx, c.cfg.Token, http.MethodGet, "/accounts/"+account+"/access/organizations", nil, &org); err != nil {
		return "", err
	}
	if !hostname.MatchString(org.Domain) {
		return "", &family.Error{Kind: family.Unavailable, Detail: "the vendor did not say where the guests sign in"}
	}
	return org.Domain, nil
}

// List is the guest list of an address, as the vendor keeps it.
type List struct {
	ID       string
	Audience string // what a guest's token is signed for
	Made     bool   // made by this call
}

type destination struct {
	Type string `json:"type"`
	URI  string `json:"uri"`
}

type application struct {
	ID           string        `json:"id"`
	Name         string        `json:"name"`
	Audience     string        `json:"aud"`
	Type         string        `json:"type"`
	Domain       string        `json:"domain"`
	Tags         []string      `json:"tags"`
	Destinations []destination `json:"destinations"`
	Policies     []standing    `json:"policies"`
}

// standing is a policy as an application names it.
type standing struct {
	ID       string `json:"id"`
	Decision string `json:"decision"`
}

// leave forgets a policy that was taken off.
func (a *application) leave(policy string) {
	a.Policies = slices.DeleteFunc(a.Policies, func(on standing) bool { return on.ID == policy })
}

func (a application) covers(address string) bool {
	if a.Domain == address {
		return true
	}
	for _, d := range a.Destinations {
		if d.URI == address {
			return true
		}
	}
	return false
}

func (c *Cloudflare) applications(ctx context.Context, account string) ([]application, error) {
	var all []application
	for page := 1; page <= 20; page++ {
		var got []application
		if err := c.call(ctx, c.cfg.Token, http.MethodGet, "/accounts/"+account+"/access/apps?per_page=100&page="+strconv.Itoa(page), nil, &got); err != nil {
			return nil, err
		}
		all = append(all, got...)
		if len(got) < 100 {
			return all, nil
		}
	}
	return nil, &family.Error{Kind: family.Unavailable, Detail: "the account has more guest lists than the console reads"}
}

// EnsureList closes an address: it makes the guest list in front of it,
// born with nobody on it. An address already closed by a list the console
// did not make is left alone, and said.
func (c *Cloudflare) EnsureList(ctx context.Context, name, address string) (List, error) {
	account, _, err := c.place(ctx)
	switch {
	case err != nil:
		return List{}, err
	case !listName.MatchString(name):
		return List{}, &family.Error{Kind: family.Refused, Detail: "not the name of a door"}
	}
	if _, err := c.zoneOf(ctx, address); err != nil {
		return List{}, err
	}
	apps, err := c.applications(ctx, account)
	if err != nil {
		return List{}, err
	}
	for _, a := range apps {
		if a.Name != name && !a.covers(address) {
			continue
		}
		switch {
		case !slices.Contains(a.Tags, Tag) || a.Name != name:
			return List{}, &family.Error{Kind: family.MadeOutside, Detail: "a guest list for " + address + " (or named " + name +
				") exists at the vendor and was not made by the console; it is never touched"}
		case !a.covers(address) || a.Audience == "":
			return List{}, &family.Error{Kind: family.Refused, Detail: "the guest list " + name + " does not stand in front of " + address + " any more"}
		}
		return List{ID: a.ID, Audience: a.Audience}, nil
	}
	// A tag is made first, then given.
	var tags []struct {
		Name string `json:"name"`
	}
	if err := c.call(ctx, c.cfg.Token, http.MethodGet, "/accounts/"+account+"/access/tags", nil, &tags); err != nil {
		return List{}, err
	}
	if !slices.ContainsFunc(tags, func(t struct {
		Name string `json:"name"`
	}) bool {
		return t.Name == Tag
	}) {
		if err := c.call(ctx, c.cfg.Token, http.MethodPost, "/accounts/"+account+"/access/tags", map[string]any{"name": Tag}, nil); err != nil {
			return List{}, err
		}
	}
	var made application
	err = c.call(ctx, c.cfg.Token, http.MethodPost, "/accounts/"+account+"/access/apps", map[string]any{
		"name": name, "type": "self_hosted", "domain": address,
		"destinations":         []map[string]string{{"type": "public", "uri": address}},
		"session_duration":     "24h",
		"app_launcher_visible": false,
		"tags":                 []string{Tag},
		"policies":             []any{},
	}, &made)
	if err != nil {
		return List{}, err
	}
	if made.ID == "" || made.Audience == "" {
		return List{}, &family.Error{Kind: family.Unavailable, Detail: "the vendor did not say what the guest list signs its tokens for"}
	}
	return List{ID: made.ID, Audience: made.Audience, Made: true}, nil
}

// ofDoor finds every guest list the console made for the environment of a
// door: its own first, then the ones of its tenants.
func ofDoor(apps []application, name string) (own *application, tenants []*application) {
	for i := range apps {
		if !slices.Contains(apps[i].Tags, Tag) || !listName.MatchString(apps[i].Name) {
			continue
		}
		if apps[i].Name == name {
			own = &apps[i]
		} else if strings.HasPrefix(apps[i].Name, name+"-") {
			tenants = append(tenants, &apps[i])
		}
	}
	return own, tenants
}

// EnsureTenantList closes the address of a tenant: a guest list of its own,
// where the guests of the environment also stand, as at every address of it
// (docs/families.md, "Tenants"). The list of the environment comes first.
func (c *Cloudflare) EnsureTenantList(ctx context.Context, name, tenant, address string) (List, error) {
	if !doorName.MatchString(name) || !listName.MatchString(name+"-"+tenant) {
		return List{}, &family.Error{Kind: family.Refused, Detail: "not the name of a door and of a tenant"}
	}
	list, err := c.EnsureList(ctx, name+"-"+tenant, address)
	if err != nil {
		return List{}, err
	}
	account, _, err := c.place(ctx)
	if err != nil {
		return List{}, err
	}
	apps, err := c.applications(ctx, account)
	if err != nil {
		return List{}, err
	}
	own, tenants := ofDoor(apps, name)
	if own == nil {
		return List{}, &family.Error{Kind: family.NotFound, Detail: "the guest list " + name + " is not there"}
	}
	// One just made may not show among the others yet: it is as it was born.
	of := &application{ID: list.ID, Name: name + "-" + tenant, Domain: address, Tags: []string{Tag}}
	of.Destinations = append(of.Destinations, destination{Type: "public", URI: address})
	if i := slices.IndexFunc(tenants, func(a *application) bool { return a.ID == list.ID }); i >= 0 {
		of = tenants[i]
	}
	policies, err := c.policies(ctx, account)
	if err != nil {
		return List{}, err
	}
	for _, p := range policies {
		// One off the list of the environment was left behind by a removal:
		// who is on it was taken off.
		if p.Name == name && p.Decision == "allow" && own.has(p.ID) {
			if err := c.join(ctx, account, of, p.ID); err != nil {
				return List{}, err
			}
		}
	}
	return list, nil
}

// Signed answers what each guest list the console made for the environment
// of a door signs its tokens for, by the name of the list.
func (c *Cloudflare) Signed(ctx context.Context, name string) (map[string]string, error) {
	account, _, err := c.place(ctx)
	if err != nil {
		return nil, err
	}
	apps, err := c.applications(ctx, account)
	if err != nil {
		return nil, err
	}
	own, all := ofDoor(apps, name)
	if own != nil {
		all = append(all, own)
	}
	out := map[string]string{}
	for _, a := range all {
		out[a.Name] = a.Audience
	}
	return out, nil
}

type rule struct {
	Email *struct {
		Email string `json:"email"`
	} `json:"email,omitempty"`
}

type policy struct {
	ID       string            `json:"id"`
	Name     string            `json:"name"`
	Decision string            `json:"decision"`
	Include  []json.RawMessage `json:"include"`
	// What narrows the list, made at the vendor: sent back as it came,
	// because leaving it out could let more people in.
	Exclude []json.RawMessage `json:"exclude"`
	Require []json.RawMessage `json:"require"`
}

// with is the policy as it is sent back, with another list of people.
func (p policy) with(include []json.RawMessage) map[string]any {
	body := map[string]any{"name": p.Name, "decision": p.Decision, "include": include}
	if len(p.Exclude) > 0 {
		body["exclude"] = p.Exclude
	}
	if len(p.Require) > 0 {
		body["require"] = p.Require
	}
	return body
}

// lets tells whether the policy names this one person.
func (p policy) lets(guest string) bool {
	return slices.ContainsFunc(p.Include, func(raw json.RawMessage) bool { return isGuest(raw, guest) })
}

func isGuest(raw json.RawMessage, guest string) bool {
	var r rule
	return json.Unmarshal(raw, &r) == nil && r.Email != nil && strings.EqualFold(r.Email.Email, guest)
}

// EnsureGuest puts one guest on the list of an environment, or of a tenant
// of it, beside whoever is there. The address of the guest is someone's personal data: it goes to
// the vendor and nowhere else, and no error carries it.
func (c *Cloudflare) EnsureGuest(ctx context.Context, name, guest string) error {
	return quiet(c.ensureGuest(ctx, name, guest))
}

func (c *Cloudflare) ensureGuest(ctx context.Context, name, guest string) error {
	account, _, err := c.place(ctx)
	switch {
	case err != nil:
		return err
	case !listName.MatchString(name) || !Mail(guest):
		return &family.Error{Kind: family.Refused, Detail: "not the name of a guest list and the e-mail of a guest"}
	}
	apps, err := c.applications(ctx, account)
	if err != nil {
		return err
	}
	app, tenants := ofDoor(apps, name)
	if app == nil {
		return &family.Error{Kind: family.NotFound, Detail: "the guest list " + name + " is not there"}
	}
	policies, err := c.policies(ctx, account)
	if err != nil {
		return err
	}
	entry, _ := json.Marshal(map[string]any{"email": map[string]string{"email": guest}})
	var found *policy
	for i := range policies {
		if policies[i].Name == name {
			found = &policies[i]
		}
	}
	id := ""
	switch {
	case found == nil:
		var made policy
		if err := c.call(ctx, c.cfg.Token, http.MethodPost, "/accounts/"+account+"/access/policies",
			map[string]any{"name": name, "decision": "allow", "include": []json.RawMessage{entry}}, &made); err != nil {
			return err
		}
		id = made.ID
	case found.Decision != "allow":
		return &family.Error{Kind: family.Refused, Detail: "the policy " + name + " at the vendor does not allow guests in; the console does not change it"}
	default:
		id = found.ID
		include := found.Include
		if !app.has(id) {
			// Left behind by a removal that stopped in the middle: whoever
			// is on it was taken off, and must not come back with this one.
			include = nil
		}
		if len(include) == 0 || !found.lets(guest) {
			if err := c.call(ctx, c.cfg.Token, http.MethodPut, "/accounts/"+account+"/access/policies/"+url.PathEscape(id),
				found.with(append(slices.Clone(include), entry)), nil); err != nil {
				return err
			}
		}
	}
	if id == "" {
		return &family.Error{Kind: family.Unavailable, Detail: "the vendor did not name the policy of the guest list"}
	}
	// Who is on the list of the environment opens every address of it.
	for _, a := range append([]*application{app}, tenants...) {
		if err := c.join(ctx, account, a, id); err != nil {
			return err
		}
	}
	return nil
}

// join lets a policy in at an application, beside the ones that are there.
func (c *Cloudflare) join(ctx context.Context, account string, app *application, policy string) error {
	if app.has(policy) {
		return nil
	}
	return c.stand(ctx, account, app, append(app.policies(), policy))
}

// part takes a policy off an application; the others stay.
func (c *Cloudflare) part(ctx context.Context, account string, app *application, policy string) error {
	if !app.has(policy) {
		return nil
	}
	ids := []string{}
	for _, p := range app.Policies {
		if p.ID != policy {
			ids = append(ids, p.ID)
		}
	}
	return c.stand(ctx, account, app, ids)
}

func (a application) has(policy string) bool {
	for _, p := range a.Policies {
		if p.ID == policy {
			return true
		}
	}
	return false
}

// stand says which policies let people in at an application. The whole
// application is sent back.
func (c *Cloudflare) stand(ctx context.Context, account string, app *application, policies []string) error {
	of := []map[string]any{}
	for i, id := range policies {
		of = append(of, map[string]any{"id": id, "precedence": i + 1})
	}
	destinations := []map[string]string{}
	for _, d := range app.Destinations {
		destinations = append(destinations, map[string]string{"type": d.Type, "uri": d.URI})
	}
	return c.call(ctx, c.cfg.Token, http.MethodPut, "/accounts/"+account+"/access/apps/"+url.PathEscape(app.ID), map[string]any{
		"name": app.Name, "type": "self_hosted", "domain": app.Domain, "destinations": destinations,
		"session_duration": "24h", "app_launcher_visible": false, "tags": app.Tags, "policies": of,
	}, nil)
}

// quiet keeps the kind of an error and drops what the vendor said: it may
// quote the guest back.
func quiet(err error) error {
	if err == nil {
		return nil
	}
	return &family.Error{Kind: family.KindOf(err), Detail: "the guest list could not be changed at the vendor"}
}

// upload writes the program of a door whole, with where it leads: by
// hostname, a list of places, the name of the address it follows or where
// it sends the visitor.
func (c *Cloudflare) upload(ctx context.Context, account, name string, w written) error {
	routes, _ := json.Marshal(w.leads)
	if len(routes) > settingSize {
		return &family.Error{Kind: family.Refused, Detail: "the places this door leads to do not fit in one setting of the vendor (5 KB)"}
	}
	settings := []map[string]string{
		{"type": "plain_text", "name": "ROUTES", "text": string(routes)},
		{"type": "plain_text", "name": "PROVIDER", "text": w.provider},
		{"type": "plain_text", "name": "ACCOUNT", "text": w.acts},
	}
	if open := openSetting(w.open); open != "" {
		settings = append(settings, map[string]string{"type": "plain_text", "name": "OPEN", "text": open})
	}
	metadata, _ := json.Marshal(map[string]any{
		"main_module":        door.WorkerFile,
		"compatibility_date": compatibility,
		"tags":               []string{Tag},
		"bindings":           settings,
	})
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, _ := form.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {`form-data; name="metadata"`}, "Content-Type": {"application/json"}})
	_, _ = part.Write(metadata)
	part, _ = form.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {`form-data; name="` + door.WorkerFile + `"; filename="` + door.WorkerFile + `"`},
		"Content-Type":        {"application/javascript+module"}})
	_, _ = part.Write(door.Worker)
	_ = form.Close()
	script := "/accounts/" + account + "/workers/scripts/" + url.PathEscape(name)
	if err := c.send(ctx, c.cfg.Token, http.MethodPut, script, form.FormDataContentType(), body.Bytes(), nil); err != nil {
		return err
	}
	// The door answers only at its addresses, behind their guest list: the
	// address the vendor gives every Worker would go around the list.
	return c.call(ctx, c.cfg.Token, http.MethodPost, script+"/subdomain", map[string]any{"enabled": false, "previews_enabled": false}, nil)
}

// Door is what a door is made of.
type Door struct {
	Name   string
	Routes door.Routes
	// Also are the addresses of tenants: each leads where Same, one of the
	// addresses of Routes, does.
	Also     []string
	Same     string
	Provider string // what the closed services trust the guest tokens through
	Account  string // who the door acts as when it calls them
}

// EnsureDoor uploads the program of the door with where it leads, and
// stands it at each address. A program of that name the console did not
// make is never replaced.
func (c *Cloudflare) EnsureDoor(ctx context.Context, d Door) error {
	account, domain, err := c.place(ctx)
	if err != nil {
		return err
	}
	if !doorName.MatchString(d.Name) || len(d.Routes) == 0 || d.Provider == "" || d.Account == "" {
		return &family.Error{Kind: family.Refused, Detail: "not a door: it takes a name, where it leads and who it acts as"}
	}
	if len(d.Also) > 0 && d.Routes[d.Same] == nil {
		return &family.Error{Kind: family.Refused, Detail: "the address of a tenant leads where one of the door does"}
	}
	addresses := slices.Clone(d.Also)
	for address := range d.Routes {
		addresses = append(addresses, address)
	}
	zones := map[string]string{}
	for _, address := range addresses {
		if zones[address], err = c.zoneOf(ctx, address); err != nil {
			return err
		}
	}
	var scripts []struct {
		ID   string   `json:"id"`
		Tags []string `json:"tags"`
	}
	if err := c.call(ctx, c.cfg.Token, http.MethodGet, "/accounts/"+account+"/workers/scripts", nil, &scripts); err != nil {
		return err
	}
	for _, s := range scripts {
		if s.ID == d.Name && !slices.Contains(s.Tags, Tag) {
			return &family.Error{Kind: family.MadeOutside, Detail: "a Worker named " + d.Name + " exists at the vendor and was not made by the console; it is never touched"}
		}
	}
	// The program is sent whole: the address of a tenant and the clean alias
	// that stand at this door already go on answering, whoever asked for this.
	leads := map[string]any{}
	// On the project's own domain it may be open to anyone, with the clean
	// alias sending the visitor there: both stay as they are.
	var now written
	if slices.ContainsFunc(addresses, func(a string) bool { return !under(a, domain) }) {
		if now, err = c.readDoor(ctx, account, d.Name); err != nil {
			return err
		}
	}
	if d.Same != "" {
		var held []struct {
			Hostname string `json:"hostname"`
			Service  string `json:"service"`
		}
		if err := c.call(ctx, c.cfg.Token, http.MethodGet, "/accounts/"+account+"/workers/domains?zone_id="+c.cfg.ZoneID, nil, &held); err != nil {
			return err
		}
		project, _ := ofName(d.Name)
		for _, h := range held {
			if h.Service == d.Name && (h.Hostname == project+"."+domain || under(h.Hostname, domain) && strings.HasSuffix(h.Hostname, "-"+d.Same)) {
				leads[h.Hostname] = d.Same
				if redirects(now.leads[h.Hostname]) != "" {
					leads[h.Hostname] = now.leads[h.Hostname]
				}
			}
		}
		for _, address := range d.Also {
			leads[address] = d.Same
		}
	}
	var open []string
	for address, routes := range d.Routes.Sorted() {
		leads[address] = routes
		if slices.Contains(now.open, address) {
			open = append(open, address)
		}
	}
	if err := c.upload(ctx, account, d.Name, written{leads: leads, open: open, provider: d.Provider, acts: d.Account}); err != nil {
		return err
	}
	slices.Sort(addresses)
	for _, address := range addresses {
		held, err := c.heldBy(ctx, account, address)
		switch {
		case err != nil:
			return err
		case held == d.Name:
			continue
		case held != "":
			return heldByAnother(address, held)
		}
		if err := c.attach(ctx, account, d.Name, address, zones[address]); err != nil {
			return err
		}
	}
	return nil
}

func (c *Cloudflare) call(ctx context.Context, token, method, path string, body, result any) error {
	var raw []byte
	kind := ""
	if body != nil {
		raw, _ = json.Marshal(body)
		kind = "application/json"
	}
	return c.send(ctx, token, method, path, kind, raw, result)
}

// send is the only way out of this package.
func (c *Cloudflare) send(ctx context.Context, token, method, path, kind string, body []byte, result any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.cfg.BaseURL+path, bytes.NewReader(body))
	if err != nil {
		return &family.Error{Kind: family.Unavailable}
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if kind != "" {
		req.Header.Set("Content-Type", kind)
	}
	res, err := c.cfg.HTTP.Do(req)
	if err != nil {
		// The error of the client may carry the address, never the token.
		return &family.Error{Kind: family.Unavailable, Detail: "the vendor did not answer"}
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNoContent && result == nil {
		// Done, with nothing to say: a removal may answer so.
		return nil
	}
	answer, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	if res.StatusCode == http.StatusOK && result == nil && len(answer) == 0 {
		return nil
	}
	var envelope struct {
		Success bool            `json:"success"`
		Result  json.RawMessage `json:"result"`
		Errors  []struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"errors"`
	}
	parsed := json.Unmarshal(answer, &envelope) == nil
	if res.StatusCode < 200 || res.StatusCode > 299 || !parsed || !envelope.Success {
		said := "the vendor answered " + strconv.Itoa(res.StatusCode)
		if parsed && len(envelope.Errors) > 0 {
			said += ": " + plain(envelope.Errors[0].Message) + " (code " + strconv.Itoa(envelope.Errors[0].Code) + ")"
		}
		k := family.Unavailable
		switch res.StatusCode {
		case http.StatusUnauthorized:
			k = family.Expired
		case http.StatusForbidden:
			k = family.Refused
		case http.StatusNotFound:
			k = family.NotFound
		case http.StatusTooManyRequests:
			k = family.TooManyCalls
		case http.StatusBadRequest:
			k = family.Refused
		}
		return &family.Error{Kind: k, Detail: said}
	}
	if result != nil && len(envelope.Result) > 0 && string(envelope.Result) != "null" {
		if err := json.Unmarshal(envelope.Result, result); err != nil {
			return &family.Error{Kind: family.Unavailable, Detail: "the vendor's answer could not be read"}
		}
	}
	return nil
}

// plain keeps what the vendor said short and on one line.
func plain(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

// Standing is a door of the console as it stands at the vendor: the address
// it answers at, and whose it is.
type Standing struct {
	Address     string `json:"address"`
	Name        string `json:"name"`
	Project     string `json:"project"`
	Environment string `json:"environment"`
	// Closed: a guest list stands in front of the address, and asks.
	Closed bool `json:"closed"`
	// Own: the address is the project's own domain, and not one under the
	// console's.
	Own bool `json:"own,omitempty"`
	// To is where the address only sends the visitor: the clean alias of a
	// project that is open at its own domain.
	To string `json:"to,omitempty"`
}

// Doors reads the doors of the console: the addresses under the domain, and
// the domains of projects, held by a Worker that has the name of a door and the mark of the console. A
// Worker with the name and without the mark was made outside: it is no door
// of the console. It only reads.
func (c *Cloudflare) Doors(ctx context.Context) ([]Standing, error) {
	account, domain, err := c.place(ctx)
	if err != nil {
		return nil, err
	}
	var scripts []struct {
		ID   string   `json:"id"`
		Tags []string `json:"tags"`
	}
	if err := c.call(ctx, c.cfg.Token, http.MethodGet, "/accounts/"+account+"/workers/scripts", nil, &scripts); err != nil {
		return nil, err
	}
	marked := map[string]bool{}
	for _, s := range scripts {
		if doorName.MatchString(s.ID) && slices.Contains(s.Tags, Tag) {
			marked[s.ID] = true
		}
	}
	if len(marked) == 0 {
		return []Standing{}, nil
	}
	var at []struct {
		Hostname string `json:"hostname"`
		Service  string `json:"service"`
		Zone     string `json:"zone_name"`
	}
	if err := c.call(ctx, c.cfg.Token, http.MethodGet, "/accounts/"+account+"/workers/domains", nil, &at); err != nil {
		return nil, err
	}
	apps, err := c.applications(ctx, account)
	if err != nil {
		return nil, err
	}
	policies, err := c.policies(ctx, account)
	if err != nil {
		return nil, err
	}
	doors := []Standing{}
	for _, a := range at {
		own := a.Hostname == a.Zone && a.Hostname != domain
		if !marked[a.Service] || !(own || under(a.Hostname, domain)) {
			continue
		}
		// aleogr-<environment>-<project>: neither has a hyphen.
		parts := strings.Split(a.Service, "-")
		d := Standing{Address: a.Hostname, Name: a.Service, Environment: parts[1], Project: parts[2], Own: own}
		for _, app := range apps {
			if app.covers(a.Hostname) && app.asks(policies) {
				d.Closed = true
			}
		}
		if !d.Closed && a.Hostname == d.Project+"."+domain {
			at, err := c.readDoor(ctx, account, d.Name)
			if err != nil {
				return nil, err
			}
			d.To = strings.TrimPrefix(redirects(at.leads[a.Hostname]), "https://")
		}
		doors = append(doors, d)
	}
	slices.SortFunc(doors, func(a, b Standing) int { return strings.Compare(a.Address, b.Address) })
	return doors, nil
}
