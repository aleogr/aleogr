package server

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/automation"
	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
	"github.com/aleogr/aleogr/api/internal/repository/github/githubtest"
)

func environmentBody(kind, environment, has string) string {
	if has != "" {
		has = `,"has":` + has
	}
	return `{"kind":"` + kind + `","input":{"owner":"operator","name":"padaria","project":"padaria","environment":"` + environment + `"` + has + `}}`
}

type environmentGot struct {
	Has     json.RawMessage
	Way     []struct{ What, Why, Do, Link, Environment string }
	Link    string
	Network bool
	Unseen  []string
}

// stands is what the page is told of the environment in the cloud.
func stands(t *testing.T, h *hosted, environment string) environmentGot {
	t.Helper()
	code, body, _ := h.call("GET", EnvironmentLeftPath+"?project=padaria&environment="+environment)
	var got environmentGot
	if code != 200 || json.Unmarshal([]byte(body), &got) != nil {
		t.Fatalf("%d %s", code, body)
	}
	return got
}

// environmentOut takes an environment out of the file, as the merge does.
func environmentOut(t *testing.T, h *hosted, environment string) {
	t.Helper()
	// The example is a chain: prd receives from uat, and uat from dev.
	if after := map[string]string{"dev": "uat", "uat": "prd"}[environment]; asInFile([]byte(h.vendor.Files["operator/padaria"]), after).There {
		environmentOut(t, h, after)
	}
	out, err := withoutEnvironment([]byte(h.vendor.Files["operator/padaria"]), environment)
	if err != nil {
		t.Fatal(err)
	}
	h.vendor.Files["operator/padaria"] = string(out)
}

func TestAnEnvironmentLeavesTheFileAndNothingElseDoes(t *testing.T) {
	h := padaria(t)
	start := h.vendor.Written["operator/padaria"][repository.ProjectFilePath]
	two, err := withoutEnvironment([]byte(start), "prd")
	if err != nil || !strings.HasPrefix(start, string(two[:len(two)/2])) || !asInFile(two, "uat").There || asInFile(two, "prd").There {
		t.Fatalf("%v\n%s", err, two)
	}
	if _, err := withoutEnvironment(two, "dev"); err == nil || !strings.Contains(err.Error(), "uat takes its versions from dev") {
		t.Errorf("the one the other depends on: %v", err)
	}
	one, err := withoutEnvironment(two, "uat")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := withoutEnvironment(two, "prd"); err == nil {
		t.Error("one that is not there was taken out")
	}
	none, err := withoutEnvironment(one, "dev")
	if _, _, all, _ := elements(none, "environments"); err != nil || len(all) != 0 || len(project.Check(none)) != 0 {
		t.Errorf("the last one: %v\n%s", err, none)
	}
}

func TestAnEnvironmentLeavesTheFileWithWhatPublishesIt(t *testing.T) {
	h := initializer(t)
	environmentOut(t, h, "uat")
	publish := automation.PublishPath("dev")
	h.vendor.Written["operator/padaria"][publish] = "name: Publish dev\n"
	h.writer.Written["operator/padaria"][publish] = "name: Publish dev\n"
	code, body := h.send("POST", TasksPath+"/plan", environmentBody(environmentOutKind, "dev", ""))
	if code != 200 || !strings.Contains(body, "Take the environment dev out of the project file") || !strings.Contains(body, publish) ||
		!strings.Contains(body, "Nothing changes in the cloud yet") || strings.Contains(body, mergePublishes) {
		t.Fatalf("%d %s", code, body)
	}
	h.raiseForTask()
	wrote := len(h.cloud.Writes)
	done := h.startNew(environmentBody(environmentOutKind, "dev", ""))
	if done.State != "done" || done.Name != "Take dev out of the project file" {
		t.Fatalf("%+v", done)
	}
	branch := h.writer.Branches["operator/padaria"][environmentOutBranch+"dev-"+done.ID]
	if _, has := branch[publish]; has || len(asInFile([]byte(branch[repository.ProjectFilePath]), "dev").Services) == 0 ||
		asInFile([]byte(branch[repository.ProjectFilePath]), "dev").There || branch[automation.TestsPath] == "" {
		t.Errorf("the branch: %v", branch)
	}
	if len(h.cloud.Writes) != wrote || h.door.Wrote() != 0 {
		t.Error("something was done in the cloud")
	}
}

