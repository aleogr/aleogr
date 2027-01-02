// Package gcp is the representative of Google Cloud in the cloud family.
// This file only reads; what creates and changes is in write.go, and is
// only ever called by a task. The access is borrowed from the operator with the smallest
// scope each service accepts (docs/facts.md): where the vendor has no
// read-only scope, the scope allows more than this package ever does.
package gcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/family"
)

const (
	maxBody = 8 << 20
	// How many calls about one box run at the same time.
	together = 8
	// A list that never ends is cut here.
	maxPages = 50

	hostAccounts  = "accounts.google.com"
	hostOAuth     = "oauth2.googleapis.com"
	hostProjects  = "cloudresourcemanager.googleapis.com"
	hostRun       = "run.googleapis.com"
	hostSQL       = "sqladmin.googleapis.com"
	hostScheduler = "cloudscheduler.googleapis.com"
	hostStorage   = "storage.googleapis.com"
	hostRegistry  = "artifactregistry.googleapis.com"

	scopePrefix = "https://www.googleapis.com/auth/"
	consoleURL  = "https://console.cloud.google.com"

	// TurnedOff is said of a part of a box whose service is turned off
	// there, or in the box of the console itself.
	TurnedOff = "turned off"

	// SchedulesPart is the part of a box that holds its schedules.
	SchedulesPart = "Cloud Scheduler jobs"

	// SomeRegions is said of a part of a box read in every region but the
	// ones named: the rest of the part is shown.
	SomeRegions = "some regions"

	// NotAsked is said of a part the console leaves unread by choice: the
	// access it would take is never asked for.
	NotAsked = "not asked"
)

// The scopes asked of the operator, each with what it means in plain words.
// Tested against the vendor on 15 December 2026; the one for networks was
// seen refused and then read in the vendor's page on 18 December 2026
// (docs/facts.md).
var scopes = []struct{ name, plain string }{
	{"cloud-platform.read-only", "Google Cloud: read (projects, storage, image registries)"},
	{"compute.readonly", "Compute Engine: read (private networks)"},
	{"run.readonly", "Cloud Run: read"},
	{"sqlservice.admin", "Cloud SQL: administer. The vendor has no read-only access for it; the console only reads"},
	{"cloud-scheduler", "Cloud Scheduler: control. The vendor has no read-only access for it; the console only reads"},
}

// The scope asked when the access is raised to write. Services, jobs,
// secrets and registries accept no narrower one (docs/families.md).
var writeScopes = []struct{ name, plain string }{
	{"cloud-platform", "Google Cloud: full access, to create, change and remove. The console acts only on what carries its marks"},
}

// Config is how the console presents itself to Google. It comes from the
// service configuration, never from the repository.
type Config struct {
	ClientID     string // of an OAuth client of the type "Web application"
	ClientSecret string
	RedirectURL  string // the public address of the connection's callback

	// BillingTable is where the operator's billing export is, as
	// "project.dataset.table". Empty: costs cannot be read.
	BillingTable string

	// BaseURL, when set, stands in for the vendor: each host becomes a
	// folder below it. Only for tests.
	BaseURL string
	HTTP    *http.Client     // nil: a client with a short timeout
	Now     func() time.Time // nil: time.Now
}

// GCP answers the contract of the cloud family.
type GCP struct {
	cfg Config
	// write: this one borrows the access that can write.
	write bool
}

// Writer returns the same representative asking for the access that can
// write. Nothing else differs.
func (g *GCP) Writer() *GCP {
	if g == nil {
		return nil
	}
	return &GCP{cfg: g.cfg, write: true}
}

func (g *GCP) asks() []struct{ name, plain string } {
	if g.write {
		return writeScopes
	}
	return scopes
}

// CanWrite tells whether an access lent to the writer can write: the
// operator may leave a box unticked at the vendor's page.
func (g *GCP) CanWrite(access family.Access) bool {
	if access.Granted == nil {
		return true
	}
	for _, s := range access.Granted {
		if s == scopePrefix+writeScopes[0].name {
			return true
		}
	}
	return false
}

// New returns the representative for cfg.
func New(cfg Config) *GCP {
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: 20 * time.Second}
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &GCP{cfg: cfg}
}

func (g *GCP) at(host string) string {
	if g.cfg.BaseURL != "" {
		return g.cfg.BaseURL + "/" + host
	}
	return "https://" + host
}

// Configured tells whether every needed value was given.
func (g *GCP) Configured() bool {
	return g != nil && g.cfg.ClientID != "" && g.cfg.ClientSecret != "" && g.cfg.RedirectURL != ""
}

// AuthorizeURL is where the operator authorizes the console. challenge is
// the PKCE challenge of the attempt.
func (g *GCP) AuthorizeURL(state, challenge string) string {
	asked := make([]string, len(g.asks()))
	for i, s := range g.asks() {
		asked[i] = scopePrefix + s.name
	}
	return g.at(hostAccounts) + "/o/oauth2/v2/auth?" + url.Values{
		"client_id":             {g.cfg.ClientID},
		"redirect_uri":          {g.cfg.RedirectURL},
		"response_type":         {"code"},
		"scope":                 {strings.Join(asked, " ")},
		"state":                 {state},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		// A renewal is only given with these two.
		"access_type": {"offline"},
		"prompt":      {"consent"},
	}.Encode()
}

