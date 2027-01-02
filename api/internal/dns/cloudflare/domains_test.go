package cloudflare_test

import (
	"testing"

	"github.com/aleogr/aleogr/api/internal/dns/cloudflare/cloudflaretest"
	"github.com/aleogr/aleogr/api/internal/family"
)

// The domains the token reaches: the console's own first, the others by
// name, each with whether the vendor answers for it yet.
func TestTheDomainsTheTokenReachesAreListed(t *testing.T) {
	v := cloudflaretest.New(t)
	v.Zones = map[string]string{"padaria.com.br": "pending", "acme.com.br": "active"}
	got, err := client(v).Domains(ctx)
	if err != nil || len(got) != 3 || got[0].Name != cloudflaretest.Domain || !got[0].Own ||
		got[1].Name != "acme.com.br" || !got[1].Active || got[1].Own || got[2].Name != "padaria.com.br" || got[2].Active {
		t.Fatalf("%v %+v", err, got)
	}
	v.NoZones = true
	if _, err := client(v).Domains(ctx); family.KindOf(err) != family.Refused {
		t.Fatalf("a token that may not list: %v", err)
	}
}
