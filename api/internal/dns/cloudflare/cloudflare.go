// Package cloudflare is the representative of the DNS family at Cloudflare
// (docs/families.md). It reads the records of one domain with a token the
// operator made and keeps in the secret store. It only reads.
package cloudflare

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aleogr/aleogr/api/internal/dns"
	"github.com/aleogr/aleogr/api/internal/family"
)

const (
	perPage  = 100
	maxPages = 50
	// ManageURL is where the operator changes or ends the token.
	ManageURL = "https://dash.cloudflare.com/profile/api-tokens"
)

// Config is what the console needs to read one domain. It comes from the
// service's settings, never from the repository.
type Config struct {
	Token   string // read from the secret store when the service starts
	ZoneID  string // the vendor's identifier of the domain
	BaseURL string // empty: the vendor's own; the tests point it elsewhere
	HTTP    *http.Client
	Now     func() time.Time
}

type Cloudflare struct {
	cfg Config

	mu     sync.Mutex
	domain string // read once from the vendor
}

var zoneID = regexp.MustCompile(`^[0-9a-f]{32}$`)

func New(cfg Config) *Cloudflare {
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.cloudflare.com/client/v4"
	}
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: 20 * time.Second}
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	cfg.BaseURL = strings.TrimRight(cfg.BaseURL, "/")
	return &Cloudflare{cfg: cfg}
}

// Configured tells whether the settings are all there and well formed.
func (c *Cloudflare) Configured() bool {
	return c != nil && c.cfg.Token != "" && zoneID.MatchString(c.cfg.ZoneID)
}

// Domain asks the vendor which domain the settings point at. The reading
// permission is enough for it.
func (c *Cloudflare) Domain(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.domain != "" {
		return c.domain, nil
	}
	var zone struct {
		Name string `json:"name"`
	}
	if _, err := c.get(ctx, "/zones/"+c.cfg.ZoneID, &zone); err != nil {
		return "", err
	}
	if zone.Name == "" {
		return "", &family.Error{Kind: family.Unavailable, Detail: "the vendor did not say the name of the domain"}
	}
	c.domain = strings.ToLower(zone.Name)
	return c.domain, nil
}

// Zone is one domain the token reaches.
type Zone struct {
	Name string `json:"name"`
	// Active: the vendor already answers for the domain.
	Active bool `json:"active"`
	// Own: the domain of the console itself.
	Own bool `json:"-"`
}

