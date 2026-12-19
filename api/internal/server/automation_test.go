package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/automation"
)

const automationOfPadaria = RepositoriesPath + "/operator/padaria/automation"

type automationGot struct {
	Pieces []struct{ Key, Environment, Component, Kind, Stack, Path, State, Pinned string }
	Cloud  bool
	Commit string
	Paths  []string
	// Proposed is nil when nothing waits.
	Proposed *struct{ Branch, Name, Link, Task string }
	Problem  string
}

func (h *hosted) automation() automationGot {
	h.t.Helper()
	code, body, _ := h.call("GET", automationOfPadaria)
	var got automationGot
	if code != 200 || json.Unmarshal([]byte(body), &got) != nil {
		h.t.Fatalf("automation: %d %s", code, body)
	}
	return got
}

func automationBody(paths ...string) string {
	body, _ := json.Marshal(map[string]any{"kind": automationKind,
		"input": map[string]any{"owner": "operator", "name": "padaria", "project": "padaria", "paths": paths}})
	return string(body)
}

// padaria is a console with a project the wizard has just created.
func padaria(t *testing.T) *hosted {
	h := wizard(t)
	h.raiseForTask()
	if done := h.startNew(newProjectBody(t, "padaria", "padaria", nil)); done.State != "done" {
		t.Fatalf("the wizard: %+v", done)
	}
	return h
}

// forget takes files off the main line, as if they had never been written.
func (h *hosted) forget(paths ...string) {
	for _, p := range paths {
		delete(h.vendor.Written["operator/padaria"], p)
		delete(h.writer.Written["operator/padaria"], p)
	}
}

func TestANewProjectIsBornWithItsAutomation(t *testing.T) {
	h := padaria(t)
	got := h.automation()
	if len(got.Paths) != 0 || got.Proposed != nil || got.Problem != "" || got.Commit != automation.Commit || len(got.Pieces) != 7 {
		t.Fatalf("%+v", got)
	}
	if p := got.Pieces[0]; p.Key != "tests" || p.State != "current" || p.Pinned != automation.Commit || p.Path != automation.TestsPath {
		t.Errorf("tests: %+v", p)
	}
	if p := got.Pieces[1]; p.Key != "container" || p.State != "present" {
		t.Errorf("container: %+v", p)
	}
	for _, p := range got.Pieces[2:] {
		if p.Key != "component" || p.State != "present" || p.Component == "" || p.Kind == "" {
			t.Errorf("component: %+v", p)
		}
	}
	tests := h.vendor.Written["operator/padaria"][automation.TestsPath]
	if !strings.Contains(tests, "  worker:\n    uses: aleogr/aleogr/.github/workflows/project-go.yml@"+automation.Commit) {
		t.Errorf("tests:\n%s", tests)
	}
	// Nothing to propose is said before a task is laid out.
	if code, body := h.send("POST", TasksPath+"/plan", automationBody()); code != 400 || !strings.Contains(body, "nothing to propose") {
		t.Fatalf("%d %s", code, body)
	}
}

