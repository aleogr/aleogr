package dns

import (
	"strings"
	"testing"
)

func TestWhatARecordIsForIsReadFromNameTypeAndContent(t *testing.T) {
	for _, c := range []struct{ kind, name, content, want string }{
		{"MX", "loja.com.br", "mail.example.net", Email},
		{"TXT", "loja.com.br", `"v=spf1 include:_spf.example.net ~all"`, Email},
		{"TXT", "_dmarc.loja.com.br", `"v=DMARC1; p=quarantine"`, Email},
		{"CNAME", "k1._domainkey.id.loja.com.br", "k1.example.net", Email},
		{"TXT", "loja.com.br", `"acme-verification=abc"`, DomainProof},
		{"TXT", "_acme-challenge.loja.com.br", "abc", DomainProof},
		{"CNAME", "_abc.loja.com.br", "x.example.net", DomainProof},
		{"A", "loja.com.br", "192.0.2.1", ProjectAddress},
		{"CNAME", "loja-uat.loja.com.br", "ghs.example.net", ProjectAddress},
		{"CNAME", "acme.loja-uat.loja.com.br", "ghs.example.net", ProjectAddress},
		{"AAAA", "a.b.loja-uat.loja.com.br", "2001:db8::1", ProjectAddress},
		{"A", "x._tcp.loja.com.br", "192.0.2.1", Other},
		{"TXT", "loja.com.br", `"hello"`, Other},
		{"SRV", "_sip._tcp.loja.com.br", "0 5 5060 sip.example.net", Other},
	} {
		got, why := Purpose("loja.com.br", Record{Type: c.kind, Name: c.name, Content: c.content})
		if got != c.want || why == "" {
			t.Errorf("%s %s: got %q (%s), want %q", c.kind, c.name, got, why, c.want)
		}
	}
	_, why := Purpose("loja.com.br", Record{Type: "CNAME", Name: "acme.loja-uat.loja.com.br"})
	if !strings.Contains(why, "under loja-uat.loja.com.br") {
		t.Errorf("a deeper address does not say under what: %s", why)
	}
}
