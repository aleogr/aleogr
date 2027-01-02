package gcp_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp/gcptest"
	"github.com/aleogr/aleogr/api/internal/family"
)

const (
	lojaBox = "aleogr-dev-loja-a1b2"
	lojaRun = "/run.googleapis.com/v2/projects/" + lojaBox + "/locations/us-central1/"
	lojaIAM = "/iam.googleapis.com/v1/projects/" + lojaBox + "/serviceAccounts/"
	lojaJob = "/cloudscheduler.googleapis.com/v1/projects/" + lojaBox + "/locations/us-central1/jobs/loja-cleanup"
)

var (
	ofCleanup   = map[string]string{cloud.LabelManaged: "true", cloud.LabelProject: "loja", cloud.LabelEnvironment: "dev", cloud.LabelComponent: "cleanup"}
	lojaCleanup = gcp.Program{Box: lojaBox, Name: "loja-cleanup", Region: "us-central1", Image: gcp.PlaceholderJob, Labels: ofCleanup}
)

// programs is a box with the job of a component, its schedule, and a
// service of the same name.
func programs(t *testing.T) (*gcptest.Vendor, *gcp.GCP, family.Access) {
	v, g, access := writer(t)
	ctx := context.Background()
	until(t, "the job", func() (bool, error) { return g.EnsureJob(ctx, access, lojaCleanup) })
	until(t, "the service", func() (bool, error) { return g.EnsureService(ctx, access, lojaCleanup) })
	until(t, "the schedule", func() (bool, error) {
		return g.EnsureSchedule(ctx, access, gcp.Schedule{Box: lojaBox, Region: "us-central1", Name: "loja-cleanup", Job: "loja-cleanup",
			Account: "aleogr-scheduler", When: "0 6 * * *", Zone: "Etc/UTC", Mark: cloud.Mark(ofCleanup)})
	})
	return v, g, access
}

func TestWhatAComponentHasIsRemovedOnePieceAtATime(t *testing.T) {
	v, g, access := programs(t)
	ctx := context.Background()
	v.Slow = 2
	for _, c := range []struct {
		what, at string
		do       func() (bool, error)
	}{
		{"the schedule", lojaJob, func() (bool, error) { return g.RemoveSchedule(ctx, access, lojaCleanup) }},
		{"the identity", lojaIAM + "loja-cleanup@" + lojaBox + ".iam.gserviceaccount.com", func() (bool, error) { return g.RemoveIdentity(ctx, access, lojaCleanup) }},
		{"the job", lojaRun + "jobs/loja-cleanup", func() (bool, error) { return g.RemoveProgram(ctx, access, lojaCleanup, true) }},
	} {
		wrote := len(v.Writes)
		// Gone means read as gone: accepting the call is not the end.
		if ready, err := c.do(); ready || err != nil {
			t.Fatalf("%s: %v %v", c.what, ready, err)
		}
		until(t, c.what, c.do)
		if v.Made(c.at) != nil {
			t.Errorf("%s is still there", c.what)
		}
		if got := v.Writes[wrote:]; len(got) != 1 || got[0] != "DELETE "+c.at {
			t.Errorf("%s: %v", c.what, got)
		}
		// What is gone is done.
		if ready, err := c.do(); !ready || err != nil {
			t.Errorf("%s, again: %v %v", c.what, ready, err)
		}
	}
	if v.Made(lojaRun+"services/loja-cleanup") == nil {
		t.Error("the service went with the job")
	}
	until(t, "the service", func() (bool, error) { return g.RemoveProgram(ctx, access, lojaCleanup, false) })
}

func TestWhatIsNotOfTheComponentIsNeverRemoved(t *testing.T) {
	v, g, access := programs(t)
	ctx := context.Background()
	v.Made(lojaRun + "jobs/loja-cleanup")["labels"] = map[string]any{}
	v.Made(lojaRun + "services/loja-cleanup")["labels"].(map[string]any)[cloud.LabelComponent] = "other"
	v.Made(lojaJob)["description"] = "mine"
	v.Made(lojaIAM + "loja-cleanup@" + lojaBox + ".iam.gserviceaccount.com")["description"] = ""
	wrote := len(v.Writes)
	for what, do := range map[string]func() (bool, error){
		"job":      func() (bool, error) { return g.RemoveProgram(ctx, access, lojaCleanup, true) },
		"service":  func() (bool, error) { return g.RemoveProgram(ctx, access, lojaCleanup, false) },
		"schedule": func() (bool, error) { return g.RemoveSchedule(ctx, access, lojaCleanup) },
		"identity": func() (bool, error) { return g.RemoveIdentity(ctx, access, lojaCleanup) },
	} {
		if ready, err := do(); ready || family.KindOf(err) != family.MadeOutside {
			t.Errorf("%s: %v %v", what, ready, err)
		}
	}
	if len(v.Writes) != wrote {
		t.Errorf("wrote %v", v.Writes[wrote:])
	}
}

