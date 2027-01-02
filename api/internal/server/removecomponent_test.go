package server

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/automation"
	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
)

const padariaJob = "/run.googleapis.com/v2/projects/" + padariaBox + "/locations/us-central1/jobs/padaria-cleanup"

func componentBody(kind, component string, has string) string {
	if has != "" {
		has = `,"has":` + has
	}
	return `{"kind":"` + kind + `","input":{"owner":"operator","name":"padaria","project":"padaria","component":"` + component + `"` + has + `}}`
}

// standing is what the page is told the component has in the cloud, as it
// is sent back.
func standing(t *testing.T, h *hosted, component string) string {
	t.Helper()
	code, body, _ := h.call("GET", ComponentLeftPath+"?project=padaria&component="+component)
	var got struct{ Has json.RawMessage }
	if code != 200 || json.Unmarshal([]byte(body), &got) != nil {
		t.Fatalf("%d %s", code, body)
	}
	return string(got.Has)
}

func componentLeft(t *testing.T, h *hosted, component string) {
	t.Helper()
	out, err := withoutComponent([]byte(h.vendor.Files["operator/padaria"]), component)
	if err != nil {
		t.Fatal(err)
	}
	h.vendor.Files["operator/padaria"] = string(out)
}

func TestAComponentLeavesTheFileAndNothingElseDoes(t *testing.T) {
	h := padaria(t)
	start := h.vendor.Written["operator/padaria"][repository.ProjectFilePath]
	for _, name := range []string{"web", "worker", "help"} {
		out, err := withoutComponent([]byte(start), name)
		if err != nil || len(project.Check(out)) > 0 || strings.Contains(string(out), `"name": "`+name+`"`) || len(out) >= len(start) {
			t.Fatalf("%s: %v\n%s", name, err, out)
		}
	}
	if _, err := withoutComponent([]byte(start), "shop"); err == nil {
		t.Error("one that is not there was taken out")
	}
	file := []byte(start)
	for _, name := range []string{"web", "api"} {
		out, err := withoutComponent(file, name)
		if err != nil {
			t.Fatal(err)
		}
		file = out
	}
	// help is the only one left at the address; without it, it leads nowhere.
	if _, err := withoutComponent(file, "help"); err == nil || !strings.Contains(err.Error(), "leads nowhere") {
		t.Errorf("the last at the address: %v", err)
	}
	for _, name := range []string{"worker", "cleanup"} {
		file, _ = withoutComponent(file, name)
	}
	if _, err := withoutComponent(file, "help"); err == nil || !strings.Contains(err.Error(), "remove the project instead") {
		t.Errorf("the last one: %v", err)
	}
}

// What leaves the file leaves the workflows, in the same pull request.
func TestAComponentLeavesTheFileAndTheWorkflowsByAPullRequest(t *testing.T) {
	h := initializer(t)
	if done := h.startTask(initializeBody); done.State != "done" {
		t.Fatalf("the environment: %+v", done)
	}
	h.raiseForTask()
	paths := h.automation().Paths
	did := h.startNew(automationBody(paths...))
	publish := automation.PublishPath("dev")
	written := h.writer.Branches["operator/padaria"][automationBranch+did.ID][publish]
	if did.State != "done" || !strings.Contains(written, "padaria-help") {
		t.Fatalf("%+v", did)
	}
	h.vendor.Written["operator/padaria"][publish] = written

	code, body := h.send("POST", TasksPath+"/plan", componentBody(componentOutKind, "help", ""))
	if code != 200 || !strings.Contains(body, "Take the component help out of the project file") || !strings.Contains(body, "Nothing changes in the cloud yet") {
		t.Fatalf("%d %s", code, body)
	}
	h.raiseForTask()
	wrote := len(h.cloud.Writes)
	done := h.startNew(componentBody(componentOutKind, "help", ""))
	if done.State != "done" || done.Name != "Take help out of the project file" {
		t.Fatalf("%+v", done)
	}
	branch := h.writer.Branches["operator/padaria"][componentOutBranch+"help-"+done.ID]
	if strings.Contains(branch[repository.ProjectFilePath], `"help"`) || len(project.Check([]byte(branch[repository.ProjectFilePath]))) > 0 {
		t.Errorf("the file:\n%s", branch[repository.ProjectFilePath])
	}
	for _, path := range []string{publish, automation.TestsPath} {
		if text := branch[path]; !strings.Contains(text, "worker") || strings.Contains(text, "help") {
			t.Errorf("%s:\n%s", path, text)
		}
	}
	// Its code stays.
	if branch["help/Dockerfile"] == "" {
		t.Error("the code of the component went")
	}
	if len(h.cloud.Writes) != wrote {
		t.Error("something was done in the cloud")
	}
}

