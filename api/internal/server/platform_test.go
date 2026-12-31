package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp/gcptest"
)

const (
	sharedBox    = "aleogr-shared-k7m2"
	crmPath      = "/cloudresourcemanager.googleapis.com/v3/"
	sharedSQL    = "/sqladmin.googleapis.com/v1/projects/" + sharedBox + "/instances/aleogr-shared-us-central1"
	platformBody = `{"kind":"shared platform","input":{"suffix":"k7m2","alert":80}}`
)

// cloudWriter is a console connected to a cloud that answers the calls
// that change something, with the access raised to write and the
// console's own box in an organization, paid by someone.
func cloudWriter(t *testing.T) *hosted {
	h := newHosted(t)
	h.cloud.CanWrite = true
	h.cloud.Put(crmPath+"projects/"+gcptest.BillingProject, map[string]any{"projectId": gcptest.BillingProject,
		"name": "projects/42", "parent": "organizations/1", "state": "ACTIVE"})
	h.cloud.Put("/cloudbilling.googleapis.com/v1/projects/"+gcptest.BillingProject+"/billingInfo",
		map[string]any{"billingAccountName": "billingAccounts/000000-AAAAAA-111111", "billingEnabled": true})
	h.connectCloud()
	if _, _, at := h.call("GET", gcpRaisePath); at != "/console/connections?gcp=raised" {
		t.Fatalf("after raising the browser is at %s", at)
	}
	return h
}

func (h *hosted) startTask(body string) madeTask {
	h.t.Helper()
	code, answer := h.send("POST", TasksPath, body)
	var m madeTask
	if code != http.StatusCreated || json.Unmarshal([]byte(answer), &m) != nil {
		h.t.Fatalf("starting: %d %s", code, answer)
	}
	h.run()
	code, answer, _ = h.call("GET", TasksPath+"/"+m.ID)
	if code != 200 || json.Unmarshal([]byte(answer), &m) != nil {
		h.t.Fatalf("the task: %d %s", code, answer)
	}
	return m
}

// giveUp gives up a stopped task, so that another can start in its place.
func (h *hosted) giveUp(id string) {
	h.t.Helper()
	if code, body := h.send("POST", TasksPath+"/"+id+"/giveup", ""); code != http.StatusOK {
		h.t.Fatalf("giving up: %d %s", code, body)
	}
}

func TestThePlanOfThePlatformShowsEachThingAndItsCost(t *testing.T) {
	h := newHosted(t)
	code, body := h.send("POST", TasksPath+"/plan", platformBody)
	var plan struct {
		Name   string
		Before []struct{ What, Where, Cost string }
		Cost   string
		Steps  []string
		Needs  []struct {
			Vendor string
			Write  bool
		}
	}
	if code != 200 || json.Unmarshal([]byte(body), &plan) != nil {
		t.Fatalf("plan: %d %s", code, body)
	}
	if plan.Name != "Create the shared platform" || len(plan.Before) != 7 || len(plan.Steps) != 11 {
		t.Fatalf("plan = %+v", plan)
	}
	if len(plan.Needs) != 1 || plan.Needs[0].Vendor != "gcp" || !plan.Needs[0].Write {
		t.Fatalf("needs = %+v", plan.Needs)
	}
	instance, disk := plan.Before[2], plan.Before[3]
	if !strings.Contains(instance.What, "no public address") || !strings.HasPrefix(instance.Cost, "US$7.67 a month while on") ||
		disk.Cost != "US$1.70 a month, always" || plan.Cost != "US$1.70 a month stopped, US$9.37 always on" {
		t.Fatalf("costs: %+v | %+v | %+v", instance, disk, plan.Cost)
	}
	if len(h.cloud.Writes) != 0 {
		t.Fatal("laying the task out touched the vendor")
	}
	for _, bad := range []string{`{"kind":"shared platform","input":{"suffix":"K7M2","alert":80}}`, `{"kind":"shared platform","input":{"suffix":"k7m2"}}`} {
		if code, _ := h.send("POST", TasksPath+"/plan", bad); code != http.StatusBadRequest {
			t.Fatalf("%s was accepted: %d", bad, code)
		}
	}
}

