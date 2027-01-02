package server

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	devDatabase = "padaria_dev_a4d2"
	sharedCRM   = crmPath + "projects/" + sharedBox
	sharedNet   = "/compute.googleapis.com/compute/v1/projects/" + sharedBox
	sharedCopy  = "/storage.googleapis.com/storage/v1/b/" + sharedBox + "-backups/o"
)

// withDevOut is a dev that uses the shared database and already left the
// project file.
func withDevOut(t *testing.T) *hosted {
	t.Helper()
	h := withDatabase(t)
	h.elsewhere(1)
	if done := h.startTask(databaseBody); done.State != "done" {
		t.Fatalf("the environment: %+v", done)
	}
	environmentOut(t, h, "dev")
	return h
}

func turnedOff(h *hosted, off bool) {
	policy := "ALWAYS"
	if off {
		policy = "NEVER"
	}
	h.cloud.Made(sharedSQL)["settings"].(map[string]any)["activationPolicy"] = policy
}

func policyOn(h *hosted) any {
	return h.cloud.Made(sharedSQL)["settings"].(map[string]any)["activationPolicy"]
}

func text(v any) string { raw, _ := json.Marshal(v); return string(raw) }

// at is where one call is in the order the calls were made; -1: never.
func at(writes []string, call string) int {
	return slices.IndexFunc(writes, func(w string) bool { return strings.HasPrefix(w, call) })
}

func TestAnEnvironmentLeavesWithItsDatabase(t *testing.T) {
	h := withDevOut(t)
	// Another environment of the project, whose registry dev may read.
	const other = "aleogr-uat-padaria-b5e3"
	registry := "/artifactregistry.googleapis.com/v1/projects/" + other + "/locations/us-central1/repositories"
	marks := map[string]any{"aleogr-managed": "true", "aleogr-project": "padaria", "aleogr-environment": "uat"}
	h.cloud.Put(crmPath+"projects/"+other, map[string]any{"projectId": other, "name": "projects/99", "state": "ACTIVE", "parent": "folders/1", "labels": marks})
	h.cloud.Put(registry+"/padaria", map[string]any{"name": "projects/" + other + "/locations/us-central1/repositories/padaria", "format": "DOCKER", "labels": marks})
	number := strings.TrimPrefix(h.cloud.Made(crmPath + "projects/" + padariaBox)["name"].(string), "projects/")
	h.cloud.Put(registry+"/padaria:policy", map[string]any{"bindings": []any{map[string]any{"role": "roles/artifactregistry.reader",
		"members": []any{"serviceAccount:service-" + number + "@serverless-robot-prod.iam.gserviceaccount.com", "user:someone"}}}})

	got := stands(t, h, "dev")
	if len(got.Way) != 0 || !strings.Contains(string(got.Has), `"database":"`+devDatabase+`","uses":true,"stopped":false`) {
		t.Fatalf("%s %+v", got.Has, got.Way)
	}
	body := environmentBody(removeEnvironmentKind, "dev", string(got.Has))
	code, answer := h.send("POST", TasksPath+"/plan", body)
	for _, want := range []string{"Database " + devDatabase + " and its users", "From the last copy, until 31 January 2026",
		"The last copy of the database, made at the start of this task", `"cost":"No cost"`} {
		if code != 200 || !strings.Contains(answer, want) {
			t.Errorf("no %q in %d %s", want, code, answer)
		}
	}
	h.cloud.Busy["database"], h.cloud.Busy["network"] = 1, 1
	wrote := len(h.cloud.Writes)
	done := h.startTask(body)
	if done.State != "done" {
		t.Fatalf("%+v", done)
	}
	copies := text(h.cloud.Made(sharedCopy))
	if !strings.Contains(copies, `"`+devDatabase+`/`) || !strings.Contains(copies, `.sql.gz"`) {
		t.Errorf("the copies: %s", copies)
	}
	writes := h.cloud.Writes[wrote:]
	order := []string{"POST " + sharedSQL + "/export", "DELETE /run.", "DELETE " + sharedSQL + "/databases/" + devDatabase, "DELETE " + sharedSQL + "/users",
		"POST " + sharedNet + "/disableXpnResource", "DELETE " + crmPath + "projects/" + padariaBox}
	for i, call := range order {
		if at(writes, call) < 0 || (i > 0 && at(writes, call) < at(writes, order[i-1])) {
			t.Errorf("%s is out of its place in\n%s", call, strings.Join(writes, "\n"))
		}
	}
	if h.cloud.Made(sharedSQL+"/databases/"+devDatabase) != nil || policyOn(h) != "ALWAYS" {
		t.Error("the database is still there, or the instance was turned off")
	}
	for _, left := range []any{h.cloud.Made(sharedCRM + ":policy"), h.cloud.Made(sharedNet + "/getXpnResources"),
		h.cloud.Made(sharedNet + "/regions/us-central1/subnetworks/aleogr-shared:policy")} {
		if s := text(left); strings.Contains(s, padariaBox) || strings.Contains(s, "service-"+number+"@") {
			t.Errorf("something of dev is left: %s", s)
		}
	}
	if s := text(h.cloud.Made(registry + "/padaria:policy")); strings.Contains(s, "service-"+number+"@") || !strings.Contains(s, "user:someone") {
		t.Errorf("the registry of uat: %s", s)
	}
}

