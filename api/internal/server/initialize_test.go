package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"

	"github.com/aleogr/aleogr/api/internal/cloud/gcp/gcptest"
	"strings"
	"testing"
	"time"

	"github.com/aleogr/aleogr/api/internal/automation"
	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	doortest "github.com/aleogr/aleogr/api/internal/door/cloudflare/cloudflaretest"
)

const (
	padariaBox       = "aleogr-dev-padaria-a4d2"
	padariaPublisher = "aleogr-publisher@" + padariaBox + ".iam.gserviceaccount.com"
	padariaRun       = "/run.googleapis.com/v2/projects/" + padariaBox + "/locations/us-central1/services/"
	padariaStarter   = "aleogr-scheduler@" + padariaBox + ".iam.gserviceaccount.com"
	padariaSchedules = "/cloudscheduler.googleapis.com/v1/projects/" + padariaBox + "/locations/us-central1/jobs/"
	initializeBody   = `{"kind":"initialize environment","input":{"owner":"operator","name":"padaria","project":"padaria",` +
		`"environment":"dev","region":"us-central1","suffix":"a4d2","services":["web","api","worker"],"sites":["help"],"jobs":["cleanup"],"schedules":{"cleanup":"0 3 * * *"},"elsewhere":0}}`
)

// initializer is a console with the project padaria in its repository and
// a cloud that answers the calls that change something.
func initializer(t *testing.T) *hosted {
	h := cloudWriter(t)
	h.writer.Writes, h.writer.Mirror = true, h.vendor
	h.connect()
	h.raiseForTask()
	return initializerWith(t, h, func(file map[string]any) {
		// No database in the shared instance: the plain tests make none.
		for _, e := range file["environments"].([]any) {
			e.(map[string]any)["database"] = map[string]any{"instance": "own"}
		}
	})
}

func initializerWith(t *testing.T, h *hosted, change func(file map[string]any)) *hosted {
	if done := h.startNew(newProjectBody(t, "padaria", "padaria", change)); done.State != "done" {
		t.Fatalf("the wizard: %+v", done)
	}
	return h
}

func TestThePlanOfInitializeShowsEachThingAndNoCost(t *testing.T) {
	h := newHosted(t)
	code, body := h.send("POST", TasksPath+"/plan", initializeBody)
	var plan struct {
		Name, Project, Environment, Cost string
		Before                           []struct{ What, Where, Cost string }
		Steps                            []string
	}
	if code != 200 || json.Unmarshal([]byte(body), &plan) != nil {
		t.Fatalf("plan: %d %s", code, body)
	}
	if plan.Name != "Initialize" || plan.Project != "padaria" || plan.Environment != "dev" || plan.Cost != "No cost" {
		t.Fatalf("plan = %+v", plan)
	}
	// The folder, the box, the registry and one line per service, sorted;
	// then the static site and the job.
	if len(plan.Before) != 12 || !strings.HasPrefix(plan.Before[3].What, "Service padaria-api: closed") || len(plan.Steps) != 17 {
		t.Fatalf("plan = %+v", plan)
	}
	if !strings.HasPrefix(plan.Before[6].What, "Static site padaria-help: a small service") ||
		!strings.HasPrefix(plan.Before[7].What, "Job padaria-cleanup: a program that runs, ends and stops. It is made and not started") ||
		!strings.HasSuffix(plan.Before[7].What, "Its schedule starts it") || !strings.HasSuffix(plan.Before[11].What, "these services and jobs") ||
		plan.Before[8].What != "Schedule padaria-cleanup: starts the job by itself at 0 3 * * *, in UTC" ||
		!strings.HasPrefix(plan.Before[9].What, "Account aleogr-scheduler: what the schedules act as") {
		t.Errorf("the site, the job and the publisher: %+v", plan.Before[6:])
	}
	if !slices.Contains(plan.Steps, "Create the static site padaria-help, closed") || !slices.Contains(plan.Steps, "Create the job padaria-cleanup, not started") {
		t.Errorf("steps = %v", plan.Steps)
	}
	for _, line := range plan.Before {
		if line.Cost != "" {
			t.Errorf("a line with a cost: %+v", line)
		}
	}
	if len(h.cloud.Writes) != 0 {
		t.Fatal("laying the task out touched the vendor")
	}
	for _, bad := range []string{
		strings.Replace(initializeBody, `"a4d2"`, `"A4D2"`, 1),
		strings.Replace(initializeBody, `"dev"`, `"dev-2"`, 1),
		strings.Replace(initializeBody, `"us-central1"`, `"us central"`, 1),
		strings.Replace(initializeBody, `"worker"`, `"api"`, 1),
		// A name is of one program alone.
		strings.Replace(initializeBody, `"help"`, `"web"`, 1),
		strings.Replace(initializeBody, `"cleanup"`, `"help"`, 1),
	} {
		if code, body := h.send("POST", TasksPath+"/plan", bad); code == 200 {
			t.Errorf("accepted %s: %s", bad, body)
		}
	}
}

// An environment that receives by promotion gets nothing that lets the
// automation of the project in: the repository never publishes there.
func TestAPromotedEnvironmentLetsNoAutomationIn(t *testing.T) {
	h := newHosted(t)
	body := strings.Replace(initializeBody, `"input":{`, `"input":{"from":"dev",`, 1)
	if body == initializeBody {
		t.Fatal("the input was not found")
	}
	var plain, promoted struct {
		Before []struct{ What string }
		Steps  []string
	}
	for body, into := range map[string]any{initializeBody: &plain, body: &promoted} {
		if code, answer := h.send("POST", TasksPath+"/plan", body); code != 200 || json.Unmarshal([]byte(answer), into) != nil {
			t.Fatalf("plan: %d %s", code, answer)
		}
	}
	if len(promoted.Before) != len(plain.Before)-3 || len(promoted.Steps) != len(plain.Steps)-3 {
		t.Fatalf("before %d of %d, steps %d of %d", len(promoted.Before), len(plain.Before), len(promoted.Steps), len(plain.Steps))
	}
	for _, line := range promoted.Before {
		if strings.Contains(line.What, "Trust in GitHub") || strings.Contains(line.What, publisherName) || strings.Contains(line.What, "publishes") || strings.Contains(line.What, "registry") {
			t.Errorf("a line for the automation: %s", line.What)
		}
	}
	if !strings.HasSuffix(promoted.Before[2].What, "until a version is promoted from dev") {
		t.Errorf("the service: %s", promoted.Before[2].What)
	}
	for _, step := range promoted.Steps {
		if strings.Contains(step, "Let the repository") || strings.Contains(step, "registry") || strings.Contains(step, publisherName) {
			t.Errorf("a step for the automation: %s", step)
		}
	}
}