func TestThePlatformIsCreatedAndReadBack(t *testing.T) {
	h := cloudWriter(t)
	h.cloud.Slow = 1
	done := h.startTask(platformBody)
	if done.State != "done" || done.Project != "shared" {
		t.Fatalf("the task: %+v", done)
	}
	box := h.cloud.Made(crmPath + "projects/" + sharedBox)
	if box == nil || box["parent"] != "organizations/1" || box["displayName"] != "shared" {
		t.Fatalf("the box sits where the console's does: %v", box)
	}
	if paid := h.cloud.Made("/cloudbilling.googleapis.com/v1/projects/" + sharedBox + "/billingInfo"); paid["billingAccountName"] != "billingAccounts/000000-AAAAAA-111111" {
		t.Fatalf("who pays: %v", paid)
	}
	ip := h.cloud.Made(sharedSQL)["settings"].(map[string]any)["ipConfiguration"].(map[string]any)
	if ip["ipv4Enabled"] != false {
		t.Fatalf("the instance: %v", ip)
	}
	if !h.cloud.Hosts[sharedBox] {
		t.Fatal("the network is not shareable")
	}
	last := done.Steps[len(done.Steps)-1]
	if len(last.Made) != 1 || last.Made[0].Link != "/console/platform" {
		t.Fatalf("the last step: %+v", last)
	}

	// The reading shows it as the platform, everything managed.
	got := h.readCloud()
	if len(got.Projects) != 1 || got.Projects[0].Name != "shared" {
		t.Fatalf("read: %+v", got)
	}
	kinds := map[string]bool{}
	for _, res := range got.Projects[0].Environments[0].Shared {
		kinds[res.Kind] = true
	}
	for _, kind := range []string{cloud.DatabaseInstance, cloud.ScheduledJob, cloud.PrivateNetwork} {
		if !kinds[kind] {
			t.Errorf("the reading does not show the %s as managed: %v", kind, kinds)
		}
	}

	// A second platform is refused before anything is made.
	before := len(h.cloud.Writes)
	again := h.startTask(`{"kind":"shared platform","input":{"suffix":"zzzz","alert":80}}`)
	if again.State != "stopped" || !strings.Contains(again.Steps[0].Detail, "already exists") {
		t.Fatalf("a second platform: %+v", again)
	}
	if len(h.cloud.Writes) != before {
		t.Errorf("the refused task changed something: %v", h.cloud.Writes[before:])
	}
}

func TestThePlatformWaitsForThePermissionInABoxJustMade(t *testing.T) {
	// One refusal for each vendor service the steps after the box speak to.
	for name, denied := range map[string]string{
		"services": "/serviceusage.googleapis.com/v1/projects/" + sharedBox,
		"network":  "/compute.googleapis.com/compute/v1/projects/" + sharedBox + "/global/networks",
		"instance": sharedSQL,
		"shutdown": "/cloudscheduler.googleapis.com/v1/projects/" + sharedBox,
		"alert":    "/billingbudgets.googleapis.com/v1/",
		"bucket":   "/storage.googleapis.com/storage/v1/b/" + sharedBox + "-backups",
	} {
		t.Run(name, func(t *testing.T) {
			h := cloudWriter(t)
			h.cloud.Denied[denied] = true
			code, answer := h.send("POST", TasksPath, platformBody)
			var m madeTask
			if code != 201 || json.Unmarshal([]byte(answer), &m) != nil {
				t.Fatalf("starting: %d %s", code, answer)
			}
			for n := 0; n < 30; n++ {
				h.queue()
				h.now = h.now.Add(time.Minute)
			}
			if _, body, _ := h.call("GET", TasksPath+"/"+m.ID); !strings.Contains(body, `"state":"running"`) {
				t.Fatalf("while the permission is on its way: %s", body)
			}
			delete(h.cloud.Denied, denied)
			h.run()
			if _, body, _ := h.call("GET", TasksPath+"/"+m.ID); !strings.Contains(body, `"state":"done"`) {
				t.Fatalf("after it came: %s", body)
			}
		})
	}
}

func TestABucketNameTakenByAnotherCustomerStopsThePlatformInTheEnd(t *testing.T) {
	h := cloudWriter(t)
	h.cloud.Denied["/storage.googleapis.com/storage/v1/b/"+sharedBox+"-backups"] = true
	_, answer := h.send("POST", TasksPath, platformBody)
	var m madeTask
	if json.Unmarshal([]byte(answer), &m) != nil {
		t.Fatal(answer)
	}
	h.empty()
	_, body, _ := h.call("GET", TasksPath+"/"+m.ID)
	if !strings.Contains(body, `"state":"stopped"`) || !strings.Contains(body, "made outside the console") {
		t.Fatalf("the task: %s", body)
	}
}