func TestAnEnvironmentLeavesTheCloudWhole(t *testing.T) {
	h := withAcme(t)
	environmentOut(t, h, "dev")
	got := stands(t, h, "dev")
	want := `{"box":"` + padariaBox + `","services":4,"jobs":1,"stands":true,"list":true,"guests":1,` +
		`"tenants":[{"name":"acme","stands":true,"list":true,"guests":1},{"name":"bistro","stands":true,"list":true,"guests":0}],"others":[],"database":"","uses":false,"stopped":false}`
	if string(got.Has) != want || len(got.Way) != 0 || !strings.Contains(got.Link, padariaBox) {
		t.Fatalf("%s\n%+v", got.Has, got)
	}
	code, body := h.send("POST", TasksPath+"/plan", environmentBody(removeEnvironmentKind, "dev", want))
	var plan struct {
		Name, Cost, Environment string
		Before                  []struct{ What, Where, Back string }
		Stays                   []struct{ What, Where, Until string }
	}
	if code != 200 || json.Unmarshal([]byte(body), &plan) != nil || plan.Cost != "No cost" || len(plan.Before) != 5 || len(plan.Stays) != 1 || plan.Environment != "dev" {
		t.Fatalf("plan: %d %s", code, body)
	}
	if plan.Before[0].What != "Address padaria-dev, under the console's domain, and its guest list (1 guest)" ||
		plan.Before[0].Back != "No. Made again with a new environment, with nobody on the list" ||
		plan.Before[1].What != "Address acme-padaria-dev, of the tenant acme, and its guest list (1 guest)" ||
		plan.Before[2].What != "Address bistro-padaria-dev, of the tenant bistro, and its guest list (nobody on it)" ||
		plan.Before[3].What != "Box "+padariaBox+", with everything in it: 4 services and 1 job" ||
		plan.Before[3].Back != "Until 31 January 2026, at Google. Files may go sooner" ||
		plan.Before[4].What != "The folder padaria, if nothing else is in it" ||
		plan.Stays[0].What != "The code, in operator/padaria" || plan.Stays[0].Until != "Always" {
		t.Errorf("plan: %+v", plan)
	}
	wrote := len(h.cloud.Writes)
	done := h.startTask(environmentBody(removeEnvironmentKind, "dev", want))
	if done.State != "done" || done.Name != "Remove dev" {
		t.Fatalf("the task: %+v", done)
	}
	h.door.See(func() {
		if len(h.door.Domains)+len(h.door.Apps)+len(h.door.Policies)+len(h.door.Scripts) != 0 {
			t.Errorf("the door: %v %v %v %v", h.door.Domains, h.door.Apps, h.door.Policies, h.door.Scripts)
		}
	})
	writes := h.cloud.Writes[wrote:]
	if len(writes) != 2 || writes[0] != "DELETE "+crmPath+"projects/"+padariaBox || !strings.HasPrefix(writes[1], "DELETE "+crmPath+"folders/") {
		t.Errorf("wrote %v", writes)
	}
	if raw := h.own.Raw(); strings.Contains(raw, "bia@") || strings.Contains(raw, "ana@") {
		t.Error("the notebook has a guest")
	}
	if got := stands(t, h, "dev"); !strings.Contains(string(got.Has), `"box":"","services":0,"jobs":0,"stands":false,"list":false`) {
		t.Errorf("left: %s", got.Has)
	}
}

func TestWhatIsInTheWayOfRemovingAnEnvironment(t *testing.T) {
	h := initializer(t)
	if done := h.startTask(initializeWithDoor); done.State != "done" {
		t.Fatalf("the environment: %+v", done)
	}
	environmentOut(t, h, "dev")
	clean := stands(t, h, "dev")
	if len(clean.Way) != 0 {
		t.Fatalf("%+v", clean.Way)
	}
	bucket := "/storage.googleapis.com/storage/v1/b/old-photos"
	h.cloud.Put(bucket, map[string]any{"name": "old-photos", "id": "old-photos", "location": "US-CENTRAL1"})
	h.cloud.Put("/compute.googleapis.com/compute/v1/projects/"+padariaBox+"/global/networks/default", map[string]any{"name": "default", "id": "1"})
	// Another environment of the project runs an image kept in this box.
	other := "aleogr-uat-padaria-b5e3"
	h.cloud.Put(crmPath+"projects/"+other, map[string]any{"projectId": other, "name": "projects/8", "state": "ACTIVE",
		"labels": map[string]any{"aleogr-managed": "true", "aleogr-project": "padaria", "aleogr-environment": "uat"}})
	h.cloud.Put("/run.googleapis.com/v2/projects/"+other+"/locations/us-central1/services/padaria-web", map[string]any{
		"name": "projects/" + other + "/locations/us-central1/services/padaria-web", "labels": map[string]any{"aleogr-managed": "true", "aleogr-project": "padaria", "aleogr-environment": "uat", "aleogr-component": "web"},
		"template": map[string]any{"containers": []any{map[string]any{"image": "us-central1-docker.pkg.dev/" + padariaBox + "/padaria/web@sha256:aa"}}}})
	got := stands(t, h, "dev")
	if len(got.Way) != 2 || !got.Network {
		t.Fatalf("%+v", got)
	}
	at := slices.IndexFunc(got.Way, func(w struct{ What, Why, Do, Link, Environment string }) bool { return w.Environment == "uat" })
	if at < 0 || got.Way[at].What != "Environment uat" || got.Way[at].Why != "It runs versions kept in the box of dev" {
		t.Errorf("%+v", got.Way)
	}
	if w := got.Way[1-at]; !strings.Contains(w.What, "old-photos, in the box of dev") || w.Why != "The console did not make it, so it does not remove it" || w.Link == "" {
		t.Errorf("%+v", w)
	}
	door, cloud := h.door.Wrote(), len(h.cloud.Writes)
	stopped := h.startTask(environmentBody(removeEnvironmentKind, "dev", string(got.Has)))
	if stopped.State != "stopped" || !strings.Contains(said(t, stopped), "old-photos") || !strings.Contains(said(t, stopped), "nothing was removed") ||
		h.door.Wrote() != door || len(h.cloud.Writes) != cloud {
		t.Errorf("%+v", stopped)
	}
}

