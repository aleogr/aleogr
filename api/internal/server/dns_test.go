package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/auth"
	"github.com/aleogr/aleogr/api/internal/dns"
	"github.com/aleogr/aleogr/api/internal/dns/cloudflare/cloudflaretest"
)

type dnsGot struct {
	Domain, Vendor string
	Groups         []struct {
		Purpose string
		Records []dns.Record
	}
	Count struct{ Records, Managed, NotManaged int }
}

func TestTheRecordsAreReadGroupedByWhatTheyDo(t *testing.T) {
	h := newHosted(t)
	d := cloudflaretest.Domain
	h.dns.Record("TXT", d, "google-site-verification=abc", "")
	h.dns.Record("MX", d, "mx.example.net", "")
	h.dns.Record("CNAME", "loja-uat."+d, "ghs.example.net", "aleogr-managed project=loja environment=uat")
	h.dns.Record("A", d, "192.0.2.1", "by hand")
	h.dns.Record("CAA", d, `0 issue "letsencrypt.org"`, "")
	code, body, _ := h.call("GET", DNSPath)
	var got dnsGot
	if code != 200 || json.Unmarshal([]byte(body), &got) != nil {
		t.Fatalf("got %d %s", code, body)
	}
	if got.Domain != d || got.Vendor != "cloudflare" || got.Count.Records != 5 || got.Count.Managed != 1 || got.Count.NotManaged != 4 {
		t.Errorf("got %+v", got)
	}
	want := map[string]int{dns.DomainProof: 1, dns.Email: 1, dns.ProjectAddress: 2, dns.Other: 1}
	if len(got.Groups) != 4 {
		t.Fatalf("groups: %+v", got.Groups)
	}
	for i, g := range got.Groups {
		if g.Purpose != dns.Purposes[i] || len(g.Records) != want[g.Purpose] {
			t.Errorf("group %d is %q with %d records", i, g.Purpose, len(g.Records))
		}
	}
	if strings.Contains(body, cloudflaretest.Token) {
		t.Error("the token shows among the records")
	}
}

func TestTheConnectionOfTheDomainTellsItsState(t *testing.T) {
	h := newHosted(t)
	_, a := h.status()
	c := a.Connections[2]
	if c.Family != "dns" || c.Status != "connected" || c.Until != "no end" || c.Account != cloudflaretest.Domain ||
		c.Reach == nil || len(c.Reach.Can) != 1 || !strings.Contains(c.Kept, "secret store") {
		t.Fatalf("got %+v", c)
	}
	h.dns.Expires = "2027-01-15T00:00:00Z"
	if _, a = h.status(); a.Connections[2].Until != "2027-01-15T00:00:00Z" {
		t.Errorf("the end of the token: %+v", a.Connections[2])
	}
	// The vendor not answering is not the token ending.
	h.dns.Fail = 503
	if _, a = h.status(); a.Connections[2].Status != "unknown" || a.Connections[2].LastError == nil {
		t.Errorf("got %+v", a.Connections[2])
	}
	h.wantError(DNSPath, http.StatusBadGateway, "vendor unavailable")
	h.dns.Fail, h.dns.Revoked = 0, true
	if _, a = h.status(); a.Connections[2].Status != "expired" || a.Connections[2].Reach != nil {
		t.Errorf("got %+v", a.Connections[2])
	}
	h.wantError(DNSPath, http.StatusConflict, "expired")
	_, body, _ := h.call("GET", ConnectionsPath)
	if strings.Contains(body, cloudflaretest.Token) || strings.Contains(body, cloudflaretest.ZoneID) {
		t.Errorf("the connections show what they should not: %s", body)
	}
}

func TestATokenThatMayNotReadRecordsIsSaid(t *testing.T) {
	h := newHosted(t)
	h.dns.Denied = true
	h.wantError(DNSPath, http.StatusForbidden, "refused")
	if _, a := h.status(); a.Connections[2].LastError == nil {
		t.Error("the refusal was not remembered")
	}
}

func TestTheTokenCannotBeConnectedOrEndedFromTheScreen(t *testing.T) {
	h := newHosted(t)
	for method, path := range map[string]string{"GET": ConnectionsPath + "/cloudflare/connect", "POST": ConnectionsPath + "/cloudflare/disconnect"} {
		if code, _, _ := h.call(method, path); code != http.StatusNotFound {
			t.Errorf("%s %s: got %d", method, path, code)
		}
	}
	// Signing out changes nothing at this vendor.
	h.call("POST", LogoutPath)
	if h.dns.Calls != 0 {
		t.Errorf("the vendor of the domain was called %d times", h.dns.Calls)
	}
}

func TestWithoutSessionOrSettingsTheDomainIsNotRead(t *testing.T) {
	h := newHosted(t)
	h.call("POST", LogoutPath)
	if code, _, _ := h.call("GET", DNSPath); code != http.StatusUnauthorized || h.dns.Calls != 0 {
		t.Fatalf("without a session: %d, %d calls", code, h.dns.Calls)
	}
	w := newWorld("42")
	session := auth.SessionForTest(w.signIn, "42")
	if rec := w.do("GET", DNSPath, session); rec.Code != http.StatusConflict {
		t.Fatalf("without settings: %d", rec.Code)
	}
	if rec := w.do("GET", ConnectionsPath, session); !strings.Contains(rec.Body.String(), `"vendor":"cloudflare","status":"not configured"`) {
		t.Fatalf("got %s", rec.Body)
	}
}