func TestWithoutTheRoleNothingIsCreatedAndTheTaskSaysHow(t *testing.T) {
	h := cloudWriter(t)
	h.cloud.NoShare = true
	stopped := h.startTask(platformBody)
	if stopped.State != "stopped" || !strings.Contains(stopped.Steps[0].Detail, "Compute Shared VPC Admin") {
		t.Fatalf("the task: %+v", stopped)
	}
	if h.cloud.Made(crmPath+"projects/"+sharedBox) != nil {
		t.Fatal("the box was created without the role")
	}
	// With the role given, it is continued from where it stopped.
	h.cloud.NoShare = false
	if code, body := h.send("POST", TasksPath+"/"+stopped.ID+"/continue", ""); code != 200 {
		t.Fatalf("continue: %d %s", code, body)
	}
	h.run()
	if h.cloud.Made(sharedSQL) == nil {
		t.Fatal("after continuing the instance was not created")
	}
}

func TestTheInstanceIsStoppedAndTurnedOn(t *testing.T) {
	h := cloudWriter(t)
	if done := h.startTask(platformBody); done.State != "done" {
		t.Fatalf("creating: %+v", done)
	}
	policy := func() any { return h.cloud.Made(sharedSQL)["settings"].(map[string]any)["activationPolicy"] }
	if done := h.startTask(`{"kind":"shared instance","input":{"on":false}}`); done.State != "done" || done.Name != "Stop the shared instance" || policy() != "NEVER" {
		t.Fatalf("stopping: %+v, policy %v", done, policy())
	}
	code, body := h.send("POST", TasksPath+"/plan", `{"kind":"shared instance","input":{"on":true,"hours":5}}`)
	if code != 200 || !strings.Contains(body, "US$0.0105 an hour while it is on: about US$0.05 until it stops") {
		t.Fatalf("the plan of turning on: %d %s", code, body)
	}
	if done := h.startTask(`{"kind":"shared instance","input":{"on":true,"hours":5}}`); done.State != "done" || policy() != "ALWAYS" {
		t.Fatalf("turning on: %+v, policy %v", done, policy())
	}
}

func TestTurningWithoutAPlatformSaysSo(t *testing.T) {
	h := cloudWriter(t)
	stopped := h.startTask(`{"kind":"shared instance","input":{"on":true,"hours":1}}`)
	if stopped.State != "stopped" || !strings.Contains(stopped.Steps[0].Detail, "not created yet") || len(h.cloud.Writes) != 0 {
		t.Fatalf("the task: %+v, writes %v", stopped, h.cloud.Writes)
	}
}

func TestTheScreenLearnsBeforeStartingWhetherTheRoleIsMissing(t *testing.T) {
	h := cloudWriter(t)
	ready := func() string {
		code, body, _ := h.call("GET", PlatformReadyPath)
		var a struct {
			Share  string
			Exists bool
		}
		if code != 200 || json.Unmarshal([]byte(body), &a) != nil {
			t.Fatalf("ready: %d %s", code, body)
		}
		return a.Share + " " + map[bool]string{true: "exists", false: "none"}[a.Exists]
	}
	if got := ready(); got != "yes none" {
		t.Fatalf("with the role: %s", got)
	}
	h.cloud.NoShare = true
	if got := ready(); got != "no none" {
		t.Fatalf("without the role: %s", got)
	}
	h.cloud.Refuse["POST /cloudresourcemanager.googleapis.com/v3/organizations/1:testIamPermissions"] = http.StatusForbidden
	if got := ready(); got != "unknown none" {
		t.Fatalf("when the vendor does not say: %s", got)
	}
}