func TestAnEnvironmentIsNotRemovedWhenSomethingIsNotAsShown(t *testing.T) {
	h := initializer(t)
	if done := h.startTask(initializeWithDoor); done.State != "done" {
		t.Fatalf("the environment: %+v", done)
	}
	has := string(stands(t, h, "dev").Has)
	try := func(body, why string) {
		t.Helper()
		door, cloud := h.door.Wrote(), len(h.cloud.Writes)
		stopped := h.startTask(body)
		if stopped.State != "stopped" || !strings.Contains(said(t, stopped), why) || !strings.Contains(said(t, stopped), "nothing was removed") {
			t.Fatalf("%+v", stopped)
		}
		if h.door.Wrote() != door || len(h.cloud.Writes) != cloud {
			t.Error("something was changed")
		}
		h.giveUp(stopped.ID)
	}
	body := environmentBody(removeEnvironmentKind, "dev", has)
	try(body, "is still in the project file")
	environmentOut(t, h, "dev")
	try(strings.Replace(body, `"guests":0`, `"guests":3`, 1), "no longer the same as it was shown")
	for _, bad := range []string{
		environmentBody(removeEnvironmentKind, "a-b", has), environmentBody(removeEnvironmentKind, "dev", ""), environmentBody(removeEnvironmentKind, "uat", has),
		strings.Replace(body, padariaBox, "someone-elses", 1), strings.Replace(body, `"services":4`, `"services":-1`, 1),
		strings.Replace(body, `"tenants":[]`, `"tenants":[{"name":"../x"}]`, 1),
		environmentBody(removeEnvironmentKind, "dev", `{"box":"","tenants":[],"others":[]}`),
	} {
		if code, answer := h.send("POST", TasksPath+"/plan", bad); code != 400 {
			t.Errorf("accepted %s: %s", bad, answer)
		}
	}
	// A part that cannot be read hides what may be there.
	h.cloud.Denied["/storage.googleapis.com/"] = true
	code, answer, _ := h.call("GET", EnvironmentLeftPath+"?project=padaria&environment=dev")
	if code != 424 || !strings.Contains(answer, "could not be read") {
		t.Errorf("%d %s", code, answer)
	}
}

// The box goes last: stopped in the middle, the page still finds it.
func TestTheRemovalOfAnEnvironmentThatStoppedIsFinished(t *testing.T) {
	h := withAcme(t)
	environmentOut(t, h, "dev")
	h.cloud.Refuse["DELETE "+crmPath+"projects/"+padariaBox] = 403
	stopped := h.startTask(environmentBody(removeEnvironmentKind, "dev", string(stands(t, h, "dev").Has)))
	if stopped.State != "stopped" {
		t.Fatalf("%+v", stopped)
	}
	h.giveUp(stopped.ID)
	delete(h.cloud.Refuse, "DELETE "+crmPath+"projects/"+padariaBox)
	has := string(stands(t, h, "dev").Has)
	if !strings.Contains(has, `"stands":false,"list":false,"guests":0,"tenants":[]`) || !strings.Contains(has, padariaBox) {
		t.Fatalf("has %s", has)
	}
	if done := h.startTask(environmentBody(removeEnvironmentKind, "dev", has)); done.State != "done" {
		t.Fatalf("%+v", done)
	}
}

