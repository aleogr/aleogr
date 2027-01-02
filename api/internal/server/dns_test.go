package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/auth"
	"github.com/aleogr/aleogr/api/internal/dns"
	"github.com/aleogr/aleogr/api/internal/dns/cloudflare/cloudflaretest"
	doorcf "github.com/aleogr/aleogr/api/internal/door/cloudflare"
	doortest "github.com/aleogr/aleogr/api/internal/door/cloudflare/cloudflaretest"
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
	h.wantError(DNSPath, http.StatusFailedDependency, "vendor unavailable")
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

func TestTheRecordOfADoorOfTheConsoleIsManaged(t *testing.T) {
	h := newHosted(t)
	address := "loja-dev." + doortest.Domain
	h.dns.Record("AAAA", address, "100::", "")
	h.dns.Record("AAAA", "acme-dev."+doortest.Domain, "100::", "")
	h.dns.Record("TXT", address, "a text at the same name", "")
	h.door.See(func() {
		h.door.Scripts["aleogr-dev-loja"] = &doortest.Script{Tags: []string{doorcf.Tag}}
		h.door.Domains[address] = "aleogr-dev-loja"
		// The name of a door without the mark: made outside.
		h.door.Scripts["aleogr-dev-acme"] = &doortest.Script{}
		h.door.Domains["acme-dev."+doortest.Domain] = "aleogr-dev-acme"
	})
	code, body, _ := h.call("GET", DNSPath)
	var got dnsGot
	if code != 200 || json.Unmarshal([]byte(body), &got) != nil {
		t.Fatalf("got %d %s", code, body)
	}
	if got.Count.Records != 3 || got.Count.Managed != 1 {
		t.Errorf("count = %+v", got.Count)
	}
	for _, g := range got.Groups {
		for _, r := range g.Records {
			mine := r.Name == address && r.Type == "AAAA"
			if r.Managed != mine {
				t.Errorf("%s %s managed = %v", r.Type, r.Name, r.Managed)
			}
			if mine && (r.Labels["aleogr-project"] != "loja" || r.Labels["aleogr-environment"] != "dev") {
				t.Errorf("labels = %v", r.Labels)
			}
		}
	}
	if !strings.Contains(body, `"doors":"read"`) {
		t.Errorf("the reading of the doors is not said: %s", body)
	}

	// The doors as the screens of the environments read them.
	code, body, _ = h.call("GET", DoorsPath)
	var doors struct{ Doors []doorcf.Standing }
	if code != 200 || json.Unmarshal([]byte(body), &doors) != nil {
		t.Fatalf("got %d %s", code, body)
	}
	if len(doors.Doors) != 1 || doors.Doors[0] != (doorcf.Standing{Address: address, Name: "aleogr-dev-loja", Project: "loja", Environment: "dev"}) {
		t.Errorf("doors = %+v", doors.Doors)
	}
	if strings.Contains(body, doortest.Token) || strings.Contains(body, doortest.Account) {
		t.Error("the token or the account shows among the doors")
	}

	// The doors not read: the records are still read, and it is said.
	h.door.See(func() { h.door.Refuse = "/workers/scripts" })
	code, body, _ = h.call("GET", DNSPath)
	if code != 200 || !strings.Contains(body, `"doors":"not read"`) || !strings.Contains(body, `"managed":0`) {
		t.Errorf("got %d %s", code, body)
	}
	if code, _, _ := h.call("GET", DoorsPath); code == 200 {
		t.Error("the doors were answered without being read")
	}
}
