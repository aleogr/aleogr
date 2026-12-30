// Package cloud is the contract of the cloud family (docs/families.md),
// reading part. Each vendor is a package below it.
package cloud

import (
	"encoding/json"
	"strings"
	"time"
)

// The labels the console knows its own things by (docs/naming.md).
const (
	LabelProject     = "aleogr-project"
	LabelEnvironment = "aleogr-environment"
	LabelComponent   = "aleogr-component"
	LabelTenant      = "aleogr-tenant"
	LabelManaged     = "aleogr-managed"
	// LabelVersion is the name people know a promoted version by: its image
	// is named by a digest.
	LabelVersion = "aleogr-version"
)

// Managed tells whether labels carry the mark of the console.
func Managed(labels map[string]string) bool { return labels[LabelManaged] == "true" }

// Mark writes labels as one line of text, for the kinds of resource where
// the vendor keeps no labels: the line goes in the description
// (docs/families.md).
//
//	aleogr-managed project=shared
func Mark(labels map[string]string) string {
	text := LabelManaged
	for _, key := range []string{LabelProject, LabelEnvironment, LabelComponent, LabelTenant} {
		if v := labels[key]; v != "" {
			text += " " + strings.TrimPrefix(key, "aleogr-") + "=" + v
		}
	}
	return text
}

// Marked reads a description that may carry the mark. Any other text, or
// none, answers nil: not managed.
func Marked(text string) map[string]string {
	words := strings.Fields(text)
	if len(words) == 0 || words[0] != LabelManaged {
		return nil
	}
	labels := map[string]string{LabelManaged: "true"}
	for _, word := range words[1:] {
		if key, value, ok := strings.Cut(word, "="); ok && key != "" {
			labels["aleogr-"+key] = value
		}
	}
	return labels
}

// The kinds of resource the contract names. Anything else is Other, shown
// with the vendor's own kind.
const (
	Service          = "service"
	Job              = "job"
	ScheduledJob     = "scheduled job"
	StaticSite       = "static site"
	DatabaseInstance = "database instance"
	StorageBucket    = "storage bucket"
	Secret           = "secret"
	ImageRegistry    = "image registry"
	PrivateNetwork   = "private network"
	Other            = "other"
)

// The status in common words (docs/families.md). The vendor's own word is
// always kept beside it.
const (
	Fine           = "fine"
	NeedsAttention = "needs attention"
	Stopped        = "stopped"
	Absent         = "absent"
	Unknown        = "unknown"
)

// Box is where resources and billing live: a project in gcp, an account
// in aws.
type Box struct {
	ID     string            `json:"id"`   // the vendor's own identifier
	Link   string            `json:"link"` // its page at the vendor
	Name   string            `json:"name"`
	Where  string            `json:"where"`  // where it sits in the vendor's hierarchy
	Status string            `json:"status"` // in common words
	Said   string            `json:"said"`   // the vendor's own word
	Labels map[string]string `json:"labels"`
	// Managed means the box carries the mark of the console.
	Managed bool      `json:"managed"`
	ReadAt  time.Time `json:"readAt"`
	// Properties is everything the vendor returned, as it came.
	Properties json.RawMessage `json:"properties"`
}

// Hidden is what a representative leaves where it took a value out of
// what the vendor answered. The screen writes "Value never shown" there
// (decision 43).
const Hidden = "aleogr:value-never-shown"

// Resource is one thing inside a box.
type Resource struct {
	ID         string            `json:"id"`
	Link       string            `json:"link"`
	Kind       string            `json:"kind"`       // one of the kinds of the contract
	VendorKind string            `json:"vendorKind"` // what the vendor calls it
	Name       string            `json:"name"`
	Region     string            `json:"region"`
	Status     string            `json:"status"` // in common words
	Said       string            `json:"said"`   // the vendor's own word
	Labels     map[string]string `json:"labels"`
	Managed    bool              `json:"managed"`
	// Fields are the fields the contract names for the kind. Names of
	// variables and of secrets may be here; values of secrets never.
	Fields     map[string]any  `json:"fields"`
	ReadAt     time.Time       `json:"readAt"`
	Properties json.RawMessage `json:"properties"`
}

// NotRead is a part of a box that could not be read, and why. A box is
// shown with what could be read; what could not is said, never hidden.
type NotRead struct {
	What string `json:"what"` // which kind of resource, in the vendor's words
	Kind string `json:"kind"` // the error in common words
	Why  string `json:"why"`
}

// Reading is what was found in one box.
type Reading struct {
	Resources []Resource `json:"resources"`
	Regions   []string   `json:"regions"` // the regions that were read
	NotRead   []NotRead  `json:"notRead"`
	ReadAt    time.Time  `json:"readAt"`
}

// Cost is what one box spent in a period, in one currency. Amounts are in
// millionths of the currency, so that sums are exact.
type Cost struct {
	Box      string `json:"box"` // the vendor's identifier; empty: not tied to a box
	Currency string `json:"currency"`
	Gross    int64  `json:"gross"`   // before credits
	Credits  int64  `json:"credits"` // what the vendor gave back; zero or negative
	Net      int64  `json:"net"`     // gross plus credits
}

// Costs is what the vendor has counted for a period. The vendor counts
// late: CountedUntil says up to when.
type Costs struct {
	From  time.Time `json:"from"`
	To    time.Time `json:"to"` // not included
	Items []Cost    `json:"items"`
	// CountedUntil is the end of the last usage the vendor has counted in
	// the period; zero when it has counted nothing.
	CountedUntil time.Time `json:"countedUntil"`
	// LastCounted is the end of the last usage the vendor has counted in
	// any period; zero when it has counted nothing at all. A period that
	// ends after it is not whole yet.
	LastCounted time.Time `json:"lastCounted"`
	ReadAt      time.Time `json:"readAt"`
}