func TestAProgramLeavesTheDatabase(t *testing.T) {
	v, g, access := writer(t)
	ctx := context.Background()
	until(t, "the instance", func() (bool, error) { return g.EnsureInstance(ctx, access, theInstance) })
	account := func(name string) string { return name + "@" + lojaBox + ".iam.gserviceaccount.com" }
	user := func(name string) string { return instance + "/users/" + name + "@" + lojaBox + ".iam" }
	for _, name := range []string{"loja-api", "loja-web"} {
		until(t, name, func() (bool, error) {
			return g.EnsureDatabaseUser(ctx, access, shared, theInstance.Name, account(name))
		})
	}
	leave := func(name string) {
		t.Helper()
		asked := ""
		until(t, name, func() (bool, error) {
			var ready bool
			var err error
			ready, asked, err = g.LeaveDatabase(ctx, access, shared, theInstance.Name, account(name), asked)
			return ready, err
		})
	}
	policy := func() string {
		raw, _ := json.Marshal(v.Made(crm + "projects/" + shared + ":policy"))
		return string(raw)
	}
	// One that owns something there stays as a user, and may no longer sign in.
	v.Owns["loja-api@"+lojaBox+".iam"] = true
	leave("loja-api")
	if v.Made(user("loja-api")) == nil || strings.Contains(policy(), "loja-api@") || !strings.Contains(policy(), "loja-web@") {
		t.Errorf("api: %v %s", v.Made(user("loja-api")), policy())
	}
	leave("loja-web")
	if v.Made(user("loja-web")) != nil || strings.Contains(policy(), "loja-web@") {
		t.Errorf("web: %v %s", v.Made(user("loja-web")), policy())
	}
	leave("loja-web")
	// Stopped, the instance is not turned on for this: the user stays.
	until(t, "loja-web", func() (bool, error) {
		return g.EnsureDatabaseUser(ctx, access, shared, theInstance.Name, account("loja-web"))
	})
	if _, err := g.Turn(ctx, access, shared, theInstance.Name, false); err != nil {
		t.Fatal(err)
	}
	leave("loja-web")
	if v.Made(user("loja-web")) == nil || strings.Contains(policy(), "loja-web@") {
		t.Errorf("stopped: %v %s", v.Made(user("loja-web")), policy())
	}
}

// withBox is the box of an environment inside the folder of its project.
func withBox(t *testing.T) (*gcptest.Vendor, *gcp.GCP, family.Access) {
	v, g, access := writer(t)
	v.Put(crm+"folders/5", map[string]any{"name": "folders/5", "displayName": "loja", "parent": "organizations/1", "state": "ACTIVE"})
	v.Put(crm+"projects/"+lojaBox, map[string]any{"projectId": lojaBox, "name": "projects/7", "parent": "folders/5", "state": "ACTIVE",
		"labels": map[string]any{cloud.LabelManaged: "true", cloud.LabelProject: "loja", cloud.LabelEnvironment: "dev"}})
	return v, g, access
}

var ofDev = map[string]string{cloud.LabelManaged: "true", cloud.LabelProject: "loja", cloud.LabelEnvironment: "dev"}

func TestABoxIsMarkedForRemovalAndItsFolderGoesEmpty(t *testing.T) {
	v, g, access := withBox(t)
	ctx := context.Background()
	// The folder stays while a box is in it.
	if kept, err := g.RemoveFolder(ctx, access, "folders/5", "loja"); !kept || err != nil || len(v.Writes) != 0 {
		t.Fatalf("with a box: %v %v %v", kept, err, v.Writes)
	}
	if ready, err := g.RemoveBox(ctx, access, lojaBox, ofDev); ready || err != nil {
		t.Fatalf("accepting the call is not the end: %v %v", ready, err)
	}
	for range 2 {
		if ready, err := g.RemoveBox(ctx, access, lojaBox, ofDev); !ready || err != nil {
			t.Fatalf("marked: %v %v", ready, err)
		}
	}
	for range 2 {
		if kept, err := g.RemoveFolder(ctx, access, "folders/5", "loja"); kept || err != nil {
			t.Fatalf("empty: %v %v", kept, err)
		}
	}
	if len(v.Writes) != 2 || v.Made(crm + "projects/" + lojaBox)["state"] != "DELETE_REQUESTED" || v.Made(crm + "folders/5")["state"] != "DELETE_REQUESTED" {
		t.Errorf("wrote %v", v.Writes)
	}
	if boxes, err := g.Boxes(ctx, access); err != nil || len(boxes) != 0 {
		t.Errorf("still shown: %v %v", boxes, err)
	}
}

func TestABoxAndAFolderTheConsoleDidNotMakeStay(t *testing.T) {
	v, g, access := withBox(t)
	ctx := context.Background()
	labels := v.Made(crm + "projects/" + lojaBox)["labels"].(map[string]any)
	for key, other := range map[string]string{cloud.LabelManaged: "", cloud.LabelProject: "other", cloud.LabelEnvironment: "uat"} {
		was := labels[key]
		labels[key] = other
		if ready, err := g.RemoveBox(ctx, access, lojaBox, ofDev); ready || family.KindOf(err) != family.MadeOutside {
			t.Errorf("%s: %v %v", key, ready, err)
		}
		labels[key] = was
	}
	// Without the mark asked for, nothing says whose it is.
	if ready, err := g.RemoveBox(ctx, access, lojaBox, nil); ready || err == nil {
		t.Errorf("no mark asked: %v %v", ready, err)
	}
	v.Forget(func(at string) bool { return at == crm+"projects/"+lojaBox })
	// Another name, another folder inside, and right under nothing.
	folder := v.Made(crm + "folders/5")
	folder["displayName"] = "old things"
	if kept, err := g.RemoveFolder(ctx, access, "folders/5", "loja"); !kept || err != nil {
		t.Errorf("another name: %v %v", kept, err)
	}
	folder["displayName"] = "loja"
	v.Put(crm+"folders/6", map[string]any{"name": "folders/6", "displayName": "x", "parent": "folders/5", "state": "ACTIVE"})
	if kept, err := g.RemoveFolder(ctx, access, "folders/5", "loja"); !kept || err != nil {
		t.Errorf("with a folder inside: %v %v", kept, err)
	}
	if kept, err := g.RemoveFolder(ctx, access, "organizations/1", "loja"); !kept || err != nil {
		t.Errorf("not a folder: %v %v", kept, err)
	}
	if len(v.Writes) != 0 {
		t.Errorf("wrote %v", v.Writes)
	}
}
