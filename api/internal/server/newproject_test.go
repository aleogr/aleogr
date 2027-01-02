package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/repository/github/githubtest"
)

type madeTask struct {
	ID, Kind, Name, Project, State, Reason string
	At                                     int
	GiveBack                               []string
	Steps                                  []struct {
		Name, State, Detail string
		Made                []struct{ Name, Kind, Link string }
	}
}

// wizard is a console whose second app writes, and what the wizard would
// send for a project named name in the repository operator/repo.
func wizard(t *testing.T) *hosted {
	h := newHosted(t)
	h.writer.Writes, h.writer.Mirror = true, h.vendor
	h.connect()
	return h
}

func newProjectBody(t *testing.T, name, repo string, change func(file map[string]any)) string {
	t.Helper()
	example, err := os.ReadFile(validFile)
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]any
	if err := json.Unmarshal(example, &file); err != nil {
		t.Fatal(err)
	}
	file["name"], file["displayName"] = name, "Padaria da Esquina"
	r := file["repo"].(map[string]any)
	r["owner"], r["name"], r["description"] = "operator", repo, "Bread every morning"
	if change != nil {
		change(file)
	}
	body, _ := json.Marshal(map[string]any{"kind": newProjectKind, "input": map[string]any{"file": file}})
	return string(body)
}

const raiseForTask = gitHubRaisePath + "?for=task&back=" + "%2Fconsole%2Fnew"

func (h *hosted) raiseForTask() {
	h.t.Helper()
	if _, _, at := h.call("GET", raiseForTask); at != "/console/new?github=raised" {
		h.t.Fatalf("after raising the browser is at %s", at)
	}
}

// run delivers the calls of the queue until it is empty and returns the task.
func (h *hosted) finish(id string) madeTask {
	h.t.Helper()
	for n := 0; len(h.queue()) > 0; n++ {
		if n > 20 {
			h.t.Fatal("the task does not end")
		}
	}
	code, body, _ := h.call("GET", TasksPath+"/"+id)
	var m madeTask
	if code != 200 || json.Unmarshal([]byte(body), &m) != nil {
		h.t.Fatalf("the task: %d %s", code, body)
	}
	return m
}

func (h *hosted) startNew(body string) madeTask {
	h.t.Helper()
	code, answer := h.send("POST", TasksPath, body)
	var m madeTask
	if code != http.StatusCreated || json.Unmarshal([]byte(answer), &m) != nil {
		h.t.Fatalf("starting: %d %s", code, answer)
	}
	return h.finish(m.ID)
}

