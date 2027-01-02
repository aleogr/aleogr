package gcp

import (
	"context"
	"net/http"
	"strconv"

	"github.com/aleogr/aleogr/api/internal/family"
)

// A service that answers anyone (decision 77): the vendor stops checking
// who calls it. It is of the service and not of a version, so the next
// versions keep it.

// EnsureOpen makes a service answer anyone. Its ceiling of instances has to
// be the one whose cost was shown: with another, or none, it is refused.
// Not ready with no error: ask again later.
func (g *GCP) EnsureOpen(ctx context.Context, access family.Access, p Placed, most int) (ready bool, err error) {
	return g.answers(ctx, access, p, true, func(k kept) error {
		if most < 1 || k.now.Most != most {
			said := "no ceiling of instances"
			if k.now.Most > 0 {
				said = "a ceiling of " + strconv.Itoa(k.now.Most)
			}
			return &family.Error{Kind: family.Refused, Detail: p.Name + " has " + said + " in the cloud, and the cost was shown with " + strconv.Itoa(most) +
				": it is not opened. \"Initialize again\", on the environment, puts the ceiling of the project file"}
		}
		return nil
	})
}

// EnsureClosed makes a service check again who calls it.
func (g *GCP) EnsureClosed(ctx context.Context, access family.Access, p Placed) (ready bool, err error) {
	return g.answers(ctx, access, p, false, func(kept) error { return nil })
}

func (g *GCP) answers(ctx context.Context, access family.Access, p Placed, anyone bool, allowed func(kept) error) (bool, error) {
	k, err := g.keptAt(ctx, access, p)
	if err != nil {
		return false, err
	}
	if err := allowed(k); err != nil {
		return false, err
	}
	if k.busy {
		return false, nil
	}
	if now, _ := k.all["invokerIamDisabled"].(bool); now == anyone {
		if k.failed != "" {
			return false, &family.Error{Kind: family.Refused, Detail: p.Name + " did not come up: " + k.failed}
		}
		return k.now.Fine, nil
	}
	k.all["invokerIamDisabled"] = anyone
	for _, own := range vendorsOwn {
		delete(k.all, own)
	}
	_, err = g.call(ctx, access.Token, http.MethodPatch, g.placed(p), k.all, nil)
	return false, settling(waiting(err))
}