func TestTheInstanceIsTurnedOnForTheCopyAndStoppedAgain(t *testing.T) {
	h := withDevOut(t)
	turnedOff(h, true)
	got := stands(t, h, "dev")
	if len(got.Way) != 0 || !strings.Contains(string(got.Has), `"database":"`+devDatabase+`","uses":true,"stopped":true`) {
		t.Fatalf("%s %+v", got.Has, got.Way)
	}
	body := environmentBody(removeEnvironmentKind, "dev", string(got.Has))
	code, answer := h.send("POST", TasksPath+"/plan", body)
	if code != 200 || !strings.Contains(answer, `"cost":"About US$0.01"`) || !strings.Contains(answer, "It is stopped again when the task ends") {
		t.Errorf("%d %s", code, answer)
	}
	h.cloud.Busy["waking"] = 2
	if done := h.startTask(body); done.State != "done" || h.cloud.Busy["waking"] != 0 {
		t.Fatalf("%+v", done)
	}
	if policyOn(h) != "NEVER" || h.cloud.Made(sharedSQL+"/databases/"+devDatabase) != nil || !strings.Contains(text(h.cloud.Made(sharedCopy)), devDatabase) {
		t.Errorf("the instance is %v", policyOn(h))
	}
	// Turned on since the page was read: the cost shown is not the one.
	h = withDevOut(t)
	turnedOff(h, true)
	body = environmentBody(removeEnvironmentKind, "dev", string(stands(t, h, "dev").Has))
	turnedOff(h, false)
	if stopped := h.startTask(body); stopped.State != "stopped" || !strings.Contains(said(t, stopped), "no longer the same") {
		t.Errorf("%+v", stopped)
	}
}

func TestWithoutACopyNothingIsErased(t *testing.T) {
	h := withDevOut(t)
	h.cloud.Busy["copy"] = 1
	door, wrote := h.door.Wrote(), len(h.cloud.Writes)
	stopped := h.startTask(environmentBody(removeEnvironmentKind, "dev", string(stands(t, h, "dev").Has)))
	if stopped.State != "stopped" || !strings.Contains(said(t, stopped), "the bucket said no") || h.door.Wrote() != door {
		t.Fatalf("%+v", stopped)
	}
	for _, w := range h.cloud.Writes[wrote:] {
		if strings.HasPrefix(w, "DELETE ") {
			t.Errorf("erased: %s", w)
		}
	}
	if h.cloud.Made(sharedSQL+"/databases/"+devDatabase) == nil {
		t.Error("the database is gone")
	}
}