func TestWhatIsMissingIsProposedInAPullRequest(t *testing.T) {
	h := padaria(t)
	h.forget(automation.TestsPath, "api/Dockerfile")
	main := len(h.writer.Commits["operator/padaria"])
	got := h.automation()
	if strings.Join(got.Paths, " ") != ".github/workflows/tests.yml api/Dockerfile" || got.Proposed != nil {
		t.Fatalf("%+v", got)
	}
	if got.Pieces[0].State != "missing" || got.Pieces[3].Component != "api" || got.Pieces[3].State != "missing" || got.Pieces[2].State != "present" {
		t.Fatalf("pieces %+v", got.Pieces)
	}

	code, body := h.send("POST", TasksPath+"/plan", automationBody(got.Paths...))
	if code != 200 || !strings.Contains(body, `"what":"Write api/Dockerfile","where":"GitHub · operator/padaria, a new branch"`) ||
		!strings.Contains(body, "Open a pull request to the main line") || !strings.Contains(body, `"project":"padaria"`) {
		t.Fatalf("%d %s", code, body)
	}
	for _, bad := range []string{automationBody("../x"), automationBody("a", "a"), automationBody(".git/config"), automationBody("/etc")} {
		if code, body := h.send("POST", TasksPath+"/plan", bad); code != 400 {
			t.Fatalf("laid out %s: %d %s", bad, code, body)
		}
	}

	h.raiseForTask()
	done := h.startNew(automationBody(got.Paths...))
	if done.State != "done" || done.Name != "Propose the automation" || done.Project != "padaria" || len(done.Steps) != 5 {
		t.Fatalf("the task: %+v", done)
	}
	branch := automationBranch + done.ID
	pulls := h.writer.Pulls["operator/padaria"]
	if len(pulls) != 1 || pulls[0].Head != branch || pulls[0].Base != "main" || !strings.Contains(pulls[0].Body, "- `api/Dockerfile`") ||
		!strings.Contains(pulls[0].Body, automation.Commit) {
		t.Fatalf("pull requests %+v", pulls)
	}
	if len(h.writer.Commits["operator/padaria"]) != main || h.writer.Written["operator/padaria"]["api/Dockerfile"] != "" {
		t.Fatal("the main line was written")
	}
	files := h.writer.Branches["operator/padaria"][branch]
	if !strings.Contains(files["api/Dockerfile"], "FROM golang:") || !strings.Contains(files[automation.TestsPath], "name: Tests") {
		t.Fatalf("the branch has %v", files)
	}
	var made []string
	for _, s := range done.Steps {
		for _, m := range s.Made {
			made = append(made, m.Kind+" "+m.Name)
		}
	}
	if got := strings.Join(made, ", "); got != "branch "+branch+", file .github/workflows/tests.yml, file api/Dockerfile, pull request Pull request #12" {
		t.Fatalf("made: %s", got)
	}

	// The Project screen says it waits, with the pull request of the task.
	after := h.automation()
	if after.Proposed == nil || after.Proposed.Branch != branch || after.Proposed.Name != "Pull request #12" ||
		!strings.HasSuffix(after.Proposed.Link, "/operator/padaria/pull/12") || after.Proposed.Task != done.ID || len(after.Paths) != 2 {
		t.Fatalf("after: %+v", after.Proposed)
	}
	// A branch that does not bring everything that is missing is no answer.
	delete(h.vendor.Branches["operator/padaria"][branch], "api/Dockerfile")
	if later := h.automation(); later.Proposed != nil || len(later.Paths) != 2 {
		t.Fatalf("later: %+v", later)
	}
}

func TestAProposalIsOnlyOfWhatWasShown(t *testing.T) {
	h := padaria(t)
	h.forget(automation.TestsPath)
	h.raiseForTask()
	// The screen showed one more file than is missing now.
	stopped := h.startNew(automationBody(".github/workflows/tests.yml", "api/Dockerfile"))
	if stopped.State != "stopped" || stopped.At != 0 || !strings.Contains(stopped.Steps[0].Detail, "changed since this was shown") {
		t.Fatalf("the task: %+v", stopped)
	}
	if len(h.writer.Branches["operator/padaria"]) != 0 || len(h.writer.Pulls["operator/padaria"]) != 0 {
		t.Fatal("something was written")
	}
	// Another project's name does not pass either.
	body := strings.Replace(automationBody(".github/workflows/tests.yml"), `"project":"padaria"`, `"project":"outra"`, 1)
	h.raiseForTask()
	if other := h.startNew(body); other.State != "stopped" || !strings.Contains(other.Steps[0].Detail, "not the repository of the project") {
		t.Fatalf("the task: %+v", other)
	}
}

func TestOlderTestsAreBehindAndAProjectWithoutPieceSaysSo(t *testing.T) {
	h := padaria(t)
	old := strings.ReplaceAll(h.vendor.Written["operator/padaria"][automation.TestsPath], automation.Commit, strings.Repeat("b", 40))
	h.vendor.Written["operator/padaria"][automation.TestsPath] = old
	got := h.automation()
	if p := got.Pieces[0]; p.State != "behind" || p.Pinned != strings.Repeat("b", 40) || strings.Join(got.Paths, " ") != automation.TestsPath {
		t.Fatalf("%+v", got)
	}
	h.vendor.Files["operator/padaria"] = strings.Replace(h.vendor.Files["operator/padaria"], `"name": "padaria"`, `"name": "Not Valid"`, 1)
	if got := h.automation(); got.Problem == "" || len(got.Pieces) != 0 {
		t.Fatalf("%+v", got)
	}
}