func TestAnEnvironmentIsInitializedAndReadBack(t *testing.T) {
	h := initializer(t)
	h.cloud.Slow = 1
	done := h.startTask(initializeBody)
	if done.State != "done" || done.Project != "padaria" {
		t.Fatalf("the task: %+v", done)
	}
	// The folder sits right under the organization, named after the project.
	var folder string
	for at, thing := range h.cloud.Things {
		if strings.HasPrefix(at, crmPath+"folders/") {
			if thing["parent"] != "organizations/1" || thing["displayName"] != "padaria" || folder != "" {
				t.Fatalf("the folder: %v", thing)
			}
			folder = thing["name"].(string)
		}
	}
	box := h.cloud.Made(crmPath + "projects/" + padariaBox)
	if folder == "" || box == nil || box["parent"] != folder {
		t.Fatalf("the box sits in the folder of the project: %v in %q", box, folder)
	}
	labels := box["labels"].(map[string]any)
	if labels[cloud.LabelManaged] != "true" || labels[cloud.LabelProject] != "padaria" || labels[cloud.LabelEnvironment] != "dev" {
		t.Fatalf("the labels of the box: %v", labels)
	}
	if paid := h.cloud.Made("/cloudbilling.googleapis.com/v1/projects/" + padariaBox + "/billingInfo"); paid["billingAccountName"] != "billingAccounts/000000-AAAAAA-111111" {
		t.Fatalf("who pays: %v", paid)
	}
	if h.cloud.Made("/artifactregistry.googleapis.com/v1/projects/" + padariaBox + "/locations/us-central1/repositories/padaria")["format"] != "DOCKER" {
		t.Fatal("the image registry was not made")
	}
	// The job: made with the vendor's sample, under its own identity, tried
	// once, and never started. The publisher may change its version.
	jobAt := strings.Replace(padariaRun, "/services/", "/jobs/", 1) + "padaria-cleanup"
	job := h.cloud.Made(jobAt)
	if job == nil {
		t.Fatal("the job was not made")
	}
	inner := job["template"].(map[string]any)["template"].(map[string]any)
	if inner["containers"].([]any)[0].(map[string]any)["image"] != gcp.PlaceholderJob || inner["maxRetries"] != float64(0) ||
		inner["serviceAccount"] != "padaria-cleanup@"+padariaBox+".iam.gserviceaccount.com" || job["labels"].(map[string]any)[cloud.LabelComponent] != "cleanup" {
		t.Errorf("the job: %v", job)
	}
	if policy := said(t, h.cloud.Made(jobAt+":policy")); policy != `{"bindings":[{"members":["serviceAccount:`+padariaStarter+`"],"role":"roles/run.invoker"},`+
		`{"members":["serviceAccount:`+padariaPublisher+`"],"role":"roles/run.developer"}],"etag":"e0"}` {
		t.Errorf("who may start and who may change the job: %s", policy)
	}
	// Its schedule: the vendor's scheduler is switched on, and one call at
	// the time of the file, in UTC, starts the job as an account that may
	// do nothing else. The mark names the component.
	if !h.cloud.Enabled[padariaBox+" cloudscheduler.googleapis.com"] {
		t.Error("the scheduler of the vendor was not switched on")
	}
	schedule := h.cloud.Made(padariaSchedules + "padaria-cleanup")
	if schedule == nil {
		t.Fatal("the schedule was not made")
	}
	target := schedule["httpTarget"].(map[string]any)
	if schedule["schedule"] != "0 3 * * *" || schedule["timeZone"] != "Etc/UTC" || schedule["description"] != "aleogr-managed project=padaria environment=dev component=cleanup" ||
		target["uri"] != "https://run.googleapis.com/v2/projects/"+padariaBox+"/locations/us-central1/jobs/padaria-cleanup:run" || target["httpMethod"] != "POST" ||
		said(t, target["oauthToken"]) != `{"scope":"https://www.googleapis.com/auth/cloud-platform","serviceAccountEmail":"`+padariaStarter+`"}` {
		t.Errorf("the schedule: %v", schedule)
	}
	if h.cloud.Made("/iam.googleapis.com/v1/projects/" + padariaBox + "/serviceAccounts/" + padariaStarter)["description"] != "aleogr-managed project=padaria environment=dev" {
		t.Error("the account of the schedules does not carry the mark")
	}
	if h.cloud.Made("/cloudresourcemanager.googleapis.com/v3/projects/"+padariaBox+":policy") != nil {
		t.Error("something was granted on the whole box")
	}
	for _, w := range h.cloud.Writes {
		if strings.HasSuffix(w, ":run") {
			t.Errorf("the job was started: %s", w)
		}
	}
	// A static site is a service like the others.
	for _, name := range []string{"web", "api", "worker", "help"} {
		service := h.cloud.Made(padariaRun + "padaria-" + name)
		if service == nil {
			t.Fatalf("the service %s was not made", name)
		}
		template := service["template"].(map[string]any)
		image := template["containers"].([]any)[0].(map[string]any)["image"]
		if image != gcp.Placeholder || template["serviceAccount"] != "padaria-"+name+"@"+padariaBox+".iam.gserviceaccount.com" {
			t.Errorf("the service %s: %v", name, template)
		}
		// Closed: nothing turns the check of who calls off, and nobody was let in.
		// The one line on it lets the publisher change its version, not call it.
		if policy := said(t, h.cloud.Made(padariaRun+"padaria-"+name+":policy")); service["invokerIamDisabled"] != nil ||
			policy != `{"bindings":[{"members":["serviceAccount:`+padariaPublisher+`"],"role":"roles/run.developer"}],"etag":"e0"}` {
			t.Errorf("the service %s is not closed: %v, %s", name, service, policy)
		}
		if service["labels"].(map[string]any)[cloud.LabelComponent] != name {
			t.Errorf("the labels of %s: %v", name, service["labels"])
		}
	}
	last := done.Steps[len(done.Steps)-1]
	if len(last.Made) != 1 || last.Made[0].Link != "/console/projects/padaria/dev" {
		t.Fatalf("the last step: %+v", last)
	}

	// A second environment of the project lands in the same folder.
	uat := strings.NewReplacer(`"dev"`, `"uat"`, `"a4d2"`, `"b5e3"`).Replace(initializeBody)
	if again := h.startTask(uat); again.State != "done" {
		t.Fatalf("the second environment: %+v", again)
	}
	folders := 0
	for at := range h.cloud.Things {
		if strings.HasPrefix(at, crmPath+"folders/") {
			folders++
		}
	}
	if second := h.cloud.Made(crmPath + "projects/aleogr-uat-padaria-b5e3"); folders != 1 || second == nil || second["parent"] != folder {
		t.Fatalf("%d folders; the second box: %v", folders, second)
	}

	// The same environment again, under another name, is refused before anything is made.
	before := len(h.cloud.Writes)
	twice := h.startTask(strings.Replace(initializeBody, `"a4d2"`, `"zzzz"`, 1))
	if twice.State != "stopped" || !strings.Contains(twice.Steps[1].Detail, "already in the cloud") {
		t.Fatalf("the same environment twice: %+v", twice)
	}
	if len(h.cloud.Writes) != before {
		t.Errorf("the refused task changed something: %v", h.cloud.Writes[before:])
	}
}

