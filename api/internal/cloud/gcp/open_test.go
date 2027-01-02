package gcp_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/family"
)

func TestAServiceAnswersAnyoneOnlyWithItsCeiling(t *testing.T) {
	v, g, access := writer(t)
	ctx := context.Background()
	p := gcp.Program{Box: lojaBox, Name: "loja-web", Region: "us-central1", Image: gcp.Placeholder, Labels: ofCleanup, Most: 1}
	until(t, "the service", func() (bool, error) { return g.EnsureService(ctx, access, p) })
	at := gcp.Placed{Box: lojaBox, Region: "us-central1", Name: "loja-web"}
	service := func() map[string]any { return v.Made(lojaRun + "services/loja-web") }

	// Another ceiling than the one shown, or none: what it would cost is
	// not what was shown.
	wrote := len(v.Writes)
	for _, most := range []int{0, 2} {
		if _, err := g.EnsureOpen(ctx, access, at, most); family.KindOf(err) != family.Refused || len(v.Writes) != wrote {
			t.Errorf("with the ceiling %d: %v", most, err)
		}
	}
	template := service()["template"]
	until(t, "the open service", func() (bool, error) { return g.EnsureOpen(ctx, access, at, 1) })
	if service()["invokerIamDisabled"] != true || most(service()) != "1" || !reflect.DeepEqual(service()["template"], template) {
		t.Errorf("open: %v", service())
	}
	wrote = len(v.Writes)
	if ready, err := g.EnsureOpen(ctx, access, at, 1); !ready || err != nil || len(v.Writes) != wrote {
		t.Errorf("again: %v %v", ready, err)
	}
	// A new version is as open as the one before.
	until(t, "the version", func() (bool, error) {
		return g.EnsureVersion(ctx, access, at, gcp.Running{Image: "us-central1-docker.pkg.dev/aleogr-dev-loja-a4d2/loja/web:2"}, false)
	})
	if service()["invokerIamDisabled"] != true || most(service()) != "1" {
		t.Errorf("after a promotion: %v", service())
	}
	until(t, "the closed service", func() (bool, error) { return g.EnsureClosed(ctx, access, at) })
	if service()["invokerIamDisabled"] == true || most(service()) != "1" {
		t.Errorf("closed: %v", service())
	}
	wrote = len(v.Writes)
	if ready, err := g.EnsureClosed(ctx, access, at); !ready || err != nil || len(v.Writes) != wrote {
		t.Errorf("closed again: %v %v", ready, err)
	}
}

func TestAServiceMadeOutsideIsNotOpened(t *testing.T) {
	v, g, access := writer(t)
	ctx := context.Background()
	until(t, "the service", func() (bool, error) {
		return g.EnsureService(ctx, access, gcp.Program{Box: lojaBox, Name: "loja-web", Region: "us-central1", Image: gcp.Placeholder, Labels: ofCleanup, Most: 1})
	})
	delete(v.Made(lojaRun+"services/loja-web"), "labels")
	at := gcp.Placed{Box: lojaBox, Region: "us-central1", Name: "loja-web"}
	if _, err := g.EnsureOpen(context.Background(), access, at, 1); family.KindOf(err) != family.MadeOutside {
		t.Error(err)
	}
	if _, err := g.EnsureClosed(context.Background(), access, at); family.KindOf(err) != family.MadeOutside {
		t.Error(err)
	}
}
