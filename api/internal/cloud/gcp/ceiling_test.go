package gcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
)

// most is the ceiling of instances the service at an address has, as the
// vendor would answer it.
func most(thing map[string]any) string {
	scaling, _ := thing["scaling"].(map[string]any)
	return fmt.Sprint(scaling["maxInstanceCount"])
}

func TestAServiceIsBornWithItsCeilingAndOneWithoutItGetsIt(t *testing.T) {
	v, g, access := writer(t)
	ctx := context.Background()
	p := gcp.Program{Box: lojaBox, Name: "loja-web", Region: "us-central1", Image: gcp.Placeholder, Labels: ofCleanup, Most: 1}
	make := func() (bool, error) { return g.EnsureService(ctx, access, p) }
	until(t, "the service", make)
	if got := most(v.Made(lojaRun + "services/loja-web")); got != "1" {
		t.Fatalf("the ceiling: %s", got)
	}
	// Made again with the same ceiling, nothing is written.
	wrote := len(v.Writes)
	if ready, err := make(); !ready || err != nil || len(v.Writes) != wrote {
		t.Fatalf("again: %v %v %v", ready, err, v.Writes[wrote:])
	}
	// Another ceiling is the only thing that changes in one already there.
	before, _ := json.Marshal(v.Made(lojaRun + "services/loja-web")["template"])
	p.Most = 2
	until(t, "the new ceiling", make)
	after, _ := json.Marshal(v.Made(lojaRun + "services/loja-web")["template"])
	if got := most(v.Made(lojaRun + "services/loja-web")); got != "2" || string(before) != string(after) {
		t.Fatalf("the ceiling: %s; the template: %s, was %s", got, after, before)
	}
	if got := v.Writes[wrote:]; len(got) != 1 || !strings.HasPrefix(got[0], "PATCH ") {
		t.Errorf("writes: %v", got)
	}
	// With no ceiling asked, the one there is left alone.
	p.Most, wrote = 0, len(v.Writes)
	if ready, err := make(); !ready || err != nil || len(v.Writes) != wrote {
		t.Errorf("no ceiling asked: %v %v %v", ready, err, v.Writes[wrote:])
	}
}

func TestAPromotionKeepsTheCeiling(t *testing.T) {
	v, g, access := writer(t)
	ctx := context.Background()
	p := gcp.Program{Box: lojaBox, Name: "loja-web", Region: "us-central1", Image: gcp.Placeholder, Labels: ofCleanup, Most: 1}
	until(t, "the service", func() (bool, error) { return g.EnsureService(ctx, access, p) })
	until(t, "the version", func() (bool, error) {
		return g.EnsureVersion(ctx, access, gcp.Placed{Box: lojaBox, Region: "us-central1", Name: "loja-web"},
			gcp.Running{Image: "us-central1-docker.pkg.dev/aleogr-dev-loja-a4d2/loja/web@sha256:" + strings.Repeat("a", 64), Version: "9f8e7d6"}, false)
	})
	if got := most(v.Made(lojaRun + "services/loja-web")); got != "1" {
		t.Errorf("the ceiling after a promotion: %s", got)
	}
}