func said(t *testing.T, v any) string {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestTheRepositoryOfTheProjectIsLetInWithNoKey(t *testing.T) {
	h := initializer(t)
	if done := h.startTask(initializeBody); done.State != "done" {
		t.Fatalf("the task: %+v", done)
	}
	iam := "/iam.googleapis.com/v1/projects/" + padariaBox
	pool := h.cloud.Made(iam + "/locations/global/workloadIdentityPools/github")
	provider := h.cloud.Made(iam + "/locations/global/workloadIdentityPools/github/providers/repository")
	if pool == nil || provider == nil || !strings.HasPrefix(pool["description"].(string), "aleogr-managed project=padaria environment=dev") {
		t.Fatalf("the trust: %v, %v", pool, provider)
	}
	// Only this repository, by the numbers the vendor gives it, and only its main line.
	condition, _ := provider["attributeCondition"].(string)
	if !regexp.MustCompile(`^assertion\.repository_id == '\d+' && assertion\.repository_owner_id == '7' && assertion\.ref == 'refs/heads/main'$`).MatchString(condition) ||
		said(t, provider["oidc"]) != `{"issuerUri":"https://token.actions.githubusercontent.com"}` {
		t.Fatalf("who is let in: %v", provider)
	}
	repository := regexp.MustCompile(`\d+`).FindString(condition)
	accounts := iam + "/serviceAccounts/"
	if h.cloud.Made(accounts+padariaPublisher) == nil {
		t.Fatal("the publisher was not made")
	}
	for at, want := range map[string]string{
		accounts + padariaPublisher + ":policy": `"members":["principalSet://iam.googleapis.com/projects/700000/locations/global/workloadIdentityPools/github/attribute.repository_id/` +
			repository + `"],"role":"roles/iam.workloadIdentityUser"`,
		"/artifactregistry.googleapis.com/v1/projects/" + padariaBox + "/locations/us-central1/repositories/padaria:policy": `"members":["serviceAccount:` + padariaPublisher + `"],"role":"roles/artifactregistry.writer"`,
		accounts + "padaria-api@" + padariaBox + ".iam.gserviceaccount.com:policy":                                          `"members":["serviceAccount:` + padariaPublisher + `"],"role":"roles/iam.serviceAccountUser"`,
	} {
		if got := said(t, h.cloud.Made(at)); !strings.Contains(got, want) || strings.Count(got, `"role"`) != 1 {
			t.Errorf("%s = %s", at, got)
		}
	}
	// Nothing was given on the box itself.
	if policy := h.cloud.Made(crmPath + "projects/" + padariaBox + ":policy"); policy != nil {
		t.Errorf("the box: %v", policy)
	}
	for _, w := range h.cloud.Writes {
		if strings.Contains(w, "/keys") {
			t.Errorf("a key was asked for: %s", w)
		}
	}
}

func TestInitializeRunAgainCreatesOnlyWhatIsMissing(t *testing.T) {
	h := initializer(t)
	if done := h.startTask(initializeBody); done.State != "done" {
		t.Fatalf("the task: %+v", done)
	}
	// As the environment of before part C: no trust, no publisher.
	iam := "/iam.googleapis.com/v1/projects/" + padariaBox
	h.cloud.Forget(func(at string) bool {
		return strings.Contains(at, "/workloadIdentityPools/") || strings.Contains(at, padariaPublisher) || strings.HasSuffix(at, ":policy")
	})
	before := len(h.cloud.Writes)
	if done := h.startTask(initializeBody); done.State != "done" {
		t.Fatalf("the second time: %+v", done)
	}
	if h.cloud.Made(iam+"/locations/global/workloadIdentityPools/github/providers/repository") == nil || h.cloud.Made(iam+"/serviceAccounts/"+padariaPublisher) == nil {
		t.Fatal("what was missing was not made")
	}
	for _, w := range h.cloud.Writes[before:] {
		if strings.HasSuffix(w, "/projects") || strings.HasSuffix(w, "/folders") || strings.HasSuffix(w, "/repositories") || strings.HasSuffix(w, "/services") {
			t.Errorf("made again: %s", w)
		}
	}
	// A third time changes nothing at all.
	before = len(h.cloud.Writes)
	if done := h.startTask(initializeBody); done.State != "done" {
		t.Fatalf("the third time: %+v", done)
	}
	for _, w := range h.cloud.Writes[before:] {
		if !strings.HasSuffix(w, ":getIamPolicy") && !strings.HasSuffix(w, ":testIamPermissions") {
			t.Errorf("changed: %s", w)
		}
	}
}

func TestATrustThatLetsAnotherRepositoryInIsNotChanged(t *testing.T) {
	h := initializer(t)
	if done := h.startTask(initializeBody); done.State != "done" {
		t.Fatalf("the task: %+v", done)
	}
	at := "/iam.googleapis.com/v1/projects/" + padariaBox + "/locations/global/workloadIdentityPools/github/providers/repository"
	provider := h.cloud.Made(at)
	provider["attributeCondition"] = "assertion.repository_id == '1'"
	stopped := h.startTask(initializeBody)
	if stopped.State != "stopped" || !strings.Contains(said(t, stopped), "lets in another repository") {
		t.Fatalf("the task: %+v", stopped)
	}
	if h.cloud.Made(at)["attributeCondition"] != "assertion.repository_id == '1'" {
		t.Fatal("the trust was changed")
	}
}

func TestWithoutTheRoleNoFolderIsCreatedAndTheTaskSaysHow(t *testing.T) {
	h := initializer(t)
	h.cloud.NoFolders = true
	before := len(h.cloud.Writes)
	done := h.startTask(initializeBody)
	if done.State != "stopped" || !strings.Contains(done.Steps[1].Detail, `"Folder Creator"`) {
		t.Fatalf("the task: %+v", done)
	}
	for _, w := range h.cloud.Writes[before:] {
		if !strings.HasSuffix(w, ":testIamPermissions") {
			t.Errorf("something was changed: %s", w)
		}
	}
}

func TestAFolderWithABoxMadeOutsideStopsTheTask(t *testing.T) {
	h := initializer(t)
	h.cloud.Put(crmPath+"folders/77", map[string]any{"name": "folders/77", "displayName": "padaria", "parent": "organizations/1", "state": "ACTIVE"})
	h.cloud.Put(crmPath+"projects/someone-else", map[string]any{"projectId": "someone-else", "name": "projects/9", "parent": "folders/77", "state": "ACTIVE"})
	done := h.startTask(initializeBody)
	if done.State != "stopped" || !strings.Contains(done.Steps[1].Detail, "someone-else") {
		t.Fatalf("the task: %+v", done)
	}
	if h.cloud.Made(crmPath+"projects/"+padariaBox) != nil {
		t.Fatal("a box was made in a folder that is not the console's")
	}
}

func TestAProjectFileThatChangedStopsBeforeAnythingIsMade(t *testing.T) {
	h := initializer(t)
	before := len(h.cloud.Writes)
	done := h.startTask(strings.Replace(initializeBody, `,"worker"`, ``, 1))
	if done.State != "stopped" || !strings.Contains(done.Steps[0].Detail, "changed since this was shown") {
		t.Fatalf("the task: %+v", done)
	}
	if len(h.cloud.Writes) != before {
		t.Errorf("something was changed: %v", h.cloud.Writes[before:])
	}
}

func TestTheScreenLearnsBeforeStartingWhetherAFolderMayBeMade(t *testing.T) {
	h := cloudWriter(t)
	ready := func() string {
		code, body, _ := h.call("GET", InitializeReadyPath+"?project=padaria")
		var a struct{ Folder string }
		if code != 200 || json.Unmarshal([]byte(body), &a) != nil {
			t.Fatalf("ready: %d %s", code, body)
		}
		return a.Folder
	}
	if got := ready(); got != "yes" {
		t.Fatalf("with the role: %s", got)
	}
	h.cloud.NoFolders = true
	if got := ready(); got != "no" {
		t.Fatalf("without the role: %s", got)
	}
	// With the folder there, the role is not needed.
	h.cloud.Put(crmPath+"folders/77", map[string]any{"name": "folders/77", "displayName": "padaria", "parent": "organizations/1", "state": "ACTIVE"})
	if got := ready(); got != "yes" {
		t.Fatalf("with the folder there: %s", got)
	}
	// Only the question was asked, and not once the folder was there.
	if len(h.cloud.Writes) != 2 {
		t.Fatalf("calls: %v", h.cloud.Writes)
	}
	for _, w := range h.cloud.Writes {
		if !strings.HasSuffix(w, ":testIamPermissions") {
			t.Errorf("asking changed something: %s", w)
		}
	}
}

func TestAServiceOfTheVendorJustSwitchedOnIsWaitedFor(t *testing.T) {
	h := initializer(t)
	// The vendor says "not switched on" for the registry, as it does for a
	// while after switching it on.
	off := "/artifactregistry.googleapis.com/v1/projects/" + padariaBox
	h.cloud.Off[off] = true
	code, answer := h.send("POST", TasksPath, initializeBody)
	var m madeTask
	if code != http.StatusCreated || json.Unmarshal([]byte(answer), &m) != nil {
		t.Fatalf("starting: %d %s", code, answer)
	}
	for n := 0; n < 15; n++ {
		h.queue()
		h.now = h.now.Add(time.Minute)
	}
	code, answer, _ = h.call("GET", TasksPath+"/"+m.ID)
	if code != 200 || json.Unmarshal([]byte(answer), &m) != nil || m.State != "running" {
		t.Fatalf("while the vendor settles the task waits: %d %s", code, answer)
	}
	delete(h.cloud.Off, off)
	h.run()
	if done := h.finish(m.ID); done.State != "done" {
		t.Fatalf("once it answers the task ends: %+v", done)
	}
}

func TestAnInitializedEnvironmentGetsTheFileThatPublishesItProposed(t *testing.T) {
	h := initializer(t)
	// Before the environment is in the cloud, there is nothing to publish to.
	for _, p := range h.automation().Pieces {
		if p.Key == "publish" {
			t.Fatalf("a file that publishes with no environment in the cloud: %+v", p)
		}
	}
	if done := h.startTask(initializeBody); done.State != "done" {
		t.Fatalf("the task: %+v", done)
	}
	got := h.automation()
	path := automation.PublishPath("dev")
	last := got.Pieces[len(got.Pieces)-1]
	if !got.Cloud || last.Key != "publish" || last.Environment != "dev" || last.State != "missing" || !slices.Contains(got.Paths, path) {
		t.Fatalf("the automation: %+v", got)
	}
	code, body := h.send("POST", TasksPath+"/plan", automationBody(got.Paths...))
	if code != 200 || !strings.Contains(body, "Merged, it publishes") || !strings.Contains(body, `{"vendor":"gcp","write":false}`) {
		t.Fatalf("the plan: %d %s", code, body)
	}
	h.raiseForTask()
	done := h.startNew(automationBody(got.Paths...))
	if done.State != "done" {
		t.Fatalf("the proposal: %+v", done)
	}
	file := h.writer.Branches["operator/padaria"][automationBranch+done.ID][path]
	for _, want := range []string{
		"name: Publish dev", `branches: ["main"]`, "id-token: write",
		"uses: aleogr/aleogr/.github/workflows/project-publish.yml@" + automation.Commit,
		"service: padaria-api", "box: " + padariaBox, "registry: padaria",
		"provider: projects/7", "/locations/global/workloadIdentityPools/github/providers/repository",
		"account: " + padariaPublisher,
	} {
		if !strings.Contains(file, want) {
			t.Errorf("the file that publishes lacks %q:\n%s", want, file)
		}
	}
	pulls := h.writer.Pulls["operator/padaria"]
	if len(pulls) == 0 || !strings.Contains(pulls[len(pulls)-1].Body, "**Merging this publishes.**") {
		t.Fatalf("the pull request does not say that merging publishes: %+v", pulls)
	}
}

// With the address: what the project file says of how each service is
// reached at it.
var initializeWithDoor = strings.Replace(initializeBody, `"services":`, `"door":{"web":"main","api":"path","help":"path"},"services":`, 1)

const (
	padariaDoor    = "aleogr-door@" + padariaBox + ".iam.gserviceaccount.com"
	padariaAddress = "padaria-dev." + doortest.Domain
)

func TestThePlanOfInitializeShowsTheAddressWhenTheFileAsksForOne(t *testing.T) {
	h := newHosted(t)
	code, body := h.send("POST", TasksPath+"/plan", initializeWithDoor)
	var plan struct {
		Cost   string
		Before []struct{ What, Where string }
		Steps  []string
	}
	if code != 200 || json.Unmarshal([]byte(body), &plan) != nil {
		t.Fatalf("plan: %d %s", code, body)
	}
	if len(plan.Before) != 16 || len(plan.Steps) != 21 || plan.Cost != "No cost" {
		t.Fatalf("plan = %+v", plan)
	}
	if got := plan.Before[13]; got.Where != "Cloudflare" || !strings.Contains(got.What, "leads / to padaria-web, /api to padaria-api, /help to padaria-help") {
		t.Errorf("the door: %+v", got)
	}
	if !strings.HasPrefix(plan.Before[12].What, "Address padaria-dev,") || !strings.Contains(plan.Before[15].What, "aleogr-door") {
		t.Errorf("plan = %+v", plan.Before[12:])
	}
	if h.door.Wrote() != 0 || len(h.cloud.Writes) != 0 {
		t.Fatal("laying the task out touched a vendor")
	}
	for _, bad := range []string{
		strings.Replace(initializeWithDoor, `"api":"path"`, `"api":"main"`, 1),
		strings.Replace(initializeWithDoor, `"api":"path"`, `"api":"host"`, 1),
		strings.Replace(initializeWithDoor, `"api":"path"`, `"shop":"path"`, 1),
		strings.Replace(initializeWithDoor, `{"web":"main","api":"path","help":"path"}`, `{}`, 1),
		// A job has no address.
		strings.Replace(initializeWithDoor, `"help":"path"`, `"cleanup":"path"`, 1),
	} {
		if code, body := h.send("POST", TasksPath+"/plan", bad); code == 200 {
			t.Errorf("accepted %s: %s", bad, body)
		}
	}
}

func TestAnEnvironmentIsInitializedWithItsAddressClosed(t *testing.T) {
	h := initializer(t)
	done := h.startTask(initializeWithDoor)
	if done.State != "done" {
		t.Fatalf("the task: %+v", done)
	}
	iam := "/iam.googleapis.com/v1/projects/" + padariaBox
	provider := h.cloud.Made(iam + "/locations/global/workloadIdentityPools/door/providers/access")
	if provider == nil {
		t.Fatal("the trust in the guest list was not made")
	}
	// Only who the guest list of this address let in.
	if got := said(t, provider["oidc"]); got != `{"allowedAudiences":["aud-1"],"issuerUri":"https://`+doortest.Team+`"}` {
		t.Errorf("the trust lets in: %s", got)
	}
	if provider["attributeCondition"] != nil || !strings.HasPrefix(provider["description"].(string), "aleogr-managed") {
		t.Errorf("the trust: %v", provider)
	}
	if h.cloud.Made(iam+"/serviceAccounts/"+padariaDoor) == nil {
		t.Fatal("the account of the door was not made")
	}
	if policy := said(t, h.cloud.Made(iam+"/serviceAccounts/"+padariaDoor+":policy")); !strings.Contains(policy,
		`"members":["principalSet://iam.googleapis.com/projects/700000/locations/global/workloadIdentityPools/door/*"],"role":"roles/iam.workloadIdentityUser"`) {
		t.Errorf("who may act as the door: %s", policy)
	}
	// It may call the services the address leads to, and no other.
	for name, called := range map[string]bool{"web": true, "api": true, "help": true, "worker": false} {
		policy := said(t, h.cloud.Made(padariaRun+"padaria-"+name+":policy"))
		if strings.Contains(policy, `{"members":["serviceAccount:`+padariaDoor+`"],"role":"roles/run.invoker"}`) != called {
			t.Errorf("the service %s: %s", name, policy)
		}
		if strings.Contains(policy, "allUsers") || h.cloud.Made(padariaRun + "padaria-" + name)["invokerIamDisabled"] != nil {
			t.Errorf("the service %s was opened: %s", name, policy)
		}
	}
	h.door.See(func() {
		if len(h.door.Apps) != 1 || h.door.Apps[0]["domain"] != padariaAddress || h.door.Apps[0]["name"] != "aleogr-dev-padaria" {
			t.Fatalf("the guest list: %v", h.door.Apps)
		}
		if on, _ := h.door.Apps[0]["policies"].([]any); len(on) != 0 || len(h.door.Policies) != 0 {
			t.Errorf("the list was not born empty: %v", on)
		}
		script := h.door.Scripts["aleogr-dev-padaria"]
		if script == nil || script.Subdomain || h.door.Domains[padariaAddress] != "aleogr-dev-padaria" {
			t.Fatalf("the door: %+v, %v", script, h.door.Domains)
		}
		if script.Bindings["ROUTES"] != `{"`+padariaAddress+`":[{"path":"/","origin":"https://padaria-web-700000.example.run.app"},{"path":"/api","origin":"https://padaria-api-700000.example.run.app"},{"path":"/help","origin":"https://padaria-help-700000.example.run.app"}]}` {
			t.Errorf("where the door leads: %s", script.Bindings["ROUTES"])
		}
		if script.Bindings["PROVIDER"] != "//iam.googleapis.com/projects/700000/locations/global/workloadIdentityPools/door/providers/access" ||
			script.Bindings["ACCOUNT"] != padariaDoor {
			t.Errorf("who the door acts as: %v", script.Bindings)
		}
	})
	// Nothing of the guest list is kept in the notebook.
	if raw := said(t, done); strings.Contains(raw, "aud-1") || strings.Contains(raw, doortest.Team) {
		t.Errorf("the task keeps what the guest list signs for: %s", raw)
	}

	// Again: one more guest list is not made, the address is not asked again.
	wrote := h.door.Wrote()
	if again := h.startTask(initializeWithDoor); again.State != "done" {
		t.Fatalf("again: %+v", again)
	}
	h.door.See(func() {
		if len(h.door.Apps) != 1 {
			t.Errorf("guest lists = %d", len(h.door.Apps))
		}
		for _, call := range h.door.Calls[wrote:] {
			if strings.Contains(call, "/access/") || strings.HasSuffix(call, "/workers/domains") {
				t.Errorf("again wrote %s", call)
			}
		}
	})
}

func TestAnAddressTheFileNoLongerAsksForIsNotMade(t *testing.T) {
	h := initializer(t)
	other := strings.Replace(initializeWithDoor, `"web":"main","api":"path"`, `"web":"main"`, 1)
	failed := h.startTask(other)
	if failed.State != "stopped" || !strings.Contains(said(t, failed), "no longer leads to the same services") {
		t.Fatalf("the task: %+v", failed)
	}
	if h.door.Wrote() != 0 {
		t.Errorf("wrote at Cloudflare: %v", h.door.Calls)
	}
}

func TestAGuestListMadeOutsideStopsTheDoor(t *testing.T) {
	h := initializer(t)
	h.door.Apps = []map[string]any{{"id": "x", "aud": "a", "name": "by hand", "domain": padariaAddress, "tags": []any{}}}
	failed := h.startTask(initializeWithDoor)
	if failed.State != "stopped" || !strings.Contains(said(t, failed), "was not made by the console") {
		t.Fatalf("the task: %+v", failed)
	}
	if h.door.Wrote() != 0 || len(h.door.Scripts) != 0 {
		t.Errorf("wrote at Cloudflare: %v", h.door.Calls)
	}
}

func TestATrustInAnotherGuestListIsNotChanged(t *testing.T) {
	h := initializer(t)
	if done := h.startTask(initializeWithDoor); done.State != "done" {
		t.Fatalf("the task: %+v", done)
	}
	// The guest list was removed by hand and is made again: it signs for
	// something else now, and the trust is not moved to it without a word.
	h.door.See(func() { h.door.Apps = nil })
	stopped := h.startTask(initializeWithDoor)
	if stopped.State != "stopped" || !strings.Contains(said(t, stopped), "the guests of another list") {
		t.Fatalf("the task: %+v", stopped)
	}
	at := "/iam.googleapis.com/v1/projects/" + padariaBox + "/locations/global/workloadIdentityPools/door/providers/access"
	if got := said(t, h.cloud.Made(at)["oidc"]); !strings.Contains(got, `"aud-1"`) {
		t.Errorf("the trust was changed: %s", got)
	}
}

// With a first guest: the input says only that there is one; who it is
// comes beside the input.
func withGuest(guest string) string {
	body := strings.Replace(initializeWithDoor, `"door":`, `"guest":true,"door":`, 1)
	return strings.Replace(body, `{"kind":`, `{"guest":"`+guest+`","kind":`, 1)
}

func TestTheFirstGuestGoesOnTheListAndIsKeptNowhere(t *testing.T) {
	h := initializer(t)
	const guest = "ana@example.com"
	// Not an address, or none at all: nothing starts.
	for _, bad := range []string{withGuest("ana"), strings.Replace(withGuest(guest), `{"guest":"`+guest+`",`, `{`, 1)} {
		if code, body := h.send("POST", TasksPath, bad); code != 400 || strings.Contains(body, "ana@") {
			t.Fatalf("started with %s: %d %s", bad, code, body)
		}
	}
	// A guest with no address to enter by is refused when the task is laid out.
	if code, _ := h.send("POST", TasksPath+"/plan", strings.Replace(initializeBody, `"services":`, `"guest":true,"services":`, 1)); code == 200 {
		t.Fatal("a guest was accepted for an environment with no address")
	}
	code, body := h.send("POST", TasksPath+"/plan", withGuest(guest))
	if code != 200 || !strings.Contains(body, "that has the guest named above on it") || !strings.Contains(body, `"Put the first guest on the list"`) ||
		!strings.Contains(body, `{"vendor":"cloudflare","write":true}`) || strings.Contains(body, guest) {
		t.Fatalf("plan: %d %s", code, body)
	}

	done := h.startTask(withGuest(guest))
	if done.State != "done" {
		t.Fatalf("the task: %+v", done)
	}
	h.door.See(func() {
		if len(h.door.Policies) != 1 || said(t, h.door.Policies[0]["include"]) != `[{"email":{"email":"`+guest+`"}}]` {
			t.Fatalf("the guest list: %v", h.door.Policies)
		}
		if on, _ := h.door.Apps[0]["policies"].([]any); len(on) != 1 {
			t.Errorf("the policy is not on the list: %v", on)
		}
	})
	// Not in the answer, not in the notebook, not in the queue.
	if strings.Contains(said(t, done), "ana@") || strings.Contains(h.own.Raw(), "ana@") {
		t.Fatal("the guest was kept by the console")
	}
}

// stoppedWithGuest is an Initialize that named a guest and stopped before
// the guest went on the list.
func (h *hosted) stoppedWithGuest() madeTask {
	h.t.Helper()
	h.door.Refuse = "/access/apps"
	stopped := h.startTask(withGuest("ana@example.com"))
	if stopped.State != "stopped" {
		h.t.Fatalf("the task: %+v", stopped)
	}
	if strings.Contains(h.own.Raw(), "ana@") {
		h.t.Fatal("the guest stayed in the notebook after the task stopped")
	}
	h.door.See(func() { h.door.Refuse = "" })
	return stopped
}

func (h *hosted) continued(id, body string) madeTask {
	h.t.Helper()
	if code, answer := h.send("POST", TasksPath+"/"+id+"/continue", body); code != 200 {
		h.t.Fatalf("continue: %d %s", code, answer)
	}
	h.run()
	code, answer, _ := h.call("GET", TasksPath+"/"+id)
	var m madeTask
	if code != 200 || json.Unmarshal([]byte(answer), &m) != nil || strings.Contains(answer, "@example.com") {
		h.t.Fatalf("the task: %d %s", code, answer)
	}
	return m
}

func TestAStoppedTaskAsksForItsGuestAgain(t *testing.T) {
	h := initializer(t)
	stopped := h.stoppedWithGuest()
	for _, path := range []string{TasksPath + "/" + stopped.ID, TasksPath} {
		if _, body, _ := h.call("GET", path); !strings.Contains(body, `"asksGuest":true`) {
			t.Errorf("%s does not say the guest is to be named again: %s", path, body)
		}
	}
	if code, body := h.send("POST", TasksPath+"/"+stopped.ID+"/continue", `{"guest":"ana"}`); code != 400 {
		t.Fatalf("a guest that is not an e-mail address: %d %s", code, body)
	}
	if done := h.continued(stopped.ID, `{"guest":"bia@example.com"}`); done.State != "done" {
		t.Fatalf("the task: %+v", done)
	}
	h.door.See(func() {
		if len(h.door.Policies) != 1 || said(t, h.door.Policies[0]["include"]) != `[{"email":{"email":"bia@example.com"}}]` {
			t.Errorf("the guest list: %v", h.door.Policies)
		}
	})
	if strings.Contains(h.own.Raw(), "bia@") {
		t.Error("the guest was kept by the console")
	}
	if _, body, _ := h.call("GET", TasksPath+"/"+stopped.ID); strings.Contains(body, "asksGuest") {
		t.Errorf("a task that is done still asks: %s", body)
	}
}

func TestAStoppedTaskEndsWithNobodyNamedAgain(t *testing.T) {
	h := initializer(t)
	stopped := h.stoppedWithGuest()
	done := h.continued(stopped.ID, "")
	if done.State != "done" {
		t.Fatalf("the task: %+v", done)
	}
	for _, s := range done.Steps {
		if s.Name == "Put the first guest on the list" && len(s.Made) != 0 {
			t.Errorf("the step says it made something: %+v", s)
		}
	}
	h.door.See(func() {
		if len(h.door.Policies) != 0 {
			t.Errorf("a guest went on the list: %v", h.door.Policies)
		}
	})
}

func TestATaskStoppedAfterItsGuestDoesNotAskAgain(t *testing.T) {
	h := initializer(t)
	h.cloud.Denied["/iam.googleapis.com/v1/projects/"+padariaBox+"/serviceAccounts/aleogr-door"] = true
	code, answer := h.send("POST", TasksPath, withGuest("ana@example.com"))
	var m madeTask
	if code != 201 || json.Unmarshal([]byte(answer), &m) != nil {
		t.Fatalf("starting: %d %s", code, answer)
	}
	h.empty()
	_, body, _ := h.call("GET", TasksPath+"/"+m.ID)
	if !strings.Contains(body, `"state":"stopped"`) || !strings.Contains(body, "one guest") || strings.Contains(body, "asksGuest") {
		t.Fatalf("the task: %s", body)
	}
}

// empty lets the queue go on for as long as it takes, past the bound of a
// step that waits.
func (h *hosted) empty() {
	h.t.Helper()
	for n := 0; n < 600; n++ {
		if len(h.queue()) == 0 {
			return
		}
		h.now = h.now.Add(time.Minute)
	}
	h.t.Fatal("the queue never emptied")
}

const padariaRegistries = "/artifactregistry.googleapis.com/v1/projects/" + padariaBox

func TestInitializeWaitsForThePermissionInABoxJustMade(t *testing.T) {
	h := initializer(t)
	h.cloud.Denied[padariaRegistries] = true
	code, answer := h.send("POST", TasksPath, initializeBody)
	var m madeTask
	if code != 201 || json.Unmarshal([]byte(answer), &m) != nil {
		t.Fatalf("starting: %d %s", code, answer)
	}
	for n := 0; n < 30; n++ {
		h.queue()
		h.now = h.now.Add(time.Minute)
	}
	if _, body, _ := h.call("GET", TasksPath+"/"+m.ID); !strings.Contains(body, `"state":"running"`) || !strings.Contains(body, `"at":5`) {
		t.Fatalf("while the permission is on its way: %s", body)
	}
	delete(h.cloud.Denied, padariaRegistries)
	h.run()
	if _, body, _ := h.call("GET", TasksPath+"/"+m.ID); !strings.Contains(body, `"state":"done"`) {
		t.Fatalf("after it came: %s", body)
	}
}

func TestAPermissionThatNeverComesStopsWithWhatTheVendorSaid(t *testing.T) {
	h := initializer(t)
	h.cloud.Denied[padariaRegistries] = true
	_, answer := h.send("POST", TasksPath, initializeBody)
	var m madeTask
	if json.Unmarshal([]byte(answer), &m) != nil {
		t.Fatal(answer)
	}
	h.empty()
	_, body, _ := h.call("GET", TasksPath+"/"+m.ID)
	if !strings.Contains(body, `"state":"stopped"`) || !strings.Contains(body, "Permission denied on") || !strings.Contains(body, "The vendor refused") {
		t.Fatalf("the task: %s", body)
	}
}

func TestInABoxAlreadyThereARefusalStopsAtOnce(t *testing.T) {
	h := initializer(t)
	if done := h.startTask(initializeBody); done.State != "done" {
		t.Fatalf("the task: %+v", done)
	}
	h.cloud.Denied[padariaRegistries] = true
	before := h.cloud.Calls[padariaRegistries+"/locations/us-central1/repositories/padaria"]
	if stopped := h.startTask(initializeBody); stopped.State != "stopped" {
		t.Fatalf("the task: %+v", stopped)
	}
	if n := h.cloud.Calls[padariaRegistries+"/locations/us-central1/repositories/padaria"] - before; n != 1 {
		t.Errorf("the registry was asked %d times", n)
	}
}

// elsewhere puts n schedules in the box of the shared platform, as if they
// had always been there.
func (h *hosted) elsewhere(n int) {
	for i := 0; i < n; i++ {
		name := "projects/" + gcptest.BillingProject + "/locations/us-central1/jobs/night-" + strconv.Itoa(i)
		h.cloud.Put("/cloudscheduler.googleapis.com/v1/"+name, map[string]any{"name": name, "schedule": "0 1 * * *", "state": "ENABLED"})
	}
}

func TestThePlanOfInitializeShowsWhatAScheduleCosts(t *testing.T) {
	h := newHosted(t)
	plan := func(body string) (cost, note string, lines map[string]string) {
		t.Helper()
		code, answer := h.send("POST", TasksPath+"/plan", body)
		var p struct {
			Cost, CostNote string
			Before         []struct{ What, Cost string }
		}
		if code != 200 || json.Unmarshal([]byte(answer), &p) != nil {
			t.Fatalf("plan: %d %s", code, answer)
		}
		lines = map[string]string{}
		for _, l := range p.Before {
			lines[strings.SplitN(l.What, ":", 2)[0]] = l.Cost
		}
		return p.Cost, p.CostNote, lines
	}
	// Two are there: this one is the third, and free.
	cost, note, lines := plan(strings.Replace(initializeBody, `"elsewhere":0`, `"elsewhere":2`, 1))
	if cost != "No cost" || lines["Schedule padaria-cleanup"] != "" || !strings.Contains(note, "gives 3 schedules free to a billing account and charges US$0.10 a month") ||
		!strings.Contains(note, "2 were counted outside this environment") || !strings.HasSuffix(note, "so this one is within the free ones.") {
		t.Errorf("the third schedule: %q, %q, %v", cost, note, lines)
	}
	// Three are there: this one is charged, and the plan says how much.
	cost, note, lines = plan(strings.Replace(initializeBody, `"elsewhere":0`, `"elsewhere":3`, 1))
	if cost != "US$0.10 a month" || lines["Schedule padaria-cleanup"] != "US$0.10 a month" || !strings.Contains(note, "3 were counted outside this environment") {
		t.Errorf("the fourth schedule: %q, %q, %v", cost, note, lines)
	}
	// Not counted: the most it may cost.
	cost, note, lines = plan(strings.Replace(initializeBody, `,"elsewhere":0`, ``, 1))
	if cost != "Up to US$0.10 a month" || lines["Schedule padaria-cleanup"] != "Up to US$0.10 a month" || !strings.Contains(note, "could not be counted") {
		t.Errorf("schedules not counted: %q, %q, %v", cost, note, lines)
	}
	// A job with no schedule: no schedule, no account for it, and no word of cost.
	cost, note, lines = plan(strings.Replace(initializeBody, `,"schedules":{"cleanup":"0 3 * * *"},"elsewhere":0`, ``, 1))
	if _, there := lines["Schedule padaria-cleanup"]; there || cost != "No cost" || strings.Contains(note, "schedules") {
		t.Errorf("no schedule: %q, %q, %v", cost, note, lines)
	}
	for _, bad := range []string{
		strings.Replace(initializeBody, `"0 3 * * *"`, `"every night"`, 1),
		strings.Replace(initializeBody, `{"cleanup":"0 3 * * *"}`, `{"web":"0 3 * * *"}`, 1),
		strings.Replace(initializeBody, `"elsewhere":0`, `"elsewhere":-1`, 1),
	} {
		if code, _ := h.send("POST", TasksPath+"/plan", bad); code == 200 {
			t.Errorf("accepted: %s", bad)
		}
	}
}

func TestASchedulePastWhatWasShownIsNotMade(t *testing.T) {
	h := initializer(t)
	// Three more appeared since the cost was shown as none.
	h.elsewhere(3)
	stopped := h.startTask(initializeBody)
	if stopped.State != "stopped" {
		t.Fatalf("the task: %+v", stopped)
	}
	at := stopped.Steps[stopped.At]
	if at.Name != "Count again the schedules that are there" || !strings.Contains(at.Detail, "there are 3 schedules outside this environment now, and 0 were counted") {
		t.Errorf("stopped at %+v", at)
	}
	if h.cloud.Made(padariaSchedules+"padaria-cleanup") != nil {
		t.Error("the schedule was made all the same")
	}
	h.giveUp(stopped.ID)
	// Shown with what is there, it is made: the operator saw the cost.
	if done := h.startTask(strings.Replace(initializeBody, `"elsewhere":0`, `"elsewhere":3`, 1)); done.State != "done" {
		t.Fatalf("the task: %+v", done)
	}
	if h.cloud.Made(padariaSchedules+"padaria-cleanup") == nil {
		t.Error("the schedule was not made")
	}
	// Its own schedule does not count as one elsewhere.
	if done := h.startTask(strings.Replace(initializeBody, `"elsewhere":0`, `"elsewhere":3`, 1)); done.State != "done" {
		t.Fatalf("again: %+v", done)
	}
}

func TestAScheduleThatTellsAnotherTimeIsChanged(t *testing.T) {
	h := initializer(t)
	if done := h.startTask(initializeBody); done.State != "done" {
		t.Fatalf("the task: %+v", done)
	}
	h.cloud.Made(padariaSchedules + "padaria-cleanup")["schedule"] = "30 4 * * *"
	if done := h.startTask(initializeBody); done.State != "done" {
		t.Fatalf("again: %+v", done)
	}
	if got := h.cloud.Made(padariaSchedules + "padaria-cleanup")["schedule"]; got != "0 3 * * *" {
		t.Errorf("the schedule tells %v", got)
	}
	// One made outside the console is never touched.
	h.cloud.Made(padariaSchedules + "padaria-cleanup")["description"] = "made by hand"
	h.cloud.Made(padariaSchedules + "padaria-cleanup")["schedule"] = "30 4 * * *"
	stopped := h.startTask(initializeBody)
	if stopped.State != "stopped" || h.cloud.Made(padariaSchedules + "padaria-cleanup")["schedule"] != "30 4 * * *" {
		t.Errorf("a schedule made outside: %+v", stopped)
	}
}

func TestBeforeInitializingTheSchedulesElsewhereAreCounted(t *testing.T) {
	h := initializer(t)
	h.elsewhere(2)
	count := func() any {
		t.Helper()
		code, body, _ := h.call("GET", InitializeReadyPath+"?project=padaria&environment=dev")
		var answer map[string]any
		if code != 200 || json.Unmarshal([]byte(body), &answer) != nil {
			t.Fatalf("ready: %d %s", code, body)
		}
		return answer["schedules"]
	}
	if got := count(); got != float64(2) {
		t.Errorf("schedules elsewhere = %v", got)
	}
	if done := h.startTask(strings.Replace(initializeBody, `"elsewhere":0`, `"elsewhere":2`, 1)); done.State != "done" {
		t.Fatalf("the task: %+v", done)
	}
	if got := count(); got != float64(2) {
		t.Errorf("with its own schedule made, schedules elsewhere = %v", got)
	}
	// Asked without the environment, it is not counted.
	code, body, _ := h.call("GET", InitializeReadyPath+"?project=padaria")
	if code != 200 || strings.Contains(body, "schedules") {
		t.Errorf("ready: %d %s", code, body)
	}
}

// withDatabase is a console with the shared platform there and the project
// padaria, whose dev uses the shared instance.
func withDatabase(t *testing.T) *hosted {
	h := cloudWriter(t)
	h.writer.Writes, h.writer.Mirror = true, h.vendor
	h.connect()
	h.raiseForTask()
	if done := h.startTask(platformBody); done.State != "done" {
		t.Fatalf("the shared platform: %+v", done)
	}
	return initializerWith(t, h, nil)
}

var databaseBody = strings.Replace(initializeBody, `"elsewhere":0`, `"elsewhere":1,"database":["api","cleanup","web"]`, 1)

func TestThePlanOfInitializeShowsTheDatabaseAndWhoUsesIt(t *testing.T) {
	h := newHosted(t)
	h.enter()
	code, body := h.send("POST", TasksPath+"/plan", databaseBody)
	var plan struct {
		Before []struct{ What, Where string }
		Steps  []string
		Cost   string
		Note   string `json:"costNote"`
	}
	if code != 200 || json.Unmarshal([]byte(body), &plan) != nil {
		t.Fatalf("the plan: %d %s", code, body)
	}
	all := ""
	for _, l := range plan.Before {
		all += l.What + " @ " + l.Where + "\n"
	}
	for _, want := range []string{
		"Database padaria_dev_a4d2: in the shared instance aleogr-shared-us-central1. Born empty @ Shared platform · us-central1",
		"Signing in by identity", "Private network aleogr-shared",
		"Database user of padaria-api: the identity it runs as. No password exists",
		"Database user of padaria-cleanup", "Database user of padaria-web", "DATABASE_HOST, DATABASE_NAME, DATABASE_USER",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("the plan does not say %q:\n%s", want, all)
		}
	}
	if strings.Contains(all, "Database user of padaria-worker") || plan.Cost != "No cost" || !strings.Contains(plan.Note, "The instance has to be on") {
		t.Errorf("the plan: %s, %s\n%s", plan.Cost, plan.Note, all)
	}
	steps := strings.Join(plan.Steps, "\n")
	for _, want := range []string{"Find the shared instance: it has to be on", "Create the database padaria_dev_a4d2",
		"Attach the box to the private network of the shared platform", "Let padaria-web into the database as itself",
		"Plug padaria-cleanup into the network and tell it where the database is"} {
		if !strings.Contains(steps, want) {
			t.Errorf("no step %q in:\n%s", want, steps)
		}
	}
	// Who uses it is a service or a job of the environment, the region is
	// the one the shared network serves, and the name of a user fits.
	for _, bad := range []string{
		strings.Replace(databaseBody, `["api","cleanup","web"]`, `["help"]`, 1),
		strings.Replace(databaseBody, `["api","cleanup","web"]`, `[]`, 1),
		strings.Replace(databaseBody, `["api","cleanup","web"]`, `["api","api"]`, 1),
		strings.Replace(databaseBody, `"us-central1"`, `"europe-west1"`, 1),
	} {
		if code, body := h.send("POST", TasksPath+"/plan", bad); code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", bad, code, body)
		}
	}
}

