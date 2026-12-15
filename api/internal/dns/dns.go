// Package dns is the reading part of the DNS family (docs/families.md): the
// records of a domain, what each one is for and whether the console manages
// it. The grouping is done here, the same for every vendor.
package dns

import (
	"encoding/json"
	"strings"
	"time"
)

// What a record is for.
const (
	ProjectAddress = "project address"
	Email          = "e-mail"
	DomainProof    = "domain proof"
	Other          = "other"
)

// Purposes is the order the groups are shown in.
var Purposes = []string{DomainProof, Email, ProjectAddress, Other}

// ManagedMark starts the comment of a record the console manages, where
// the vendor keeps the mark in a comment.
const ManagedMark = "aleogr-managed"

// Record is one record of a domain.
type Record struct {
	ID      string `json:"id"`
	Link    string `json:"link"` // where the operator sees it at the vendor
	Name    string `json:"name"`
	Type    string `json:"type"`
	Content string `json:"content"`
	// TTL is for how many seconds the answer may be cached; zero when the
	// vendor decides.
	TTL int `json:"ttl"`
	// Proxied is nil where the vendor has no proxy.
	Proxied *bool  `json:"proxied,omitempty"`
	Purpose string `json:"purpose"`
	// Why says, in one sentence, how the purpose was understood.
	Why     string            `json:"why"`
	Labels  map[string]string `json:"labels"`
	Managed bool              `json:"managed"`
	ReadAt  time.Time         `json:"readAt"`
	// Properties is everything else the vendor answered.
	Properties json.RawMessage `json:"properties"`
}

// Marked reads a comment that may carry the console's mark:
//
//	aleogr-managed project=loja environment=uat component=api
//
// Any other comment, or none, means not managed.
func Marked(comment string) (bool, map[string]string) {
	labels := map[string]string{}
	words := strings.Fields(comment)
	if len(words) == 0 || words[0] != ManagedMark {
		return false, labels
	}
	for _, word := range words[1:] {
		if key, value, ok := strings.Cut(word, "="); ok && key != "" {
			labels["aleogr-"+key] = value
		}
	}
	return true, labels
}

// Purpose tells what a record of domain is for, and why it was understood
// so. It looks only at the name, the type and the content.
func Purpose(domain string, r Record) (string, string) {
	name := strings.ToLower(strings.TrimSuffix(r.Name, "."))
	domain = strings.ToLower(strings.TrimSuffix(domain, "."))
	under := strings.TrimSuffix(strings.TrimSuffix(name, domain), ".") // "" for the domain itself
	labels := strings.Split(under, ".")
	first := labels[0]
	content := strings.ToLower(strings.Trim(r.Content, `"`))
	kind := strings.ToUpper(r.Type)

	switch {
	case kind == "MX":
		return Email, "It says which servers receive the e-mail of this name."
	case kind == "TXT" && strings.HasPrefix(content, "v=spf1"):
		return Email, "It says which servers may send e-mail for this name (SPF)."
	case first == "_dmarc":
		return Email, "It says what to do with e-mail that fails the checks (DMARC)."
	case strings.Contains("."+under+".", "._domainkey."):
		return Email, "It publishes a key that signs the e-mail sent (DKIM)."
	case first == "_mta-sts" || strings.HasPrefix(under, "_smtp._tls") || strings.Contains("."+under+".", "._bimi."):
		return Email, "It is part of how e-mail for this domain is delivered or shown."
	case first == "_acme-challenge":
		return DomainProof, "It proves control of the name to whoever issues a certificate."
	case kind == "TXT" && (strings.Contains(content, "-verification=") || strings.Contains(content, "-verify=") ||
		strings.Contains(content, "_verify_") || strings.HasPrefix(content, "v=verifydomain")):
		return DomainProof, "It proves to a service that the domain belongs to its owner."
	case strings.HasPrefix(first, "_") && (kind == "TXT" || kind == "CNAME"):
		return DomainProof, "Its name starts with an underscore: a service asked for it to check the domain."
	case (kind == "A" || kind == "AAAA" || kind == "CNAME") && !hidden(labels):
		switch {
		case under == "":
			return ProjectAddress, "It is the address of the domain itself."
		case len(labels) == 1:
			return ProjectAddress, "It is an address one level under the domain."
		}
		// Deeper than the single level the console's own names use; it is
		// an address all the same.
		return ProjectAddress, "It is an address under " + strings.Join(labels[1:], ".") + "." + domain + ", deeper than the one level the console uses."
	}
	return Other, "The console does not know what this record is for."
}

// hidden tells whether any part of a name starts with an underscore: such
// names serve a service, not a visitor.
func hidden(labels []string) bool {
	for _, l := range labels {
		if strings.HasPrefix(l, "_") {
			return true
		}
	}
	return false
}
