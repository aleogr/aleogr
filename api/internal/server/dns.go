package server

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aleogr/aleogr/api/internal/dns"
	"github.com/aleogr/aleogr/api/internal/dns/cloudflare"
	doorcf "github.com/aleogr/aleogr/api/internal/door/cloudflare"
	"github.com/aleogr/aleogr/api/internal/family"
)

// DNSPath reads the records of the console's domain, grouped by what they
// are for.
const DNSPath = "/api/dns"

// keptInVault is how the access of a vendor without borrowing is kept.
const keptInVault = "A token the operator made at the vendor, kept in the secret store. The console only reads it: it is changed or ended there and at the vendor, never from this screen."

// vault is the connection with a vendor whose access is a token in the
// secret store (docs/decisions.md, decision 6). The console cannot connect
// or disconnect it: the operator does that at the store.
type vault struct {
	c      *connections
	reader *cloudflare.Cloudflare // nil: not configured
	// writer holds the second token, the one that can write; nil: none.
	writer *cloudflare.Cloudflare

	mu        sync.Mutex
	lastError *failure
}

func (v *vault) failed(err error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.lastError = &failure{What: err.Error(), When: v.c.Now().UTC()}
}

func (v *vault) state(r *http.Request) connection {
	conn := connection{Family: "dns", Vendor: "cloudflare", Status: "not configured", Kept: keptInVault, Raise: "store"}
	if v.reader.Configured() {
		conn.Status = "connected"
		standing, err := v.reader.Check(r.Context())
		domain, derr := "", error(nil)
		if err == nil {
			domain, derr = v.reader.Domain(r.Context())
		}
		switch {
		case family.KindOf(err) == family.Expired && err != nil:
			conn.Status = "expired"
			v.failed(err)
		case err != nil:
			// The vendor did not say: the token may still be good.
			conn.Status = "unknown"
			v.failed(err)
		case derr != nil:
			conn.Since, conn.Until = standing.Since, until(standing.Until)
			v.failed(derr)
		default:
			conn.Since, conn.Until = standing.Since, until(standing.Until)
			reach := v.reader.Reach(domain)
			conn.Account, conn.Reach = domain, &reach
			conn.Access = "read"
			v.level(r, domain, &conn)
		}
	}
	v.mu.Lock()
	conn.LastError = v.lastError
	v.mu.Unlock()
	return conn
}

// level tells whether a second token, one that can write, is in the secret
// store and still counts.
func (v *vault) level(r *http.Request, domain string, conn *connection) {
	if !v.writer.Configured() {
		return
	}
	standing, err := v.writer.Check(r.Context())
	switch {
	case err == nil:
		reach := v.writer.WriteReach(domain)
		conn.Access = "write"
		conn.Write = &raised{Since: standing.Since, Until: until(standing.Until), Reach: &reach}
	case family.KindOf(err) != family.Expired:
		v.failed(err)
	}
}

func until(end *time.Time) string {
	if end == nil {
		return "no end"
	}
	return end.UTC().Format(time.RFC3339)
}

type recordGroup struct {
	Purpose string       `json:"purpose"`
	Records []dns.Record `json:"records"`
}

func (c *connections) dns(w http.ResponseWriter, r *http.Request) {
	v := c.cloudflare
	if !v.reader.Configured() {
		writeJSON(w, http.StatusConflict, map[string]string{"error": string(family.NotConnected), "detail": string(family.NotConnected)})
		return
	}
	domain, err := v.reader.Domain(r.Context())
	var records []dns.Record
	if err == nil {
		records, err = v.reader.Records(r.Context())
	}
	if err != nil {
		v.failed(err)
		writeJSON(w, statusOf(family.KindOf(err)), map[string]string{"error": string(family.KindOf(err)), "detail": err.Error()})
		return
	}
	groups := make([]recordGroup, len(dns.Purposes))
	place := map[string]int{}
	for i, purpose := range dns.Purposes {
		groups[i], place[purpose] = recordGroup{Purpose: purpose, Records: []dns.Record{}}, i
	}
	// A record the vendor made for a door of the console carries no mark of
	// its own: it is the console's because the door it leads to is.
	doors, doorsRead := c.standing(r)
	managed := 0
	for _, record := range records {
		if d, ok := doors[strings.ToLower(strings.TrimSuffix(record.Name, "."))]; ok && !record.Managed && isAddress(record.Type) {
			record.Managed = true
			record.Labels = map[string]string{"aleogr-project": d.Project, "aleogr-environment": d.Environment}
		}
		i := place[record.Purpose]
		groups[i].Records = append(groups[i].Records, record)
		if record.Managed {
			managed++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"domain": domain, "vendor": "cloudflare", "groups": groups,
		"count": map[string]int{"records": len(records), "managed": managed, "notManaged": len(records) - managed},
		"doors": doorsRead, "readAt": c.Now().UTC()})
}

