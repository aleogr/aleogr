package cloudflare_test

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aleogr/aleogr/api/internal/dns"
	"github.com/aleogr/aleogr/api/internal/dns/cloudflare"
	"github.com/aleogr/aleogr/api/internal/dns/cloudflare/cloudflaretest"
	"github.com/aleogr/aleogr/api/internal/family"
)

var (
	ctx = context.Background()
	now = time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
)

func client(v *cloudflaretest.Vendor) *cloudflare.Cloudflare {
	return cloudflare.New(cloudflare.Config{Token: cloudflaretest.Token, ZoneID: cloudflaretest.ZoneID,
		BaseURL: v.Srv.URL, Now: func() time.Time { return now }})
}

func TestWithoutItsSettingsItIsNotConfigured(t *testing.T) {
	var none *cloudflare.Cloudflare
	if none.Configured() || cloudflare.New(cloudflare.Config{Token: "x"}).Configured() ||
		cloudflare.New(cloudflare.Config{Token: "x", ZoneID: "../user"}).Configured() ||
		cloudflare.New(cloudflare.Config{ZoneID: cloudflaretest.ZoneID}).Configured() {
		t.Fatal("configured without what it needs")
	}
}

func TestEveryRecordIsReadWithWhatItIsFor(t *testing.T) {
	v := cloudflaretest.New(t)
	d := cloudflaretest.Domain
	v.Record("A", d, "192.0.2.1", "")
	v.Record("CNAME", "loja-uat."+d, "ghs.example.net", "aleogr-managed project=loja environment=uat component=web")
	v.Record("CNAME", "deep.under."+d, "x.example.net", "made by hand")
	v.Record("MX", d, "mx.example.net", "")
	v.Record("TXT", d, `"v=spf1 include:_spf.example.net ~all"`, "")
	v.Record("TXT", "_dmarc."+d, "v=DMARC1; p=none", "")
	v.Record("CNAME", "k1._domainkey."+d, "k1.example.net", "")
	v.Record("TXT", d, "google-site-verification=abc", "")
	v.Record("TXT", "_acme-challenge."+d, "xyz", "")
	v.Record("CAA", d, `0 issue "letsencrypt.org"`, "aleogr-managedish")
	got, err := client(v).Records(ctx)
	if err != nil || len(got) != 10 {
		t.Fatalf("got %d records, %v", len(got), err)
	}
	want := []string{dns.ProjectAddress, dns.ProjectAddress, dns.ProjectAddress, dns.Email, dns.Email, dns.Email, dns.Email,
		dns.DomainProof, dns.DomainProof, dns.Other}
	for i, r := range got {
		if r.Purpose != want[i] || r.Why == "" {
			t.Errorf("%s %s is said to be %q (%s), want %q", r.Type, r.Name, r.Purpose, r.Why, want[i])
		}
		if r.ID == "" || r.Link == "" || !r.ReadAt.Equal(now) || !strings.Contains(string(r.Properties), "modified_on") {
			t.Errorf("a record lacks what every item has: %+v", r)
		}
	}
	// Only the exact mark means managed.
	if m := got[1]; !m.Managed || m.Labels["aleogr-project"] != "loja" || m.Labels["aleogr-environment"] != "uat" || m.Labels["aleogr-component"] != "web" {
		t.Errorf("the managed record: %+v", m)
	}
	for _, i := range []int{0, 2, 9} {
		if got[i].Managed {
			t.Errorf("%s is said to be managed", got[i].Name)
		}
	}
	if got[0].TTL != 0 || got[0].Proxied == nil || !*got[0].Proxied || *got[3].Proxied {
		t.Errorf("caching and proxy: %+v, %+v", got[0], got[3])
	}
}

func TestADomainWithManyRecordsIsReadWhole(t *testing.T) {
	v := cloudflaretest.New(t)
	for i := 0; i < 230; i++ {
		v.Record("A", "h"+strconv.Itoa(i)+"."+cloudflaretest.Domain, "192.0.2.1", "")
	}
	got, err := client(v).Records(ctx)
	if err != nil || len(got) != 230 || got[229].Name != "h229."+cloudflaretest.Domain {
		t.Fatalf("got %d records, %v", len(got), err)
	}
}

func TestTheTokenIsCheckedAtTheVendor(t *testing.T) {
	v := cloudflaretest.New(t)
	c := client(v)
	if s, err := c.Check(ctx); err != nil || s.Until != nil {
		t.Fatalf("got %+v, %v", s, err)
	}
	v.Expires = "2027-01-15T00:00:00Z"
	if s, err := c.Check(ctx); err != nil || s.Until == nil || s.Until.Year() != 2027 {
		t.Fatalf("got %+v, %v", s, err)
	}
	v.Status = "expired"
	if _, err := c.Check(ctx); family.KindOf(err) != family.Expired {
		t.Fatalf("an expired token: %v", err)
	}
	v.Status, v.Revoked = "", true
	if _, err := c.Check(ctx); family.KindOf(err) != family.Expired {
		t.Fatalf("a token taken back: %v", err)
	}
	// Each route says it its own way; all of them mean the same.
	if _, err := c.Records(ctx); family.KindOf(err) != family.Expired {
		t.Fatalf("records with a token taken back: %v", err)
	}
	if _, err := client(v).Domain(ctx); family.KindOf(err) != family.Expired {
		t.Fatalf("the domain with a token taken back: %v", err)
	}
}

func TestErrorsComeInCommonWordsAndNeverShowTheToken(t *testing.T) {
	v := cloudflaretest.New(t)
	c := client(v)
	v.Denied = true
	_, denied := c.Records(ctx)
	v.Denied, v.Fail = false, 429
	_, slow := c.Records(ctx)
	v.Fail = 503
	_, down := c.Records(ctx)
	v.Fail = 0
	v.Srv.Close()
	_, gone := client(v).Records(ctx)
	for want, err := range map[family.Kind]error{family.Refused: denied, family.TooManyCalls: slow, family.Unavailable: down} {
		if family.KindOf(err) != want {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	if family.KindOf(gone) != family.Unavailable {
		t.Errorf("a vendor that does not answer: %v", gone)
	}
	for _, err := range []error{denied, slow, down, gone} {
		if strings.Contains(err.Error(), cloudflaretest.Token) || strings.Contains(err.Error(), cloudflaretest.ZoneID) {
			t.Errorf("the error shows what it should not: %v", err)
		}
	}
}