func TestInitializeMakesTheDatabaseAndLetsItsProgramsIn(t *testing.T) {
	h := withDatabase(t)
	h.elsewhere(1)
	done := h.startTask(databaseBody)
	if done.State != "done" {
		t.Fatalf("the task: %+v", done)
	}
	if h.cloud.Made(sharedSQL+"/databases/padaria_dev_a4d2") == nil {
		t.Error("the database was not made")
	}
	// Signing in by identity is on, and each program is a user under the
	// identity it runs as, with no password.
	flags, _ := json.Marshal(h.cloud.Made(sharedSQL)["settings"].(map[string]any)["databaseFlags"])
	if string(flags) != `[{"name":"cloudsql.iam_authentication","value":"on"}]` {
		t.Errorf("the flags of the instance: %s", flags)
	}
	for _, name := range []string{"api", "cleanup", "web"} {
		user := h.cloud.Made(sharedSQL + "/users/padaria-" + name + "@" + padariaBox + ".iam")
		if user == nil || user["type"] != "CLOUD_IAM_SERVICE_ACCOUNT" || user["password"] != nil {
			t.Errorf("the user of %s: %v", name, user)
		}
	}
	if h.cloud.Made(sharedSQL+"/users/padaria-worker@"+padariaBox+".iam") != nil {
		t.Error("a program that does not use the database was let in")
	}
	policy, _ := json.Marshal(h.cloud.Made(crmPath + "projects/" + sharedBox + ":policy"))
	if !strings.Contains(string(policy), "roles/cloudsql.instanceUser") || !strings.Contains(string(policy), "padaria-web@"+padariaBox) {
		t.Errorf("who may sign in to the instance: %s", policy)
	}
	// The box uses the network, and the vendor's agent of the box may plug
	// its programs into the place of the region, and only there.
	using, _ := json.Marshal(h.cloud.Made("/compute.googleapis.com/compute/v1/projects/" + sharedBox + "/getXpnResources"))
	if !strings.Contains(string(using), `"id":"`+padariaBox+`"`) {
		t.Errorf("the boxes that use the network: %s", using)
	}
	place, _ := json.Marshal(h.cloud.Made("/compute.googleapis.com/compute/v1/projects/" + sharedBox + "/regions/us-central1/subnetworks/aleogr-shared:policy"))
	if !strings.Contains(string(place), "roles/compute.networkUser") || !strings.Contains(string(place), "@serverless-robot-prod.iam.gserviceaccount.com") {
		t.Errorf("who may plug into the network: %s", place)
	}
	if !h.cloud.Enabled[padariaBox+" compute.googleapis.com"] {
		t.Error("the service of networks was not switched on in the box")
	}
	// A service is plugged in and told where the database is; its version
	// stays. A job the same. One that does not use the database is not.
	web, _ := json.Marshal(h.cloud.Made(padariaRun + "padaria-web")["template"])
	for _, want := range []string{`"subnetwork":"projects/` + sharedBox + `/regions/us-central1/subnetworks/aleogr-shared"`, `"egress":"PRIVATE_RANGES_ONLY"`,
		`{"name":"DATABASE_HOST","value":"10.9.0.3"}`, `{"name":"DATABASE_NAME","value":"padaria_dev_a4d2"}`,
		`{"name":"DATABASE_USER","value":"padaria-web@` + padariaBox + `.iam"}`, gcp.Placeholder} {
		if !strings.Contains(string(web), want) {
			t.Errorf("the service web does not have %s: %s", want, web)
		}
	}
	job, _ := json.Marshal(h.cloud.Made(strings.Replace(padariaRun, "/services/", "/jobs/", 1) + "padaria-cleanup")["template"])
	if !strings.Contains(string(job), `"vpcAccess"`) || !strings.Contains(string(job), "DATABASE_NAME") {
		t.Errorf("the job: %s", job)
	}
	if worker, _ := json.Marshal(h.cloud.Made(padariaRun + "padaria-worker")["template"]); strings.Contains(string(worker), "vpcAccess") {
		t.Errorf("the service worker: %s", worker)
	}
	// Run again, nothing is written.
	before := len(h.cloud.Writes)
	if again := h.startTask(databaseBody); again.State != "done" {
		t.Fatalf("again: %+v", again)
	}
	for _, w := range h.cloud.Writes[before:] {
		if !strings.HasSuffix(w, ":getIamPolicy") && !strings.HasSuffix(w, ":testIamPermissions") {
			t.Errorf("run again, it wrote %s", w)
		}
	}
}