func TestTheWizardCreatesTheRepositoryAndWritesTheProject(t *testing.T) {
	h := wizard(t)
	h.raiseForTask()
	done := h.startNew(newProjectBody(t, "padaria", "padaria", nil))
	if done.State != "done" || done.Name != "New project" || done.Project != "padaria" || len(done.Steps) != 5 {
		t.Fatalf("the task: %+v", done)
	}
	with := h.writer.Created["operator/padaria"]
	if with == nil || with["private"] != true || with["auto_init"] != false || with["allow_squash_merge"] != true ||
		with["allow_merge_commit"] != false || with["description"] != "Bread every morning" {
		t.Fatalf("created with %v", with)
	}
	file := h.vendor.Files["operator/padaria"]
	if !strings.HasPrefix(file, "{\n  \"") || !strings.HasSuffix(file, "}\n") || !strings.Contains(file, `"name": "padaria"`) {
		t.Fatalf("the project file: %q", file)
	}
	if got := h.writer.Written["operator/padaria"]["README.md"]; got != "# Padaria da Esquina\n\nBread every morning\n" {
		t.Fatalf("the README: %q", got)
	}
	if got := strings.Join(h.writer.Commits["operator/padaria"], " | "); got != "Add the project file | Add the README | Add the automation and the first files" {
		t.Fatalf("history: %s", got)
	}
	var made []string
	for _, s := range done.Steps {
		for _, m := range s.Made {
			made = append(made, m.Kind+" "+m.Name)
		}
	}
	if got := strings.Join(made, ", "); !strings.HasPrefix(got, "repository operator/padaria, file .aleogr/project.json, file README.md, file .devcontainer/devcontainer.json, file .github/workflows/tests.yml, file api/Dockerfile, ") ||
		!strings.HasSuffix(got, ", file worker/main_test.go, project Padaria da Esquina") {
		t.Fatalf("made: %s", got)
	}

	// It shows among the projects, valid.
	code, body, _ := h.call("GET", ProjectsPath)
	var a struct {
		Projects []struct {
			Repository struct{ Name string }
			File       struct{ Valid bool }
		}
	}
	if code != 200 || json.Unmarshal([]byte(body), &a) != nil {
		t.Fatalf("projects: %d %s", code, body)
	}
	shows := false
	for _, p := range a.Projects {
		shows = shows || (p.Repository.Name == "padaria" && p.File.Valid)
	}
	if !shows {
		t.Fatalf("the new project does not show as valid: %s", body)
	}

	// The access raised for the task was given back when it ended.
	if len(done.GiveBack) != 1 || len(h.writer.Revoked) != 1 || len(h.writer.Tokens) != 0 {
		t.Fatalf("give back %v, given back %v", done.GiveBack, h.writer.Revoked)
	}
	if len(h.vendor.Revoked) != 0 {
		t.Fatal("the reading was ended")
	}
	if _, c := h.status(); c.Connections[0].Access != "read" || c.Connections[0].Write != nil {
		t.Fatalf("after the task: %+v", c.Connections[0])
	}
	// The next task finds it given back, and says what is missing.
	if code, body := h.send("POST", TasksPath, newProjectBody(t, "outra", "outra", nil)); code != http.StatusConflict || !strings.Contains(body, "needs write") {
		t.Fatalf("with the access given back: %d %s", code, body)
	}
	if h.writer.Created["operator/outra"] != nil {
		t.Fatal("it was created")
	}
}

func TestWithoutTheAccessToWriteTheWizardCreatesNothing(t *testing.T) {
	h := wizard(t)
	code, body := h.send("POST", TasksPath, newProjectBody(t, "padaria", "padaria", nil))
	if code != http.StatusConflict || !strings.Contains(body, "needs write") {
		t.Fatalf("got %d %s", code, body)
	}
	if len(h.writer.Created) != 0 || len(h.tasks().Tasks) != 0 {
		t.Fatal("something was started")
	}
}

func TestAnAccessRaisedByHandStaysAfterTheTask(t *testing.T) {
	h := wizard(t)
	if _, _, at := h.call("GET", gitHubRaisePath); at != "/console/connections?github=raised" {
		t.Fatalf("the browser is at %s", at)
	}
	done := h.startNew(newProjectBody(t, "padaria", "padaria", nil))
	if done.State != "done" || len(done.GiveBack) != 0 || len(h.writer.Revoked) != 0 {
		t.Fatalf("%+v, given back %v", done, h.writer.Revoked)
	}
	if _, c := h.status(); c.Connections[0].Access != "write" {
		t.Fatalf("after the task: %+v", c.Connections[0])
	}
}

func TestTheBrowserIsNeverSentOutsideTheConsole(t *testing.T) {
	h := wizard(t)
	for _, back := range []string{"https://evil.example/console/", "//evil.example/console/", "/api/session", "/console/../api", "/console//evil.example"} {
		_, _, at := h.call("GET", gitHubRaisePath+"?back="+url.QueryEscape(back))
		if !strings.HasPrefix(at, "/console/connections?github=") {
			t.Errorf("%s: the browser is at %s", back, at)
		}
	}
}