// The search of the vendor goes on finding the box for a while after it was
// marked, and nothing inside it can be read any more.
func TestARemovedBoxThatIsStillFoundIsWaitedFor(t *testing.T) {
	h := withAcme(t)
	environmentOut(t, h, "dev")
	h.cloud.Late = 3
	has := string(stands(t, h, "dev").Has)
	if done := h.startTask(environmentBody(removeEnvironmentKind, "dev", has)); done.State != "done" {
		t.Fatalf("%+v", done)
	}
}

// A folder with something else in it stays, and the task says so.
func TestTheFolderThatStaysIsSaid(t *testing.T) {
	h := withAcme(t)
	environmentOut(t, h, "dev")
	h.cloud.Put(crmPath+"projects/by-hand", map[string]any{"projectId": "by-hand", "state": "ACTIVE", "parent": h.cloud.Made(crmPath + "projects/" + padariaBox)["parent"]})
	done := h.startTask(environmentBody(removeEnvironmentKind, "dev", string(stands(t, h, "dev").Has)))
	if done.State != "done" {
		t.Fatalf("%+v", done)
	}
	for _, s := range done.Steps {
		if strings.HasPrefix(s.Name, "Remove the folder") {
			if len(s.Made) != 1 || s.Made[0].Name != "It stays: something else is in it" {
				t.Errorf("%+v", s)
			}
			return
		}
	}
	t.Error("no step of the folder")
}

func TestAProjectLeavesItsRepositoryLast(t *testing.T) {
	h := initializer(t)
	if done := h.startTask(initializeWithDoor); done.State != "done" {
		t.Fatalf("the environment: %+v", done)
	}
	body := `{"kind":"` + projectOutKind + `","input":{"owner":"operator","name":"padaria","project":"padaria"}}`
	try := func(why string) {
		t.Helper()
		h.raiseForTask()
		stopped := h.startNew(body)
		if stopped.State != "stopped" || !strings.Contains(said(t, stopped), why) || len(h.writer.Branches["operator/padaria"]) != 0 {
			t.Fatalf("%+v", stopped)
		}
		h.giveUp(stopped.ID)
	}
	try("still has the environment dev")
	environmentOut(t, h, "dev")
	try("dev is still in the cloud")
	if done := h.startTask(environmentBody(removeEnvironmentKind, "dev", string(stands(t, h, "dev").Has))); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	left := automation.PublishPath("dev")
	for _, v := range []*githubtest.Vendor{h.vendor, h.writer} {
		v.Written["operator/padaria"][left] = "# Written by the console. Do not edit: x\nname: Publish dev\n"
		v.Written["operator/padaria"][".github/workflows/publish-mine.yml"] = "name: Mine\n"
	}
	code, answer := h.send("POST", TasksPath+"/plan", body)
	if code != 200 || !strings.Contains(answer, "Take the project file") || !strings.Contains(answer, "The repository stays") || strings.Contains(answer, mergePublishes) {
		t.Fatalf("%d %s", code, answer)
	}
	h.raiseForTask()
	done := h.startNew(body)
	if done.State != "done" || done.Name != "Take padaria out of its repository" {
		t.Fatalf("%+v", done)
	}
	branch := h.writer.Branches["operator/padaria"][projectOutBranch+"-"+done.ID]
	for _, path := range []string{repository.ProjectFilePath, automation.TestsPath, left} {
		if _, has := branch[path]; has {
			t.Errorf("%s stays", path)
		}
	}
	if branch["api/Dockerfile"] == "" || branch[automation.ContainerPath] == "" || branch[".github/workflows/publish-mine.yml"] == "" {
		t.Errorf("more went: %v", slices.Sorted(maps.Keys(branch)))
	}
}

func TestTheCleanAliasLeavesWithItsEnvironment(t *testing.T) {
	h := withAcme(t)
	if err := h.vendors.Door.EnsureAlias(t.Context(), "aleogr-dev-padaria"); err != nil {
		t.Fatal(err)
	}
	environmentOut(t, h, "dev")
	got := stands(t, h, "dev")
	if !strings.Contains(string(got.Has), `"alias":true`) || len(got.Way) != 0 {
		t.Fatalf("%s %+v", got.Has, got.Way)
	}
	code, body := h.send("POST", TasksPath+"/plan", environmentBody(removeEnvironmentKind, "dev", string(got.Has)))
	if code != 200 || !strings.Contains(body, "Address padaria, the clean alias") {
		t.Fatalf("%d %s", code, body)
	}
	if done := h.startTask(environmentBody(removeEnvironmentKind, "dev", string(got.Has))); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	h.door.See(func() {
		if len(h.door.Domains)+len(h.door.Apps)+len(h.door.Scripts) != 0 {
			t.Errorf("left: %v %v", h.door.Domains, h.door.Apps)
		}
	})
}
