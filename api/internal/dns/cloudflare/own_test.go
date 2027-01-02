package cloudflare_test

import (
	"context"
	"testing"

	"github.com/aleogr/aleogr/api/internal/dns/cloudflare"
	"github.com/aleogr/aleogr/api/internal/dns/cloudflare/cloudflaretest"
	"github.com/aleogr/aleogr/api/internal/family"
)

func TestTheRecordsOfAnotherDomainAreRead(t *testing.T) {
	v := cloudflaretest.New(t)
	c := cloudflare.New(cloudflare.Config{Token: cloudflaretest.Token, ZoneID: cloudflaretest.ZoneID, BaseURL: v.Srv.URL})
	v.Zones = map[string]string{"padaria.com.br": "active"}
	v.Record("A", "loja.com.br", "192.0.2.1", "")
	v.RecordOf("padaria.com.br", "MX", "padaria.com.br", "mail.example.com")
	got, err := c.RecordsOf(context.Background(), "padaria.com.br")
	if err != nil || len(got) != 1 || got[0].Type != "MX" || got[0].Name != "padaria.com.br" {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := c.RecordsOf(context.Background(), "acme.com.br"); family.KindOf(err) != family.Refused {
		t.Errorf("a domain the token does not reach: %v", err)
	}
}