func TestWhatTheWizardSendsIsCheckedBeforeAnything(t *testing.T) {
	h := wizard(t)
	h.raiseForTask()
	for what, change := range map[string]func(map[string]any){
		"not valid":                func(f map[string]any) { f["version"] = 2 },
		"at least one environment": func(f map[string]any) { f["environments"] = []any{} },
		"public":                   func(f map[string]any) { f["repo"].(map[string]any)["visibility"] = "public" },
		"repo.topics":              func(f map[string]any) { f["repo"].(map[string]any)["topics"] = []string{"bread"} },
		"repo.name is not":         func(f map[string]any) { f["repo"].(map[string]any)["name"] = "a b" },
		"repo.owner is not":        func(f map[string]any) { f["repo"].(map[string]any)["owner"] = "a/b" },
		"17 characters": func(f map[string]any) {
			f["environments"].([]any)[0].(map[string]any)["name"] = "development"
		},
	} {
		code, body := h.send("POST", TasksPath, newProjectBody(t, "padaria", "padaria", change))
		if code != http.StatusBadRequest || !strings.Contains(body, what) {
			t.Errorf("%s: %d %s", what, code, body)
		}
	}
	if len(h.writer.Created) != 0 || len(h.tasks().Tasks) != 0 {
		t.Fatal("something was started")
	}
	// A public repository, with its own yes.
	body := newProjectBody(t, "padaria", "padaria", func(f map[string]any) { f["repo"].(map[string]any)["visibility"] = "public" })
	body = strings.Replace(body, `"input":{`, `"input":{"public":true,`, 1)
	if done := h.startNew(body); done.State != "done" || h.writer.Created["operator/padaria"]["private"] != false {
		t.Fatalf("%+v, created with %v", done, h.writer.Created["operator/padaria"])
	}
}

func TestANameThatIsTakenStopsBeforeAnythingIsCreated(t *testing.T) {
	h := wizard(t)
	h.raiseForTask()
	stopped := h.startNew(newProjectBody(t, "loja", "padaria", nil))
	if stopped.State != "stopped" || stopped.At != 0 || !strings.Contains(stopped.Steps[0].Detail, "operator/loja") {
		t.Fatalf("%+v", stopped)
	}
	if len(h.writer.Created) != 0 {
		t.Fatal("it was created")
	}
	// Stopping gives the access back too.
	if len(h.writer.Revoked) != 1 {
		t.Fatalf("given back: %v", h.writer.Revoked)
	}
}

func TestARepositoryMadeOutsideIsNotTouched(t *testing.T) {
	h := wizard(t)
	h.raiseForTask()
	stopped := h.startNew(newProjectBody(t, "padaria", "loja", nil))
	if stopped.State != "stopped" || stopped.At != 1 || !strings.Contains(stopped.Steps[1].Detail, "made outside") ||
		!strings.Contains(stopped.Reason, "made outside") {
		t.Fatalf("%+v", stopped)
	}
	if len(h.writer.Created) != 0 || len(h.writer.Commits) != 0 {
		t.Fatal("something was written")
	}
}

func TestARepositoryTheAppDoesNotReachStopsTheTaskAndContinueDoesNotCreateAnother(t *testing.T) {
	h := wizard(t)
	h.writer.HidesNew = true
	h.raiseForTask()
	body := newProjectBody(t, "padaria", "padaria", nil)
	stopped := h.startNew(body)
	if stopped.State != "stopped" || stopped.At != 1 || !strings.Contains(stopped.Steps[1].Detail, "does not reach it") ||
		len(stopped.Steps[1].Made) != 1 {
		t.Fatalf("%+v", stopped)
	}
	if h.writer.Created["operator/padaria"] == nil || len(h.writer.Commits) != 0 {
		t.Fatal("the repository was not created, or files were written")
	}
	// The operator gives the app access to it at the vendor, and continues.
	h.writer.Installs[0].Repos = append(h.writer.Installs[0].Repos, "operator/padaria")
	if code, body := h.send("POST", TasksPath+"/"+stopped.ID+"/continue", ""); code != http.StatusConflict || !strings.Contains(body, "needs write") {
		t.Fatalf("continuing with the access given back: %d %s", code, body)
	}
	h.raiseForTask()
	if code, body := h.send("POST", TasksPath+"/"+stopped.ID+"/continue", ""); code != 200 {
		t.Fatalf("continuing: %d %s", code, body)
	}
	done := h.finish(stopped.ID)
	creations := 0
	for _, call := range h.writer.Calls {
		if call == "POST /user/repos" {
			creations++
		}
	}
	if done.State != "done" || creations != 1 || h.vendor.Files["operator/padaria"] == "" {
		t.Fatalf("%+v, %d creations", done, creations)
	}
}