// DomainsPath lists the domains a project may be launched on: the ones the
// token reaches, without the console's own.
const DomainsPath = "/api/domains"

func (c *connections) domains(w http.ResponseWriter, r *http.Request) {
	zones, err := c.otherDomains(r.Context())
	if err != nil {
		writeJSON(w, statusOf(family.KindOf(err)), map[string]string{"error": string(family.KindOf(err)), "detail": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"vendor": "cloudflare", "domains": zones, "readAt": c.Now().UTC()})
}

func (c *connections) otherDomains(ctx context.Context) ([]cloudflare.Zone, error) {
	if c.cloudflare == nil || !c.cloudflare.reader.Configured() {
		return nil, &family.Error{Kind: family.NotConnected}
	}
	zones, err := c.cloudflare.reader.Domains(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(zones, func(z cloudflare.Zone) bool { return z.Own }), nil
}

// DoorsPath reads the doors of the console: the addresses of the
// environments as they stand at the vendor.
const DoorsPath = "/api/doors"

func isAddress(kind string) bool {
	switch strings.ToUpper(kind) {
	case "A", "AAAA", "CNAME":
		return true
	}
	return false
}

// standing reads the doors of the console by their address, and says how
// the reading went: "read", "not connected" or "not read".
func (c *connections) standing(r *http.Request) (map[string]doorcf.Standing, string) {
	if !c.Door.Configured() {
		return nil, "not connected"
	}
	doors, err := c.Door.Doors(r.Context())
	if err != nil {
		return nil, "not read"
	}
	by := map[string]doorcf.Standing{}
	for _, d := range doors {
		by[d.Address] = d
	}
	return by, "read"
}

func (c *connections) doors(w http.ResponseWriter, r *http.Request) {
	if !c.Door.Configured() {
		writeJSON(w, http.StatusConflict, map[string]string{"error": string(family.NotConnected), "detail": string(family.NotConnected)})
		return
	}
	doors, err := c.Door.Doors(r.Context())
	if err != nil {
		writeJSON(w, statusOf(family.KindOf(err)), map[string]string{"error": string(family.KindOf(err)), "detail": err.Error()})
		return
	}
	// A removal that stopped in the middle leaves the list of a tenant with
	// no address: it is said, for the screen to finish it.
	lists, err := c.Door.TenantLists(r.Context())
	if err != nil {
		writeJSON(w, statusOf(family.KindOf(err)), map[string]string{"error": string(family.KindOf(err)), "detail": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"vendor": "cloudflare", "doors": doors, "lists": lists, "readAt": c.Now().UTC()})
}

// vendorFailed answers that a vendor did not do its part. Not 502: the
// vendor in front of the console replaces the body of a 502 with a page of
// its own, and the reason would not arrive.
const vendorFailed = http.StatusFailedDependency

// statusOf is how an error in common words is answered to the screen.
func statusOf(kind family.Kind) int {
	switch kind {
	case family.NotConnected, family.Expired, family.NeedsWrite:
		return http.StatusConflict
	case family.Refused:
		return http.StatusForbidden
	case family.NotFound:
		return http.StatusNotFound
	case family.TooManyCalls:
		return http.StatusTooManyRequests
	}
	return vendorFailed
}