func TestTheNightlyCopyIsCreatedAndShownWithItsLastRun(t *testing.T) {
	h := cloudWriter(t)
	if done := h.startTask(platformBody); done.State != "done" {
		t.Fatalf("creating: %+v", done)
	}
	code, body := h.send("POST", TasksPath+"/plan", `{"kind":"nightly copy","input":{}}`)
	if code != 200 || !strings.Contains(body, "every day at 9:30 PM") || !strings.Contains(body, "at most 3 schedules") {
		t.Fatalf("the plan: %d %s", code, body)
	}
	done := h.startTask(`{"kind":"nightly copy","input":{}}`)
	if done.State != "done" || done.Name != "Create the nightly copy" {
		t.Fatalf("the task: %+v", done)
	}
	account := "aleogr-shared-copy@" + sharedBox + ".iam.gserviceaccount.com"
	flow := h.cloud.Made("/workflows.googleapis.com/v1/projects/" + sharedBox + "/locations/us-central1/workflows/aleogr-shared-copy")
	source, _ := flow["sourceContents"].(string)
	if flow["serviceAccount"] != account || !strings.Contains(source, `instance: "aleogr-shared-us-central1"`) ||
		!strings.Contains(source, `bucket: "`+sharedBox+`-backups"`) || !strings.Contains(source, `"America/Sao_Paulo"`) || strings.Contains(source, "{{") {
		t.Fatalf("the workflow: %v", flow)
	}
	role := h.cloud.Made("/iam.googleapis.com/v1/projects/" + sharedBox + "/roles/aleogrSharedCopy")
	if perms, _ := role["includedPermissions"].([]any); len(perms) != 3 {
		t.Fatalf("the account that copies can do more than copy: %v", role)
	}
	rules, _ := json.Marshal(h.cloud.Made("/storage.googleapis.com/storage/v1/b/" + sharedBox + "-backups/iam"))
	if !strings.Contains(string(rules), "roles/storage.objectCreator") || !strings.Contains(string(rules), "gcp-sa-cloud-sql") {
		t.Fatalf("who writes to the bucket: %s", rules)
	}
	job := h.cloud.Made("/cloudscheduler.googleapis.com/v1/projects/" + sharedBox + "/locations/us-central1/jobs/aleogr-shared-copy")
	target, _ := job["httpTarget"].(map[string]any)
	executions := "/v1/projects/" + sharedBox + "/locations/us-central1/workflows/aleogr-shared-copy/executions"
	if job["schedule"] != "30 21 * * *" || job["timeZone"] != "America/Sao_Paulo" || target["uri"] != "https://workflowexecutions.googleapis.com"+executions ||
		target["oauthToken"].(map[string]any)["serviceAccountEmail"] != account {
		t.Fatalf("the schedule: %v", job)
	}

	// Again: nothing is asked of the vendor a second time.
	before := len(h.cloud.Writes)
	if again := h.startTask(`{"kind":"nightly copy","input":{}}`); again.State != "done" {
		t.Fatalf("again: %+v", again)
	}
	for _, call := range h.cloud.Writes[before:] {
		if !strings.HasSuffix(call, ":getIamPolicy") {
			t.Errorf("the second time changed something: %s", call)
		}
	}

	// The reading tells the newest copy of each database in the bucket.
	bucket := func() cloud.Resource {
		for _, res := range h.readCloud().Projects[0].Environments[0].Shared {
			if res.Name == sharedBox+"-backups" {
				return res
			}
		}
		t.Fatal("the reading does not show the backup bucket")
		return cloud.Resource{}
	}
	if got, _ := json.Marshal(bucket().Fields["copies"]); string(got) != "[]" {
		t.Fatalf("before the first night: %s", got)
	}
	objects := "/storage.googleapis.com/storage/v1/b/" + sharedBox + "-backups/o"
	h.cloud.Data[objects] = map[string]any{"items": []any{
		map[string]any{"name": "padaria_dev_a4d2/2026-12-28-213004.sql.gz", "timeCreated": "2026-12-29T00:30:40Z", "size": "900"},
		map[string]any{"name": "padaria_dev_a4d2/2026-12-29-213003.sql.gz", "timeCreated": "2026-12-30T00:30:41Z", "size": "1200"},
		map[string]any{"name": "loja_dev_k7m2/2026-12-29-213010.sql.gz", "timeCreated": "2026-12-30T00:30:55Z", "size": "700"},
		map[string]any{"name": "a file at the top", "timeCreated": "2026-12-30T01:00:00Z", "size": "1"}}}
	want := `[{"at":"2026-12-30T00:30:55Z","database":"loja_dev_k7m2","size":"700"},{"at":"2026-12-30T00:30:41Z","database":"padaria_dev_a4d2","size":"1200"}]`
	if got, _ := json.Marshal(bucket().Fields["copies"]); string(got) != want {
		t.Fatalf("the newest copy of each database: %s", got)
	}
	h.cloud.Denied[objects] = true
	if res := bucket(); res.Fields["copiesUnread"] != "refused" || res.Fields["copies"] != nil {
		t.Fatalf("a bucket whose inside is refused: %v", res.Fields)
	}
}

func TestTheNightlyCopyWithoutAPlatformSaysSo(t *testing.T) {
	h := cloudWriter(t)
	if done := h.startTask(`{"kind":"nightly copy","input":{}}`); done.State != "stopped" || !strings.Contains(done.Steps[0].Detail, "not created yet") {
		t.Fatalf("with no platform: %+v", done)
	}
}