func TestTheWizardAsksWhetherTheNamesAreFree(t *testing.T) {
	h := wizard(t)
	ask := func(q string) map[string]struct {
		Free bool
		Why  string
	} {
		t.Helper()
		code, body, _ := h.call("GET", ProjectsCheckPath+"?"+q)
		var a map[string]struct {
			Free bool
			Why  string
		}
		if code != 200 || json.Unmarshal([]byte(body), &a) != nil {
			t.Fatalf("%s: %d %s", q, code, body)
		}
		return a
	}
	a := ask("name=padaria&owner=operator&repository=padaria")
	if !a["name"].Free || !a["repository"].Free {
		t.Fatalf("free names: %+v", a)
	}
	a = ask("name=loja&owner=operator&repository=notes")
	if a["name"].Free || !strings.Contains(a["name"].Why, "operator/loja") || a["repository"].Free || a["repository"].Why == "" {
		t.Fatalf("taken names: %+v", a)
	}
	if a = ask("owner=operator&repository=a%20b"); a["repository"].Free || len(a) != 1 {
		t.Fatalf("a name that is not one: %+v", a)
	}
	for _, v := range []*githubtest.Vendor{h.vendor, h.writer} {
		for _, call := range v.Calls {
			if !strings.HasPrefix(call, "GET ") {
				t.Errorf("asking changed something: %s", call)
			}
		}
	}
}

func TestATaskIsLaidOutBeforeItStartsAndNothingIsTouched(t *testing.T) {
	h := wizard(t)
	calls := len(h.vendor.Calls)
	code, body := h.send("POST", TasksPath+"/plan", newProjectBody(t, "padaria", "padaria", nil))
	var p struct {
		Name, Project string
		Before        []struct{ What, Where, Cost string }
		Steps         []string
		Needs         []struct {
			Vendor string
			Write  bool
		}
	}
	if code != 200 || json.Unmarshal([]byte(body), &p) != nil {
		t.Fatalf("%d %s", code, body)
	}
	if p.Name != "New project" || p.Project != "padaria" || len(p.Steps) != 5 || len(p.Before) != 4 ||
		p.Before[0].Where != "GitHub · operator/padaria" || p.Before[0].Cost != "" {
		t.Fatalf("%+v", p)
	}
	if len(p.Needs) != 1 || p.Needs[0].Vendor != "github" || !p.Needs[0].Write {
		t.Fatalf("needs %+v", p.Needs)
	}
	if code, body := h.send("POST", TasksPath+"/plan", newProjectBody(t, "padaria", "padaria", func(f map[string]any) { f["version"] = 2 })); code != 400 || !strings.Contains(body, "not valid") {
		t.Fatalf("%d %s", code, body)
	}
	if len(h.vendor.Calls) != calls || len(h.writer.Calls) != 0 || len(h.tasks().Tasks) != 0 {
		t.Fatal("laying out touched something")
	}
	// What was shown stays with the task.
	h.raiseForTask()
	done := h.startNew(newProjectBody(t, "padaria", "padaria", nil))
	code, body, _ = h.call("GET", TasksPath+"/"+done.ID)
	if code != 200 || !strings.Contains(body, `"before":[{"what":"Create the repository, private`) {
		t.Fatalf("the task: %s", body)
	}
}