func TestAComponentLeavesEveryEnvironment(t *testing.T) {
	h := initializer(t)
	if done := h.startTask(initializeWithDoor); done.State != "done" {
		t.Fatalf("the environment: %+v", done)
	}
	componentLeft(t, h, "help")
	has := standing(t, h, "help")
	want := `[{"environment":"dev","box":"` + padariaBox + `","region":"us-central1","path":"/help","images":true}]`
	if has != want {
		t.Fatalf("has %s", has)
	}
	code, body := h.send("POST", TasksPath+"/plan", componentBody(removeComponentKind, "help", has))
	var plan struct {
		Name, Cost, Environment string
		Before                  []struct{ What, Where, Back string }
		Stays                   []struct{ What, Where, Until string }
	}
	if code != 200 || json.Unmarshal([]byte(body), &plan) != nil || plan.Cost != "No cost" || len(plan.Before) != 1 || len(plan.Stays) != 2 {
		t.Fatalf("plan: %d %s", code, body)
	}
	if plan.Before[0].What != "dev: service padaria-help, and its path /help at the address" || plan.Before[0].Where != "Google Cloud, Cloudflare" ||
		plan.Before[0].Back != "No. Made again if the component is added again" ||
		plan.Stays[0].What != "Its images, in the registry of dev" || plan.Stays[0].Until != "While dev exists" ||
		plan.Stays[1].What != "Its code, in operator/padaria. Take it out there if you want" || plan.Stays[1].Until != "Always" {
		t.Errorf("plan: %+v", plan)
	}
	wrote := len(h.cloud.Writes)
	done := h.startTask(componentBody(removeComponentKind, "help", has))
	if done.State != "done" || done.Name != "Remove help" {
		t.Fatalf("the task: %+v", done)
	}
	got := h.cloud.Writes[wrote:]
	if !slices.Equal(got, []string{
		"DELETE /iam.googleapis.com/v1/projects/" + padariaBox + "/serviceAccounts/padaria-help@" + padariaBox + ".iam.gserviceaccount.com",
		"DELETE " + padariaRun + "padaria-help"}) {
		t.Errorf("wrote %v", got)
	}
	h.door.See(func() {
		routes := h.door.Scripts["aleogr-dev-padaria"].Bindings["ROUTES"]
		if strings.Contains(routes, "/help") || !strings.Contains(routes, `"/api"`) || h.door.Domains[padariaAddress] == "" {
			t.Errorf("the door: %s", routes)
		}
	})
	if left := standing(t, h, "help"); left != "[]" {
		t.Errorf("left: %s", left)
	}
	// Made again: nothing that stayed stands in the way.
	componentLeft(t, h, "cleanup")
	has = standing(t, h, "cleanup")
	if !strings.Contains(has, `"job":true,"schedule":true`) || strings.Contains(has, "path") {
		t.Fatalf("has %s", has)
	}
	code, body = h.send("POST", TasksPath+"/plan", componentBody(removeComponentKind, "cleanup", has))
	if code != 200 || !strings.Contains(body, "dev: job padaria-cleanup, and its schedule. A run in progress is ended") || strings.Contains(body, `"vendor":"cloudflare"`) {
		t.Fatalf("plan: %d %s", code, body)
	}
	if done := h.startTask(componentBody(removeComponentKind, "cleanup", has)); done.State != "done" {
		t.Fatalf("the job: %+v", done)
	}
	if h.cloud.Made(padariaJob) != nil || h.cloud.Made(padariaSchedules+"padaria-cleanup") != nil || h.cloud.Made(padariaRun+"padaria-web") == nil {
		t.Error("the job, its schedule or something else")
	}
}

func TestAComponentLeavesTheDatabaseAndItsDataStays(t *testing.T) {
	h := withDatabase(t)
	h.elsewhere(1)
	if done := h.startTask(databaseBody); done.State != "done" {
		t.Fatalf("the environment: %+v", done)
	}
	componentLeft(t, h, "api")
	has := standing(t, h, "api")
	if !strings.Contains(has, `"database":true`) {
		t.Fatalf("has %s", has)
	}
	code, body := h.send("POST", TasksPath+"/plan", componentBody(removeComponentKind, "api", has))
	if code != 200 || !strings.Contains(body, "Its data, in the database of each environment") || !strings.Contains(body, "nobody signs in with it") {
		t.Fatalf("plan: %d %s", code, body)
	}
	if done := h.startTask(componentBody(removeComponentKind, "api", has)); done.State != "done" {
		t.Fatalf("the task: %+v", done)
	}
	if h.cloud.Made(sharedSQL+"/users/padaria-api@"+padariaBox+".iam") != nil || h.cloud.Made(sharedSQL+"/users/padaria-web@"+padariaBox+".iam") == nil ||
		h.cloud.Made(sharedSQL+"/databases/padaria_dev_a4d2") == nil {
		t.Error("the users or the database")
	}
}