// Exchange turns the code the vendor sent back into a borrowed access.
func (g *GCP) Exchange(ctx context.Context, code, verifier string) (family.Access, error) {
	return g.token(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {code},
		"code_verifier": {verifier}, "redirect_uri": {g.cfg.RedirectURL}})
}

// Renew exchanges a renewal for a new access. The vendor gives no new
// renewal: the same one keeps working.
func (g *GCP) Renew(ctx context.Context, renewal string) (family.Access, error) {
	return g.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {renewal}})
}

func (g *GCP) token(ctx context.Context, form url.Values) (family.Access, error) {
	form.Set("client_id", g.cfg.ClientID)
	form.Set("client_secret", g.cfg.ClientSecret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.at(hostOAuth)+"/token", strings.NewReader(form.Encode()))
	if err != nil {
		return family.Access{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	now := g.cfg.Now()
	res, err := g.cfg.HTTP.Do(req)
	if err != nil {
		return family.Access{}, unavailable(err)
	}
	defer res.Body.Close()
	var answer struct {
		Token     string `json:"access_token"`
		ExpiresIn int64  `json:"expires_in"`
		Renewal   string `json:"refresh_token"`
		RenewalIn int64  `json:"refresh_token_expires_in"`
		Scope     string `json:"scope"`
		Error     string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&answer); err != nil {
		return family.Access{}, &family.Error{Kind: family.Unavailable, Detail: "the token answer could not be read (status " + strconv.Itoa(res.StatusCode) + ")"}
	}
	switch {
	case answer.Error == "invalid_grant" && form.Get("grant_type") == "refresh_token":
		return family.Access{}, &family.Error{Kind: family.Expired, Detail: answer.Error}
	case answer.Error != "":
		return family.Access{}, &family.Error{Kind: family.Refused, Detail: answer.Error}
	case answer.Token == "":
		return family.Access{}, &family.Error{Kind: family.Unavailable, Detail: "the token answer brought no token"}
	}
	access := family.Access{Token: answer.Token, Renewal: answer.Renewal}
	if answer.ExpiresIn > 0 {
		access.TokenEnds = now.Add(time.Duration(answer.ExpiresIn) * time.Second)
	}
	if answer.RenewalIn > 0 {
		access.RenewalEnds = now.Add(time.Duration(answer.RenewalIn) * time.Second)
	}
	if answer.Scope != "" {
		access.Granted = strings.Fields(answer.Scope)
	}
	return access, nil
}

// Revoke takes a borrowed access back at the vendor, its renewal with it.
// It changes nothing else there.
func (g *GCP) Revoke(ctx context.Context, token string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.at(hostOAuth)+"/revoke",
		strings.NewReader(url.Values{"token": {token}}.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := g.cfg.HTTP.Do(req)
	if err != nil {
		return unavailable(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return &family.Error{Kind: family.Refused, Detail: "the vendor answered " + strconv.Itoa(res.StatusCode) + " to taking the access back"}
	}
	return nil
}

// Account tells whose access it is. The console asks Google Cloud for no
// identity, so there is no name to tell: the sign-in is a separate thing.
func (g *GCP) Account(ctx context.Context, token string) (string, error) { return "", nil }

// Reach tells what the access may do, as the vendor said when it lent it.
func (g *GCP) Reach(ctx context.Context, access family.Access) (family.Reach, error) {
	reach := family.Reach{Accounts: []string{}, Can: []string{}, Manage: "https://myaccount.google.com/connections",
		Sees: "Every project the operator's account sees at the vendor. Secrets in the vault are not listed: the vendor only allows that with full access, which the console does not ask for."}
	granted := map[string]bool{}
	for _, s := range access.Granted {
		granted[strings.TrimPrefix(s, scopePrefix)] = true
	}
	if g.write {
		reach.Sees = "Every project the operator's account sees at the vendor, with everything the account may do there. The console acts only on what carries its marks."
	}
	var missing []string
	for _, s := range g.asks() {
		// A vendor that did not say what it granted granted what was asked.
		if access.Granted == nil || granted[s.name] {
			reach.Can = append(reach.Can, s.plain)
		} else {
			missing = append(missing, s.plain)
		}
	}
	if len(missing) > 0 {
		reach.Sees += " Not granted when connecting, so not read: " + strings.Join(missing, "; ") + "."
	}
	return reach, nil
}

// Boxes lists every project the access sees, except the ones being deleted.
func (g *GCP) Boxes(ctx context.Context, access family.Access) ([]cloud.Box, error) {
	raws, _, err := g.list(ctx, access.Token, g.at(hostProjects)+"/v3/projects:search", "projects", "pageSize", "500")
	if err != nil {
		return nil, err
	}
	now := g.cfg.Now().UTC()
	boxes := make([]cloud.Box, 0, len(raws))
	for _, raw := range raws {
		var p struct {
			ID      string            `json:"projectId"`
			Name    string            `json:"displayName"`
			Parent  string            `json:"parent"`
			State   string            `json:"state"`
			Labels  map[string]string `json:"labels"`
			Created string            `json:"createTime"`
		}
		if err := json.Unmarshal(raw, &p); err != nil || p.ID == "" {
			return nil, &family.Error{Kind: family.Unavailable, Detail: "a project could not be read"}
		}
		// The vendor keeps listing a project for 30 days after its deletion
		// was asked. It no longer exists for the console.
		if p.State == "DELETE_REQUESTED" {
			continue
		}
		status := cloud.Unknown
		if p.State == "ACTIVE" {
			status = cloud.Fine
		}
		if p.Name == "" {
			p.Name = p.ID
		}
		boxes = append(boxes, cloud.Box{ID: p.ID, Name: p.Name, Where: p.Parent, Status: status, Said: p.State,
			Link:   consoleURL + "/home/dashboard?project=" + url.QueryEscape(p.ID),
			Labels: labels(p.Labels), Managed: cloud.Managed(p.Labels), ReadAt: now, Properties: raw})
	}
	sort.Slice(boxes, func(a, b int) bool { return boxes[a].ID < boxes[b].ID })
	return boxes, nil
}

// part is one kind of resource of a box and how it is read.
type part struct {
	what  string // in the vendor's words
	scope string // without it the part is not asked at all
	read  func(ctx context.Context, token, box string) ([]cloud.Resource, []string, error)
}

func (g *GCP) parts() []part {
	return []part{
		{"Cloud Run services", "run.readonly", g.regional(hostRun, "/v2", "/v1", "services", g.service)},
		{"Cloud Run jobs", "run.readonly", g.regional(hostRun, "/v2", "/v1", "jobs", g.job)},
		{SchedulesPart, "cloud-scheduler", g.regional(hostScheduler, "/v1", "/v1", "jobs", g.scheduled)},
		{"Artifact Registry repositories", "cloud-platform.read-only", g.regional(hostRegistry, "/v1", "/v1", "repositories", g.registry)},
		{"Cloud SQL instances", "sqlservice.admin", g.inside(g.global(func(box string) string {
			return g.at(hostSQL) + "/v1/projects/" + url.PathEscape(box) + "/instances"
		}, g.database))},
		{"Cloud Storage buckets", "cloud-platform.read-only", g.copies(g.global(func(box string) string {
			return g.at(hostStorage) + "/storage/v1/b?project=" + url.QueryEscape(box)
		}, g.bucket))},
		{"VPC networks", "compute.readonly", g.global(func(box string) string {
			return g.compute(box) + "/global/networks"
		}, g.network)},
	}
}

// Resources reads what is in one box. A part that cannot be read is said,
// beside the parts that could.
func (g *GCP) Resources(ctx context.Context, access family.Access, box string) (cloud.Reading, error) {
	if !plain(box) {
		return cloud.Reading{}, &family.Error{Kind: family.NotFound}
	}
	granted := map[string]bool{}
	for _, s := range access.Granted {
		granted[strings.TrimPrefix(s, scopePrefix)] = true
	}
	parts := g.parts()
	type found struct {
		resources []cloud.Resource
		regions   []string
		err       error
		asked     bool
	}
	results := make([]found, len(parts))
	var wait sync.WaitGroup
	for i, p := range parts {
		if access.Granted != nil && !granted[p.scope] {
			continue
		}
		results[i].asked = true
		wait.Add(1)
		go func(i int, p part) {
			defer wait.Done()
			results[i].resources, results[i].regions, results[i].err = p.read(ctx, access.Token, box)
		}(i, p)
	}
	wait.Wait()

	reading := cloud.Reading{Resources: []cloud.Resource{}, Regions: []string{}, ReadAt: g.cfg.Now().UTC(),
		NotRead: []cloud.NotRead{{What: "Secret Manager secrets", Kind: NotAsked,
			Why: "listing them takes the full access, which the console does not ask for; their names show with the service that uses them"}}}
	regions := map[string]bool{}
	for i, r := range results {
		switch {
		case !r.asked:
			reading.NotRead = append(reading.NotRead, cloud.NotRead{What: parts[i].what, Kind: string(family.Refused),
				Why: "the access for it was not granted when connecting"})
			continue
		case r.err != nil:
			// The whole connection ended: nothing else is worth telling.
			if family.KindOf(r.err) == family.Expired {
				return cloud.Reading{}, r.err
			}
			kind := string(family.KindOf(r.err))
			why := r.err.Error()
			var off *turnedOff
			var some *someRegions
			switch {
			case errors.As(r.err, &off):
				kind = TurnedOff
			case errors.As(r.err, &some):
				kind, why = SomeRegions, strings.Join(some.regions, ", ")
			}
			reading.NotRead = append(reading.NotRead, cloud.NotRead{What: parts[i].what, Kind: kind, Why: why})
		}
		reading.Resources = append(reading.Resources, r.resources...)
		for _, region := range r.regions {
			regions[region] = true
		}
	}
	for region := range regions {
		reading.Regions = append(reading.Regions, region)
	}
	sort.Strings(reading.Regions)
	sort.SliceStable(reading.Resources, func(a, b int) bool {
		x, y := reading.Resources[a], reading.Resources[b]
		if x.Kind != y.Kind {
			return x.Kind < y.Kind
		}
		return x.ID < y.ID
	})
	return reading, nil
}

type mapper func(box string, raw json.RawMessage) (cloud.Resource, error)

// global reads a kind the vendor lists for the whole box in one address.
func (g *GCP) global(address func(box string) string, to mapper) func(context.Context, string, string) ([]cloud.Resource, []string, error) {
	return func(ctx context.Context, token, box string) ([]cloud.Resource, []string, error) {
		raws, _, err := g.list(ctx, token, address(box), "items")
		if err != nil {
			return nil, nil, err
		}
		all, err := g.mapAll(box, raws, to)
		var regions []string
		for _, r := range all {
			if r.Region != "" {
				regions = append(regions, r.Region)
			}
		}
		return all, regions, err
	}
}

// inside adds, to each database instance that is on, the databases in it
// and the accounts that sign in to it as themselves. An instance that is
// stopped is not asked: what is inside is read only while it is on. When
// the vendor refuses for one that is on, the instance is still shown,
// with the reason.
func (g *GCP) inside(read func(context.Context, string, string) ([]cloud.Resource, []string, error)) func(context.Context, string, string) ([]cloud.Resource, []string, error) {
	return func(ctx context.Context, token, box string) ([]cloud.Resource, []string, error) {
		all, regions, err := read(ctx, token, box)
		for i, r := range all {
			if r.Kind != cloud.DatabaseInstance || r.Status != cloud.Fine {
				continue
			}
			names := func(what string, keep func(name, kind string) bool) ([]string, error) {
				raws, _, err := g.list(ctx, token, g.instance(box, r.Name)+"/"+what, "items")
				if err != nil {
					return nil, err
				}
				out := []string{}
				for _, raw := range raws {
					var one struct {
						Name string `json:"name"`
						Type string `json:"type"`
					}
					if json.Unmarshal(raw, &one) == nil && one.Name != "" && keep(one.Name, one.Type) {
						out = append(out, one.Name)
					}
				}
				sort.Strings(out)
				return out, nil
			}
			// "postgres" is the vendor's own database, in every instance.
			databases, failed := names("databases", func(name, _ string) bool { return name != "postgres" })
			var users []string
			if failed == nil {
				users, failed = names("users", func(_, kind string) bool { return kind == "CLOUD_IAM_SERVICE_ACCOUNT" })
			}
			if failed != nil {
				if family.KindOf(failed) == family.Expired {
					return nil, nil, failed
				}
				all[i].Fields["insideUnread"] = string(family.KindOf(failed))
				continue
			}
			all[i].Fields["databases"], all[i].Fields["databaseUsers"] = databases, users
		}
		return all, regions, err
	}
}

// regional reads a kind the vendor keeps region by region. It first asks
// for every region at once; where the vendor refuses that, it asks which
// regions exist and reads each one.
func (g *GCP) regional(host, version, locationsVersion, key string, to mapper) func(context.Context, string, string) ([]cloud.Resource, []string, error) {
	return func(ctx context.Context, token, box string) ([]cloud.Resource, []string, error) {
		base := g.at(host) + version + "/projects/" + url.PathEscape(box) + "/locations/"
		raws, status, err := g.list(ctx, token, base+"-/"+key, key)
		if err == nil {
			all, err := g.mapAll(box, raws, to)
			return all, []string{"every region"}, err
		}
		if status != http.StatusBadRequest && status != http.StatusNotFound && status != http.StatusNotImplemented {
			return nil, nil, err
		}
		places, _, err := g.list(ctx, token, g.at(host)+locationsVersion+"/projects/"+url.PathEscape(box)+"/locations", "locations")
		if err != nil {
			return nil, nil, err
		}
		var regions []string
		for _, raw := range places {
			var l struct {
				ID string `json:"locationId"`
			}
			if json.Unmarshal(raw, &l) == nil && plain(l.ID) {
				regions = append(regions, l.ID)
			}
		}
		var (
			wait   sync.WaitGroup
			mu     sync.Mutex
			all    []cloud.Resource
			read   []string
			failed []string
			first  error
			slots  = make(chan struct{}, together)
		)
		for _, region := range regions {
			wait.Add(1)
			go func(region string) {
				defer wait.Done()
				slots <- struct{}{}
				defer func() { <-slots }()
				raws, _, err := g.list(ctx, token, base+url.PathEscape(region)+"/"+key, key)
				var got []cloud.Resource
				if err == nil {
					got, err = g.mapAll(box, raws, to)
				}
				mu.Lock()
				defer mu.Unlock()
				all = append(all, got...)
				if err == nil {
					read = append(read, region)
					return
				}
				failed = append(failed, region)
				if first == nil || family.KindOf(err) == family.Expired {
					first = err
				}
			}(region)
		}
		wait.Wait()
		// One region that fails does not hide the others: it is named.
		if first != nil && len(read) > 0 && family.KindOf(first) != family.Expired {
			sort.Strings(failed)
			first = &someRegions{regions: failed, said: first}
		}
		return all, read, first
	}
}

// withoutValues takes the values of variables, what a scheduled job sends
// and anything whose name says it is a password, a key or a token out of
// what the vendor answered: the contract shows their names, never what
// they hold. Where a value was, cloud.Hidden stays.
func withoutValues(raw json.RawMessage) json.RawMessage {
	var whole any
	if json.Unmarshal(raw, &whole) != nil {
		return nil
	}
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			// What a scheduled job sends may carry a secret: only the
			// names of its headers and attributes stay.
			for _, target := range []string{"httpTarget", "appEngineHttpTarget", "pubsubTarget"} {
				if t, ok := v[target].(map[string]any); ok {
					for _, sent := range []string{"body", "data"} {
						if _, ok := t[sent]; ok {
							t[sent] = cloud.Hidden
						}
					}
					for _, named := range []string{"headers", "attributes"} {
						if pairs, ok := t[named].(map[string]any); ok {
							names := make([]any, 0, len(pairs))
							for name := range pairs {
								names = append(names, name)
							}
							sort.Slice(names, func(i, j int) bool { return names[i].(string) < names[j].(string) })
							t[named] = names
						}
					}
				}
			}
			for k, inner := range v {
				if list, ok := inner.([]any); ok && k == "env" {
					for _, e := range list {
						if variable, ok := e.(map[string]any); ok {
							if _, ok := variable["value"]; ok {
								variable["value"] = cloud.Hidden
							}
						}
					}
				}
				if _, ok := inner.(string); ok && namesSecret(k) {
					v[k] = cloud.Hidden
					continue
				}
				walk(inner)
			}
		case []any:
			for _, inner := range v {
				walk(inner)
			}
		}
	}
	walk(whole)
	clean, err := json.Marshal(whole)
	if err != nil {
		return nil
	}
	return clean
}

// namesSecret tells whether the name of a property says its value is a
// password, a key or a token. Only a value written there is taken out; a
// reference to where a secret lives is not a value.
func namesSecret(name string) bool {
	name = strings.ToLower(name)
	for _, word := range []string{"password", "passwd", "privatekey", "clientsecret", "apikey"} {
		if strings.Contains(name, word) {
			return true
		}
	}
	return strings.HasSuffix(name, "token")
}

func (g *GCP) mapAll(box string, raws []json.RawMessage, to mapper) ([]cloud.Resource, error) {
	now := g.cfg.Now().UTC()
	all := make([]cloud.Resource, 0, len(raws))
	for _, raw := range raws {
		r, err := to(box, raw)
		if err != nil {
			return all, &family.Error{Kind: family.Unavailable, Detail: "a resource could not be read: " + err.Error()}
		}
		if r.Fields == nil {
			r.Fields = map[string]any{}
		}
		r.Labels, r.Managed = labels(r.Labels), cloud.Managed(r.Labels)
		r.ReadAt, r.Properties = now, withoutValues(raw)
		all = append(all, r)
	}
	return all, nil
}

type condition struct {
	State   string `json:"state"`
	Message string `json:"message"`
}

type container struct {
	Image string `json:"image"`
	Env   []struct {
		Name   string `json:"name"`
		Source *struct {
			Secret *struct {
				Secret string `json:"secret"`
			} `json:"secretKeyRef"`
		} `json:"valueSource"`
	} `json:"env"`
}

// program fills the fields services and jobs have in common. Of a variable
// and of a secret only the name is taken; a value never.
func program(fields map[string]any, containers []container) {
	images, variables, secrets := []string{}, []string{}, []map[string]string{}
	for _, c := range containers {
		images = append(images, c.Image)
		for _, e := range c.Env {
			if e.Source != nil && e.Source.Secret != nil {
				secrets = append(secrets, map[string]string{"name": e.Name, "secret": last(e.Source.Secret.Secret)})
			} else {
				variables = append(variables, e.Name)
			}
		}
	}
	fields["version"], fields["variables"], fields["secrets"] = strings.Join(images, ", "), variables, secrets
}

// named adds the name a promoted version is known by, which its digest does
// not tell. An image named by a tag already says it.
func named(fields map[string]any, labels map[string]string) {
	image, _ := fields["version"].(string)
	if name := labels[cloud.LabelVersion]; name != "" && strings.Contains(image, "@sha256:") {
		fields["versionName"] = name
	}
}

func conditionStatus(c condition) string {
	switch c.State {
	case "CONDITION_SUCCEEDED":
		return cloud.Fine
	case "CONDITION_FAILED":
		return cloud.NeedsAttention
	}
	return cloud.Unknown
}

func (g *GCP) service(box string, raw json.RawMessage) (cloud.Resource, error) {
	var s struct {
		Name     string            `json:"name"`
		Labels   map[string]string `json:"labels"`
		URI      string            `json:"uri"`
		URLs     []string          `json:"urls"`
		Ingress  string            `json:"ingress"`
		Open     bool              `json:"invokerIamDisabled"`
		Updated  string            `json:"updateTime"`
		Terminal condition         `json:"terminalCondition"`
		Template struct {
			Containers []container `json:"containers"`
		} `json:"template"`
	}
	if err := json.Unmarshal(raw, &s); err != nil || s.Name == "" {
		return cloud.Resource{}, errors.New("a Cloud Run service without a name")
	}
	region, name := placed(s.Name)
	if len(s.URLs) == 0 && s.URI != "" {
		s.URLs = []string{s.URI}
	}
	// Whether anyone may call it lives in a policy this access does not
	// read; only the switch that turns the check off is in the service.
	open := "not read"
	if s.Open {
		open = "open"
	}
	fields := map[string]any{"addresses": s.URLs, "access": open, "ingress": s.Ingress, "lastDeployment": s.Updated}
	program(fields, s.Template.Containers)
	named(fields, s.Labels)
	return cloud.Resource{ID: s.Name, Kind: cloud.Service, VendorKind: "Cloud Run service", Name: name, Region: region,
		Status: conditionStatus(s.Terminal), Said: s.Terminal.State, Labels: s.Labels, Fields: fields,
		Link: consoleURL + "/run/detail/" + url.PathEscape(region) + "/" + url.PathEscape(name) + "?project=" + url.QueryEscape(box)}, nil
}

func (g *GCP) job(box string, raw json.RawMessage) (cloud.Resource, error) {
	var j struct {
		Name     string            `json:"name"`
		Labels   map[string]string `json:"labels"`
		Updated  string            `json:"updateTime"`
		Terminal condition         `json:"terminalCondition"`
		Last     json.RawMessage   `json:"latestCreatedExecution"`
		Template struct {
			Template struct {
				Containers []container `json:"containers"`
			} `json:"template"`
		} `json:"template"`
	}
	if err := json.Unmarshal(raw, &j); err != nil || j.Name == "" {
		return cloud.Resource{}, errors.New("a Cloud Run job without a name")
	}
	region, name := placed(j.Name)
	fields := map[string]any{"lastDeployment": j.Updated}
	if len(j.Last) > 0 {
		fields["lastRun"] = j.Last
	}
	program(fields, j.Template.Template.Containers)
	named(fields, j.Labels)
	return cloud.Resource{ID: j.Name, Kind: cloud.Job, VendorKind: "Cloud Run job", Name: name, Region: region,
		Status: conditionStatus(j.Terminal), Said: j.Terminal.State, Labels: j.Labels, Fields: fields,
		Link: consoleURL + "/run/jobs/details/" + url.PathEscape(region) + "/" + url.PathEscape(name) + "?project=" + url.QueryEscape(box)}, nil
}

func (g *GCP) scheduled(box string, raw json.RawMessage) (cloud.Resource, error) {
	var j struct {
		Name     string `json:"name"`
		About    string `json:"description"`
		Schedule string `json:"schedule"`
		Zone     string `json:"timeZone"`
		State    string `json:"state"`
		Last     string `json:"lastAttemptTime"`
		Status   *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"status"`
		HTTP *struct {
			URI string `json:"uri"`
		} `json:"httpTarget"`
		PubSub *struct {
			Topic string `json:"topicName"`
		} `json:"pubsubTarget"`
	}
	if err := json.Unmarshal(raw, &j); err != nil || j.Name == "" {
		return cloud.Resource{}, errors.New("a Cloud Scheduler job without a name")
	}
	region, name := placed(j.Name)
	runs := ""
	switch {
	case j.HTTP != nil:
		runs = j.HTTP.URI
	case j.PubSub != nil:
		runs = j.PubSub.Topic
	}
	fields := map[string]any{"runs": runs, "when": j.Schedule, "timeZone": j.Zone, "lastRun": j.Last}
	status := cloud.Unknown
	switch j.State {
	case "ENABLED":
		status = cloud.Fine
	case "PAUSED", "DISABLED":
		status = cloud.Stopped
	case "UPDATE_FAILED":
		status = cloud.NeedsAttention
	}
	if j.Last != "" {
		fields["lastResult"] = "succeeded"
		if j.Status != nil && j.Status.Code != 0 {
			fields["lastResult"] = "failed: " + j.Status.Message
			if status == cloud.Fine {
				status = cloud.NeedsAttention
			}
		}
	}
	// The vendor keeps no labels on these: the mark is in the description.
	return cloud.Resource{ID: j.Name, Kind: cloud.ScheduledJob, VendorKind: "Cloud Scheduler job", Name: name, Region: region,
		Status: status, Said: j.State, Fields: fields, Labels: cloud.Marked(j.About),
		Link: consoleURL + "/cloudscheduler?project=" + url.QueryEscape(box)}, nil
}

func (g *GCP) registry(box string, raw json.RawMessage) (cloud.Resource, error) {
	var r struct {
		Name   string            `json:"name"`
		Format string            `json:"format"`
		Labels map[string]string `json:"labels"`
		Size   string            `json:"sizeBytes"`
	}
	if err := json.Unmarshal(raw, &r); err != nil || r.Name == "" {
		return cloud.Resource{}, errors.New("an Artifact Registry repository without a name")
	}
	region, name := placed(r.Name)
	kind, vendorKind := cloud.ImageRegistry, "Artifact Registry repository"
	if r.Format != "DOCKER" {
		kind, vendorKind = cloud.Other, vendorKind+" ("+r.Format+")"
	}
	return cloud.Resource{ID: r.Name, Kind: kind, VendorKind: vendorKind, Name: name, Region: region,
		Status: cloud.Fine, Labels: r.Labels, Fields: map[string]any{"format": r.Format, "sizeBytes": r.Size},
		Link: consoleURL + "/artifacts/browse/" + url.PathEscape(box) + "/" + url.PathEscape(region) + "/" + url.PathEscape(name)}, nil
}

func (g *GCP) database(box string, raw json.RawMessage) (cloud.Resource, error) {
	var d struct {
		Name     string `json:"name"`
		Link     string `json:"selfLink"`
		State    string `json:"state"`
		Version  string `json:"databaseVersion"`
		Region   string `json:"region"`
		Settings struct {
			Tier   string            `json:"tier"`
			Policy string            `json:"activationPolicy"`
			Labels map[string]string `json:"userLabels"`
			IP     *struct {
				Public  bool   `json:"ipv4Enabled"`
				Network string `json:"privateNetwork"`
			} `json:"ipConfiguration"`
		} `json:"settings"`
	}
	if err := json.Unmarshal(raw, &d); err != nil || d.Name == "" {
		return cloud.Resource{}, errors.New("a Cloud SQL instance without a name")
	}
	// The vendor says RUNNABLE for an instance stopped by its owner too:
	// what tells them apart is the activation policy.
	on := d.Settings.Policy != "NEVER"
	said, status := d.State, cloud.Unknown
	switch {
	case d.State == "RUNNABLE" && !on:
		said, status = d.State+", activation policy "+d.Settings.Policy, cloud.Stopped
	case d.State == "RUNNABLE":
		status = cloud.Fine
	case d.State == "FAILED", d.State == "SUSPENDED", d.State == "MAINTENANCE":
		status = cloud.NeedsAttention
	}
	id := d.Link
	if id == "" {
		id = "projects/" + box + "/instances/" + d.Name
	}
	fields := map[string]any{"engine": d.Version, "on": on, "size": d.Settings.Tier}
	if ip := d.Settings.IP; ip != nil {
		switch {
		case ip.Public && ip.Network != "":
			fields["address"] = "public and private"
		case ip.Public:
			fields["address"] = "public"
		case ip.Network != "":
			fields["address"] = "private"
		}
	}
	return cloud.Resource{ID: id, Kind: cloud.DatabaseInstance, VendorKind: "Cloud SQL instance", Name: d.Name, Region: d.Region,
		Status: status, Said: said, Labels: d.Settings.Labels,
		Fields: fields,
		Link:   consoleURL + "/sql/instances/" + url.PathEscape(d.Name) + "/overview?project=" + url.QueryEscape(box)}, nil
}

// network maps a private network. The default one the vendor makes in a
// new box is a network like any other: made outside the console.
func (g *GCP) network(box string, raw json.RawMessage) (cloud.Resource, error) {
	var n struct {
		Name     string   `json:"name"`
		About    string   `json:"description"`
		Link     string   `json:"selfLink"`
		Subnets  []string `json:"subnetworks"`
		Peerings []struct {
			Name string `json:"name"`
		} `json:"peerings"`
	}
	if err := json.Unmarshal(raw, &n); err != nil || n.Name == "" {
		return cloud.Resource{}, errors.New("a network without a name")
	}
	id := n.Link
	if id == "" {
		id = "projects/" + box + "/global/networks/" + n.Name
	}
	regions := []string{}
	for _, s := range n.Subnets {
		if _, after, ok := strings.Cut(s, "/regions/"); ok {
			region, _, _ := strings.Cut(after, "/")
			regions = append(regions, region)
		}
	}
	sort.Strings(regions)
	return cloud.Resource{ID: id, Kind: cloud.PrivateNetwork, VendorKind: "VPC network", Name: n.Name, Status: cloud.Fine,
		Labels: cloud.Marked(n.About), Fields: map[string]any{"regions": regions, "reachesDatabases": len(n.Peerings) > 0},
		Link: consoleURL + "/networking/networks/details/" + url.PathEscape(n.Name) + "?project=" + url.QueryEscape(box)}, nil
}

func (g *GCP) bucket(box string, raw json.RawMessage) (cloud.Resource, error) {
	var b struct {
		Name     string            `json:"name"`
		Link     string            `json:"selfLink"`
		Location string            `json:"location"`
		Class    string            `json:"storageClass"`
		Created  string            `json:"timeCreated"`
		Labels   map[string]string `json:"labels"`
	}
	if err := json.Unmarshal(raw, &b); err != nil || b.Name == "" {
		return cloud.Resource{}, errors.New("a Cloud Storage bucket without a name")
	}
	id := b.Link
	if id == "" {
		id = "b/" + b.Name
	}
	return cloud.Resource{ID: id, Kind: cloud.StorageBucket, VendorKind: "Cloud Storage bucket", Name: b.Name,
		Region: strings.ToLower(b.Location), Status: cloud.Fine, Labels: b.Labels,
		Fields: map[string]any{"class": b.Class, "created": b.Created},
		Link:   consoleURL + "/storage/browser/" + url.PathEscape(b.Name) + "?project=" + url.QueryEscape(box)}, nil
}

// placed takes the region and the short name out of a name of the form
// projects/P/locations/REGION/KIND/NAME.
func placed(full string) (region, name string) {
	parts := strings.Split(full, "/")
	for i, p := range parts {
		if p == "locations" && i+1 < len(parts) {
			region = parts[i+1]
		}
	}
	return region, parts[len(parts)-1]
}

func last(full string) string {
	return full[strings.LastIndex(full, "/")+1:]
}

func labels(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}

// plain tells whether s is one name, and not a piece of an address.
func plain(s string) bool {
	return s != "" && s != "." && s != ".." && s != "-" && !strings.ContainsAny(s, "/\\?#%& ")
}

// list reads every page of a list into the items under key. It returns the
// vendor's status of the call that failed beside the error.
func (g *GCP) list(ctx context.Context, token, address, key string, more ...string) ([]json.RawMessage, int, error) {
	var all []json.RawMessage
	page := ""
	for n := 0; n < maxPages; n++ {
		u, err := url.Parse(address)
		if err != nil {
			return nil, 0, err
		}
		q := u.Query()
		for i := 0; i+1 < len(more); i += 2 {
			q.Set(more[i], more[i+1])
		}
		if page != "" {
			q.Set("pageToken", page)
		}
		u.RawQuery = q.Encode()
		var answer map[string]json.RawMessage
		if status, err := g.get(ctx, token, u.String(), &answer); err != nil {
			return nil, status, err
		}
		var items []json.RawMessage
		if raw, ok := answer[key]; ok {
			if err := json.Unmarshal(raw, &items); err != nil {
				return nil, 0, &family.Error{Kind: family.Unavailable, Detail: "a list could not be read: " + err.Error()}
			}
		}
		all = append(all, items...)
		page = ""
		if raw, ok := answer["nextPageToken"]; ok {
			_ = json.Unmarshal(raw, &page)
		}
		if page == "" {
			return all, http.StatusOK, nil
		}
	}
	return nil, 0, &family.Error{Kind: family.Unavailable, Detail: "a list did not end"}
}

// someRegions is a part read in every region but the ones named.
type someRegions struct {
	regions []string
	said    error
}

func (e *someRegions) Error() string {
	return "not read in " + strings.Join(e.regions, ", ") + ": " + e.said.Error()
}
func (e *someRegions) Unwrap() error { return e.said }

// turnedOff is the vendor saying a service is not turned on.
type turnedOff struct{ said family.Error }

func (e *turnedOff) Error() string { return e.said.Error() }
func (e *turnedOff) Unwrap() error { return &e.said }

// denied is the vendor saying the account may not do it.
type denied struct{ said family.Error }

func (e *denied) Error() string { return e.said.Error() }
func (e *denied) Unwrap() error { return &e.said }

// Denied tells whether the vendor said the account may not do it. In a box
// made a moment ago it may be only that the permission has not arrived yet
// at every service of the vendor (docs/facts.md).
func Denied(err error) bool {
	var d *denied
	return errors.As(err, &d)
}

// get reads one address into v.
func (g *GCP) get(ctx context.Context, token, address string, v any) (int, error) {
	return g.call(ctx, token, http.MethodGet, address, nil, v)
}

// call asks the vendor one thing and reads the answer into v, when v is
// not nil. The reading part of this package only ever calls it with GET;
// what changes something is in write.go.
func (g *GCP) call(ctx context.Context, token, method, address string, body, v any, header ...string) (int, error) {
	var sent io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		sent = strings.NewReader(string(raw))
	}
	req, err := http.NewRequestWithContext(ctx, method, address, sent)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	res, err := g.cfg.HTTP.Do(req)
	if err != nil {
		return 0, unavailable(err)
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return res.StatusCode, unavailable(err)
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		if v == nil || len(answer) == 0 {
			return res.StatusCode, nil
		}
		if err := json.Unmarshal(answer, v); err != nil {
			return res.StatusCode, &family.Error{Kind: family.Unavailable, Detail: "the answer could not be read: " + err.Error()}
		}
		return res.StatusCode, nil
	}
	var said struct {
		Error struct {
			Message string `json:"message"`
			Details []struct {
				Reason string `json:"reason"`
			} `json:"details"`
		} `json:"error"`
	}
	_ = json.Unmarshal(answer, &said)
	detail := fmt.Sprintf("the vendor answered %d", res.StatusCode)
	if said.Error.Message != "" {
		detail += ": " + said.Error.Message
	}
	kind := family.Unavailable
	switch res.StatusCode {
	case http.StatusUnauthorized:
		kind = family.Expired
	case http.StatusTooManyRequests:
		kind = family.TooManyCalls
	case http.StatusForbidden:
		kind = family.Refused
		for _, d := range said.Error.Details {
			if d.Reason == "SERVICE_DISABLED" {
				return res.StatusCode, &turnedOff{family.Error{Kind: kind, Detail: detail}}
			}
		}
		return res.StatusCode, &denied{family.Error{Kind: kind, Detail: detail}}
	case http.StatusNotFound:
		kind = family.NotFound
	case http.StatusBadRequest, http.StatusConflict, http.StatusPreconditionFailed:
		kind = family.Refused
	}
	return res.StatusCode, &family.Error{Kind: kind, Detail: detail}
}

// unavailable hides the address of a failed call: only that it failed.
func unavailable(err error) error {
	var u *url.Error
	if errors.As(err, &u) {
		err = u.Err
	}
	return &family.Error{Kind: family.Unavailable, Detail: err.Error()}
}