func TestWithTheSharedInstanceStoppedNoDatabaseIsMade(t *testing.T) {
	h := withDatabase(t)
	h.elsewhere(1)
	if done := h.startTask(`{"kind":"shared instance","input":{"on":false}}`); done.State != "done" {
		t.Fatalf("stopping: %+v", done)
	}
	stopped := h.startTask(databaseBody)
	if stopped.State != "stopped" || !strings.Contains(fmt.Sprint(stopped.Steps), "Turn it on on the Shared platform screen") {
		t.Fatalf("the task: %+v", stopped)
	}
	if h.cloud.Made(sharedSQL+"/databases/padaria_dev_a4d2") != nil {
		t.Error("a database was made in a stopped instance")
	}
}

// An instance turned on a moment ago is not stopped and not up yet: the
// task waits for it instead of stopping, and goes on when it comes.
func TestWithTheSharedInstanceStillComingUpTheTaskWaits(t *testing.T) {
	h := withDatabase(t)
	h.elsewhere(1)
	h.cloud.Made(sharedSQL)["state"] = "MAINTENANCE"
	code, answer := h.send("POST", TasksPath, databaseBody)
	var m madeTask
	if code != http.StatusCreated || json.Unmarshal([]byte(answer), &m) != nil {
		t.Fatalf("starting: %d %s", code, answer)
	}
	for n := 0; n < 30; n++ {
		h.queue()
		h.now = h.now.Add(time.Minute)
	}
	_, answer, _ = h.call("GET", TasksPath+"/"+m.ID)
	if json.Unmarshal([]byte(answer), &m) != nil || m.State != "running" {
		t.Fatalf("while the instance comes up: %s", answer)
	}
	if h.cloud.Made(sharedSQL+"/databases/padaria_dev_a4d2") != nil {
		t.Error("a database was made in an instance that is not up")
	}
	h.cloud.Made(sharedSQL)["state"] = "RUNNABLE"
	h.run()
	_, answer, _ = h.call("GET", TasksPath+"/"+m.ID)
	if json.Unmarshal([]byte(answer), &m) != nil || m.State != "done" {
		t.Fatalf("once it is up: %s", answer)
	}
	if h.cloud.Made(sharedSQL+"/databases/padaria_dev_a4d2") == nil {
		t.Error("the database was not made")
	}
}