// Domains lists the domains the token reaches, the console's own first and
// then by name. Listing asks for a permission the records do not: "Zone
// Read" (docs/facts.md).
func (c *Cloudflare) Domains(ctx context.Context) ([]Zone, error) {
	all := []Zone{}
	for page := 1; page <= maxPages; page++ {
		var zones []struct {
			ID     string `json:"id"`
			Name   string `json:"name"`
			Status string `json:"status"`
			Paused bool   `json:"paused"`
		}
		pages, err := c.get(ctx, "/zones?per_page=50&page="+strconv.Itoa(page), &zones)
		if err != nil {
			return nil, err
		}
		for _, z := range zones {
			all = append(all, Zone{Name: strings.ToLower(z.Name), Active: z.Status == "active" && !z.Paused, Own: z.ID == c.cfg.ZoneID})
		}
		if page >= pages || len(zones) == 0 {
			break
		}
	}
	slices.SortFunc(all, func(a, b Zone) int {
		if a.Own != b.Own {
			if a.Own {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	return all, nil
}

// Standing is what the vendor says about the token itself.
type Standing struct {
	Since *time.Time // from when it counts, when the vendor says
	Until *time.Time // nil: no end
}

// Check asks the vendor whether the token still counts.
func (c *Cloudflare) Check(ctx context.Context) (Standing, error) {
	var got struct {
		Status    string     `json:"status"`
		NotBefore *time.Time `json:"not_before"`
		ExpiresOn *time.Time `json:"expires_on"`
	}
	if _, err := c.get(ctx, "/user/tokens/verify", &got); err != nil {
		return Standing{}, err
	}
	if got.Status != "active" {
		return Standing{}, &family.Error{Kind: family.Expired, Detail: "the vendor says the token is " + plain(got.Status)}
	}
	return Standing{Since: got.NotBefore, Until: got.ExpiresOn}, nil
}

// Reach says what the connection lets the console see.
func (c *Cloudflare) Reach(domain string) family.Reach {
	return family.Reach{Accounts: []string{domain}, Can: []string{"DNS: read the records of the domains it reaches, and which they are"},
		Sees:   "The records of " + domain + ". The token cannot tell its own permissions: they are what the operator chose when making it. The console only reads.",
		Manage: ManageURL}
}

// WriteReach says what is known of the second token, the one that writes.
func (c *Cloudflare) WriteReach(domain string) family.Reach {
	return family.Reach{Accounts: []string{domain}, Can: []string{"Make the address of an environment: its door (a Worker) and its guest list"},
		Sees:   "The vendor does not tell what a token may do: this is the token the operator saved as the one that writes, and what it may do is what the operator chose when making it.",
		Manage: ManageURL}
}

// Records reads every record of the domain.
func (c *Cloudflare) Records(ctx context.Context) ([]dns.Record, error) {
	domain, err := c.Domain(ctx)
	if err != nil {
		return nil, err
	}
	return c.records(ctx, c.cfg.ZoneID, domain)
}

// RecordsOf reads every record of another domain the token reaches: the one
// a project is launched on.
func (c *Cloudflare) RecordsOf(ctx context.Context, domain string) ([]dns.Record, error) {
	var zones []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if _, err := c.get(ctx, "/zones?name="+url.QueryEscape(domain), &zones); err != nil {
		return nil, err
	}
	for _, z := range zones {
		if strings.EqualFold(z.Name, domain) && zoneID.MatchString(z.ID) {
			return c.records(ctx, z.ID, domain)
		}
	}
	return nil, &family.Error{Kind: family.Refused, Detail: "the access of the console at Cloudflare does not reach " + domain}
}

func (c *Cloudflare) records(ctx context.Context, zone, domain string) ([]dns.Record, error) {
	now := c.cfg.Now().UTC()
	all := []dns.Record{}
	for page := 1; page <= maxPages; page++ {
		var raws []json.RawMessage
		pages, err := c.get(ctx, "/zones/"+zone+"/dns_records?per_page="+strconv.Itoa(perPage)+"&page="+strconv.Itoa(page), &raws)
		if err != nil {
			return nil, err
		}
		for _, raw := range raws {
			var p struct {
				ID      string `json:"id"`
				Name    string `json:"name"`
				Type    string `json:"type"`
				Content string `json:"content"`
				TTL     int    `json:"ttl"`
				Proxied *bool  `json:"proxied"`
				Comment string `json:"comment"`
			}
			if err := json.Unmarshal(raw, &p); err != nil {
				return nil, &family.Error{Kind: family.Unavailable, Detail: "a record could not be read"}
			}
			r := dns.Record{ID: p.ID, Name: p.Name, Type: p.Type, Content: p.Content, TTL: p.TTL, Proxied: p.Proxied,
				Link:   "https://dash.cloudflare.com/?to=/:account/" + url.PathEscape(domain) + "/dns/records",
				ReadAt: now, Properties: raw}
			if r.TTL == 1 { // the vendor's word for "automatic"
				r.TTL = 0
			}
			r.Managed, r.Labels = dns.Marked(p.Comment)
			r.Purpose, r.Why = dns.Purpose(domain, r)
			all = append(all, r)
		}
		if page >= pages || len(raws) == 0 {
			return all, nil
		}
	}
	return nil, &family.Error{Kind: family.Unavailable, Detail: "the domain has more records than the console reads"}
}

// get reads one answer of the vendor into result and tells how many pages
// there are. It is the only way out of this package, and it only reads.
func (c *Cloudflare) get(ctx context.Context, path string, result any) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.BaseURL+path, nil)
	if err != nil {
		return 0, &family.Error{Kind: family.Unavailable}
	}
	req.Header.Set("Authorization", "Bearer "+c.cfg.Token)
	req.Header.Set("Accept", "application/json")
	res, err := c.cfg.HTTP.Do(req)
	if err != nil {
		// The error of the client may carry the address, never the token.
		return 0, &family.Error{Kind: family.Unavailable, Detail: "the vendor did not answer"}
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	var envelope struct {
		Success bool            `json:"success"`
		Result  json.RawMessage `json:"result"`
		Errors  []struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"errors"`
		Info struct {
			TotalPages int `json:"total_pages"`
		} `json:"result_info"`
	}
	parsed := json.Unmarshal(body, &envelope) == nil
	if res.StatusCode != http.StatusOK || !parsed || !envelope.Success {
		said := "the vendor answered " + strconv.Itoa(res.StatusCode)
		if parsed && len(envelope.Errors) > 0 {
			said += ": " + plain(envelope.Errors[0].Message)
		}
		kind := family.Unavailable
		switch res.StatusCode {
		case http.StatusUnauthorized:
			kind = family.Expired
		case http.StatusBadRequest:
			// A token the vendor cannot even read is answered so.
			if parsed && len(envelope.Errors) > 0 && (envelope.Errors[0].Code == 6003 || envelope.Errors[0].Code == 6111) {
				kind = family.Expired
			}
		case http.StatusForbidden:
			kind = family.Refused
			// Reading the zone with a token that is not valid is answered
			// 403 with this code, not 401 (seen on 15 Dec 2026).
			if parsed && len(envelope.Errors) > 0 && envelope.Errors[0].Code == 9109 {
				kind = family.Expired
			}
		case http.StatusNotFound:
			kind = family.NotFound
		case http.StatusTooManyRequests:
			kind = family.TooManyCalls
		}
		return 0, &family.Error{Kind: kind, Detail: said}
	}
	if result != nil {
		if err := json.Unmarshal(envelope.Result, result); err != nil {
			return 0, &family.Error{Kind: family.Unavailable, Detail: "the vendor's answer could not be read"}
		}
	}
	return envelope.Info.TotalPages, nil
}

// plain keeps what the vendor said short and on one line.
func plain(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}
