package gcp_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp/gcptest"
	"github.com/aleogr/aleogr/api/internal/family"
)

const (
	hostBox  = "aleogr-shared-k7m2"
	hostSQL  = "/sqladmin.googleapis.com/v1/projects/" + hostBox + "/instances/main"
	hostNet  = "/compute.googleapis.com/compute/v1/projects/" + hostBox
	hostBack = hostBox + "-backups"
)

// withShared is an instance that is on, with the database of an environment.
func withShared(t *testing.T) (*gcptest.Vendor, *gcp.GCP, family.Access) {
	v, g, access := writer(t)
	v.Put(hostSQL, map[string]any{"name": "main", "state": "RUNNABLE", "settings": map[string]any{"activationPolicy": "ALWAYS",
		"userLabels": map[string]string{"aleogr-managed": "true"}}})
	v.Put(hostSQL+"/databases/loja_dev_a1b2", map[string]any{"name": "loja_dev_a1b2"})
	return v, g, access
}

func TestADatabaseIsCopiedNow(t *testing.T) {
	v, g, access := withShared(t)
	ctx := context.Background()
	c := gcp.CopyOf{Box: hostBox, Instance: "main", Database: "loja_dev_a1b2", Bucket: hostBack, Object: "loja_dev_a1b2/2026-01-01-103000.sql.gz"}
	done, err := g.CopyNow(ctx, access, c, "")
	if err != nil || done.Ready || done.Operation == "" {
		t.Fatalf("%+v %v", done, err)
	}
	done, err = g.CopyNow(ctx, access, c, done.Operation)
	if err != nil || !done.Ready || done.Size != 2048 || done.None {
		t.Fatalf("%+v %v", done, err)
	}
	// One that fails says why, and is not taken for a copy.
	v.Busy["copy"] = 1
	c.Object = "loja_dev_a1b2/2026-01-01-104000.sql.gz"
	done, _ = g.CopyNow(ctx, access, c, "")
	if done, err = g.CopyNow(ctx, access, c, done.Operation); err == nil || done.Ready || !strings.Contains(err.Error(), "the bucket said no") {
		t.Errorf("%+v %v", done, err)
	}
	// The vendor says it ended well, and the file is not in the bucket.
	v.Put("/sqladmin.googleapis.com/v1/projects/"+hostBox+"/operations/op-x", map[string]any{"status": "DONE"})
	if done, err = g.CopyNow(ctx, access, c, "op-x"); err == nil || done.Ready {
		t.Errorf("%+v %v", done, err)
	}
	// A database that is not there has nothing to copy.
	c.Database = "loja_uat_c3d4"
	if done, err = g.CopyNow(ctx, access, c, ""); err != nil || !done.Ready || !done.None {
		t.Errorf("%+v %v", done, err)
	}
}

func TestADatabaseInUseIsAskedForAgain(t *testing.T) {
	v, g, access := withShared(t)
	ctx := context.Background()
	v.Busy["database"] = 1
	left, err := g.RemoveDatabase(ctx, access, hostBox, "main", "loja_dev_a1b2", "")
	if err != nil || left.Ready || left.Operation == "" {
		t.Fatalf("%+v %v", left, err)
	}
	left, err = g.RemoveDatabase(ctx, access, hostBox, "main", "loja_dev_a1b2", left.Operation)
	if err != nil || left.Ready || left.Operation != "" || !strings.Contains(left.Why, "accessed by other users") {
		t.Fatalf("%+v %v", left, err)
	}
	for n := 0; !left.Ready && n < 5; n++ {
		if left, err = g.RemoveDatabase(ctx, access, hostBox, "main", "loja_dev_a1b2", left.Operation); err != nil {
			t.Fatal(err)
		}
	}
	if !left.Ready || v.Made(hostSQL+"/databases/loja_dev_a1b2") != nil {
		t.Errorf("%+v", left)
	}
	if _, err := g.RemoveDatabase(ctx, access, hostBox, "main", "postgres", ""); err == nil {
		t.Error("the vendor's own database was asked away")
	}
}