func TestAComponentIsNotRemovedWhenSomethingIsNotAsShown(t *testing.T) {
	h := initializer(t)
	if done := h.startTask(initializeWithDoor); done.State != "done" {
		t.Fatalf("the environment: %+v", done)
	}
	has := standing(t, h, "help")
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
	body := componentBody(removeComponentKind, "help", has)
	try(body, "is still in the project file")
	componentLeft(t, h, "help")
	try(strings.Replace(body, `"path":"/help",`, "", 1), "no longer the same as it was shown")
	h.door.See(func() {
		h.door.Scripts["aleogr-dev-padaria"].Bindings["ROUTES"] = `{"` + padariaAddress + `":[{"path":"/help","origin":"https://padaria-help-700000.example.run.app"}]}`
	})
	try(body, "leads nowhere")
	for _, bad := range []string{
		componentBody(removeComponentKind, "a-b", has), componentBody(removeComponentKind, "help", "[]"), componentBody(removeComponentKind, "help", ""),
		strings.Replace(body, padariaBox, "someone-elses", 1), strings.Replace(body, `"/help"`, `"/api"`, 1), strings.Replace(body, `"us-central1"`, `"../x"`, 1),
	} {
		if code, _ := h.send("POST", TasksPath+"/plan", bad); code != 400 {
			t.Errorf("accepted %s", bad)
		}
	}
}

// The program goes last: stopped in the middle, the page still finds it.
func TestTheRemovalOfAComponentThatStoppedIsFinished(t *testing.T) {
	h := initializer(t)
	if done := h.startTask(initializeWithDoor); done.State != "done" {
		t.Fatalf("the environment: %+v", done)
	}
	componentLeft(t, h, "help")
	h.cloud.Refuse["DELETE "+padariaRun+"padaria-help"] = 403
	stopped := h.startTask(componentBody(removeComponentKind, "help", standing(t, h, "help")))
	if stopped.State != "stopped" {
		t.Fatalf("%+v", stopped)
	}
	h.giveUp(stopped.ID)
	delete(h.cloud.Refuse, "DELETE "+padariaRun+"padaria-help")
	has := standing(t, h, "help")
	if strings.Contains(has, "path") || has == "[]" {
		t.Fatalf("has %s", has)
	}
	if done := h.startTask(componentBody(removeComponentKind, "help", has)); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	// One that led the start of the address goes too, and the page says so.
	componentLeft(t, h, "web")
	has = standing(t, h, "web")
	if !strings.Contains(has, `"path":"/"`) {
		t.Fatalf("has %s", has)
	}
	if code, body := h.send("POST", TasksPath+"/plan", componentBody(removeComponentKind, "web", has)); code != 200 ||
		!strings.Contains(body, "the start of the address, which leads nowhere until another component takes it") {
		t.Errorf("%d %s", code, body)
	}
}

// Google does not always answer for every region. Only one where the
// environment has something hides what a component may have.
func TestARegionThatDoesNotAnswerHidesOnlyWhatIsThere(t *testing.T) {
	h := initializer(t)
	if done := h.startTask(initializeWithDoor); done.State != "done" {
		t.Fatalf("the environment: %+v", done)
	}
	componentLeft(t, h, "help")
	h.cloud.Regions = append(h.cloud.Regions, "europe-west1")
	h.cloud.Denied["/run.googleapis.com/v2/projects/"+padariaBox+"/locations/southamerica-east1/"] = true
	if has := standing(t, h, "help"); !strings.Contains(has, `"path":"/help"`) {
		t.Errorf("has %s", has)
	}
	h.cloud.Denied["/run.googleapis.com/v2/projects/"+padariaBox+"/locations/us-central1/jobs"] = true
	// 424 and not 502: the vendor in front of the console replaces the body
	// of a 502 with a page of its own, and the reason is lost.
	code, body, _ := h.call("GET", ComponentLeftPath+"?project=padaria&component=help")
	if code != 424 || !strings.Contains(body, "in dev, Cloud Run jobs could not be read (southamerica-east1, us-central1)") {
		t.Errorf("%d %s", code, body)
	}
}