func TestACopyThatIsOldDoesNotServe(t *testing.T) {
	h := withDevOut(t)
	h.cloud.Refuse["DELETE "+sharedSQL+"/databases/"+devDatabase] = 403
	stopped := h.startTask(environmentBody(removeEnvironmentKind, "dev", string(stands(t, h, "dev").Has)))
	if stopped.State != "stopped" {
		t.Fatalf("%+v", stopped)
	}
	delete(h.cloud.Refuse, "DELETE "+sharedSQL+"/databases/"+devDatabase)
	h.now = h.now.Add(25 * time.Hour)
	h.enter()
	h.connect()
	h.connectCloud()
	h.raiseForTask()
	h.call("GET", gcpRaisePath)
	again := h.continued(stopped.ID, "")
	if again.State != "stopped" || !strings.Contains(said(t, again), "more than a day old") || h.cloud.Made(sharedSQL+"/databases/"+devDatabase) == nil {
		t.Fatalf("%+v", again)
	}
	// Given up, the page finds what is left and a new task ends it.
	h.giveUp(stopped.ID)
	if done := h.startTask(environmentBody(removeEnvironmentKind, "dev", string(stands(t, h, "dev").Has))); done.State != "done" {
		t.Fatalf("%+v", done)
	}
}

func TestADatabaseNobodySeesIsNotLeftBehind(t *testing.T) {
	h := withDevOut(t)
	h.cloud.Forget(func(at string) bool { return strings.Contains(at, "/run.googleapis.com/") })
	turnedOff(h, true)
	body := environmentBody(removeEnvironmentKind, "dev", string(stands(t, h, "dev").Has))
	stopped := h.startTask(body)
	if stopped.State != "stopped" || !strings.Contains(said(t, stopped), "Turn it on") || !strings.Contains(said(t, stopped), "nothing was removed") {
		t.Fatalf("%+v", stopped)
	}
	h.giveUp(stopped.ID)
	// On, and with the database and its users gone: only the line of the
	// network is left, and it goes.
	turnedOff(h, false)
	h.cloud.Forget(func(at string) bool { return strings.Contains(at, "/databases/") || strings.Contains(at, "/users/") })
	got := stands(t, h, "dev")
	if !strings.Contains(string(got.Has), `"database":"","uses":false`) {
		t.Fatalf("%s", got.Has)
	}
	if done := h.startTask(environmentBody(removeEnvironmentKind, "dev", string(got.Has))); done.State != "done" || strings.Contains(text(h.cloud.Made(sharedNet+"/getXpnResources")), padariaBox) {
		t.Errorf("%+v", done)
	}
}

func TestWhatIsInsideTheInstanceHasToBeKnown(t *testing.T) {
	h := withDevOut(t)
	h.cloud.Denied[sharedSQL+"/databases"] = true
	code, answer, _ := h.call("GET", EnvironmentLeftPath+"?project=padaria&environment=dev")
	if code != 424 || !strings.Contains(answer, "shared instance") {
		t.Errorf("%d %s", code, answer)
	}
}

func TestADatabaseOfAnotherIsNotTakenForThisOne(t *testing.T) {
	h := newHosted(t)
	has := `{"box":"` + padariaBox + `","services":1,"jobs":0,"stands":false,"list":false,"guests":0,"tenants":[],"others":[],"database":"` + devDatabase + `","uses":true,"stopped":false}`
	for _, bad := range []string{strings.Replace(has, devDatabase, "loja_dev_a4d2", 1), strings.Replace(has, `"uses":true`, `"uses":false`, 1),
		strings.Replace(strings.Replace(has, devDatabase, "", 1), `"stopped":false`, `"stopped":true`, 1),
		strings.Replace(has, padariaBox, "", 1)} {
		if code, answer := h.send("POST", TasksPath+"/plan", environmentBody(removeEnvironmentKind, "dev", bad)); code != 400 {
			t.Errorf("accepted %s: %s", bad, answer)
		}
	}
}