func TestTheAccountsOfABoxInTheInstance(t *testing.T) {
	v, g, access := withShared(t)
	ctx := context.Background()
	web, worker := "loja-web@"+lojaBox+".iam.gserviceaccount.com", "loja-worker@"+lojaBox+".iam.gserviceaccount.com"
	until(t, "the user", func() (bool, error) { return g.EnsureDatabaseUser(ctx, access, hostBox, "main", web) })
	until(t, "another's user", func() (bool, error) {
		return g.EnsureDatabaseUser(ctx, access, hostBox, "main", "loja-web@aleogr-uat-loja-c3d4.iam.gserviceaccount.com")
	})
	// One that only kept the permission counts too.
	until(t, "the other user", func() (bool, error) { return g.EnsureDatabaseUser(ctx, access, hostBox, "main", worker) })
	v.Forget(func(at string) bool { return strings.Contains(at, "/users/loja-worker") })
	got, err := g.DatabaseAccounts(ctx, access, hostBox, "main", lojaBox)
	if err != nil || len(got) != 2 || got[0] != web || got[1] != worker {
		t.Errorf("%v %v", got, err)
	}
}

func TestABoxLeavesTheSharedNetwork(t *testing.T) {
	v, g, access := writer(t)
	ctx := context.Background()
	a := gcp.Attached{Host: hostBox, Network: "aleogr-shared", Region: "us-central1", Box: lojaBox, Number: "72"}
	other := gcp.Attached{Host: hostBox, Network: "aleogr-shared", Region: "us-central1", Box: "aleogr-uat-loja-c3d4", Number: "73"}
	until(t, "the network", func() (bool, error) { return g.EnsureAttached(ctx, access, a) })
	until(t, "the network of another", func() (bool, error) { return g.EnsureAttached(ctx, access, other) })
	v.Busy["network"] = 1
	var left gcp.Left
	var err error
	waited := false
	for n := 0; !left.Ready && n < 9; n++ {
		if left, err = g.LeaveNetwork(ctx, access, a, left.Operation); err != nil {
			t.Fatal(err)
		}
		waited = waited || strings.Contains(left.Why, "in use")
	}
	if !left.Ready || !waited {
		t.Fatalf("%+v %v", left, waited)
	}
	using, _ := json.Marshal(v.Made(hostNet + "/getXpnResources"))
	policy, _ := json.Marshal(v.Made(hostNet + "/regions/us-central1/subnetworks/aleogr-shared:policy"))
	if strings.Contains(string(using), lojaBox) || !strings.Contains(string(using), other.Box) ||
		strings.Contains(string(policy), "service-72@") || !strings.Contains(string(policy), "service-73@") {
		t.Errorf("%s\n%s", using, policy)
	}
	wrote := len(v.Writes)
	if left, err = g.LeaveNetwork(ctx, access, a, ""); err != nil || !left.Ready || len(v.Writes) != wrote {
		t.Errorf("again: %+v %v", left, err)
	}
}

func TestABoxNoLongerReadsTheRegistryOfAnother(t *testing.T) {
	v, g, access := writer(t)
	ctx := context.Background()
	i := gcp.Image{Box: lojaBox, Region: "us-central1", Registry: "loja"}
	for _, number := range []string{"72", "73"} {
		if err := g.EnsureReader(ctx, access, i, number); err != nil {
			t.Fatal(err)
		}
	}
	if err := g.RemoveReader(ctx, access, i, "72"); err != nil {
		t.Fatal(err)
	}
	policy, _ := json.Marshal(v.Made("/artifactregistry.googleapis.com/v1/projects/" + lojaBox + "/locations/us-central1/repositories/loja:policy"))
	if strings.Contains(string(policy), "service-72@") || !strings.Contains(string(policy), "service-73@") {
		t.Errorf("%s", policy)
	}
}
