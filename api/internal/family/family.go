// Package family holds what every family of vendors has in common
// (docs/families.md): the errors in common words and the borrowed access.
package family

import (
	"errors"
	"time"
)

// Kind is an error in common words, the same for every vendor.
type Kind string

const (
	NotConnected Kind = "not connected"      // there is no access
	Expired      Kind = "expired"            // the access ended
	Refused      Kind = "refused"            // the access does not allow this
	NotFound     Kind = "not found"          // the item does not exist
	TooManyCalls Kind = "too many calls"     // the vendor asked to slow down
	Unavailable  Kind = "vendor unavailable" // the vendor did not answer
	// NeedsWrite: the access only reads, and this asks to write. The
	// operator raises it on Connections.
	NeedsWrite Kind = "needs write"
	// MadeOutside: the item exists and is not the console's; nothing was
	// changed (docs/families.md, "The writing part").
	MadeOutside Kind = "made outside"
	// InUse: something still depends on the item, and nothing was removed
	// (docs/families.md, "The part that removes, changes and opens").
	InUse Kind = "in use"
	// LimitReached: the vendor's quota or plan does not allow one more.
	LimitReached Kind = "limit reached"
)

// Error is what a representative answers when it cannot do what was asked.
type Error struct {
	Kind   Kind
	Detail string // what the vendor said; never a secret
}

func (e *Error) Error() string {
	if e.Detail == "" {
		return string(e.Kind)
	}
	return string(e.Kind) + ": " + e.Detail
}

// KindOf tells the common word of err. An error that is not of a family is
// the vendor not answering as expected.
func KindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return Unavailable
}

// Access is what a vendor lends to the console in the operator's name. It
// is kept sealed in the browser and never stored at the service.
type Access struct {
	Token       string    `json:"t"`
	TokenEnds   time.Time `json:"te"`
	Renewal     string    `json:"r,omitempty"` // exchanges for a new access
	RenewalEnds time.Time `json:"re,omitempty"`
	// Granted is what the vendor said the access may do, when it says so
	// at the moment of lending.
	Granted []string `json:"g,omitempty"`
}

// Reach says what an access lets the console see and do.
type Reach struct {
	Accounts []string `json:"accounts"` // whose items are seen
	Can      []string `json:"can"`      // the permissions, as the vendor names them
	Sees     string   `json:"sees"`     // a sentence on what is and is not seen
	Manage   string   `json:"manage"`   // where the operator changes it, at the vendor
}
