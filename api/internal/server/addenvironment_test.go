package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
)

// addEnvironmentBody asks for an environment as the screen does; each pair
// after the name changes one property.
func addEnvironmentBody(name string, more ...any) string {
	input := map[string]any{"owner": "operator", "name": "padaria", "project": "padaria", "environment": name, "region": "us-central1", "from": "dev", "confirm": false, "alias": false}
	for i := 0; i+1 < len(more); i += 2 {
		input[more[i].(string)] = more[i+1]
	}
	body, _ := json.Marshal(map[string]any{"kind": addEnvironmentKind, "input": input})
	return string(body)
}

func envAsked(name string) addEnvironmentInput {
	return addEnvironmentInput{Environment: name, Region: "us-central1", From: "dev"}
}

// One more environment is only written in the project file, in a pull
// request: the main line is not written and the cloud is not touched.
func TestAnEnvironmentIsAddedByAPullRequest(t *testing.T) {
	h := wizard(t)
	h.raiseForTask()
	onlyDev := func(file map[string]any) { file["environments"] = file["environments"].([]any)[:1] }
	if done := h.startNew(newProjectBody(t, "padaria", "padaria", onlyDev)); done.State != "done" {
		t.Fatalf("the wizard: %+v", done)
	}
	before := h.vendor.Written["operator/padaria"][repository.ProjectFilePath]
	main := len(h.writer.Commits["operator/padaria"])

	demo := addEnvironmentBody("demo", "confirm", true, "alias", true)
	code, body := h.send("POST", TasksPath+"/plan", demo)
	for _, want := range []string{"Write the environment demo in the project file", "in us-central1", "it receives a version when you promote one from dev, and asks for a yes of its own",
		"the clean alias is marked for it", "Nothing is made in the cloud", "merging also publishes the main line again", `"environment":"demo"`} {
		if code != 200 || !strings.Contains(body, want) {
			t.Fatalf("no %q: %d %s", want, code, body)
		}
	}
	for what, bad := range map[string]string{
		"comes with":     addEnvironmentBody("prd"),
		"name of an env": addEnvironmentBody("remove"),
		"a region":       addEnvironmentBody("demo", "region", "here"),
		"from":           addEnvironmentBody("demo", "from", "a-b"),
		"itself":         addEnvironmentBody("demo", "from", "demo"),
		"nothing to ask": addEnvironmentBody("demo", "from", "", "confirm", true),
	} {
		if code, body := h.send("POST", TasksPath+"/plan", bad); code != 400 || !strings.Contains(body, what) {
			t.Fatalf("%s: %d %s", what, code, body)
		}
	}

	h.raiseForTask()
	done := h.startNew(demo)
	if done.State != "done" || done.Name != "Add the environment demo" || done.Project != "padaria" || len(done.Steps) != 4 {
		t.Fatalf("the task: %+v", done)
	}
	branch := environmentBranch + "demo-" + done.ID
	pulls := h.writer.Pulls["operator/padaria"]
	if len(pulls) != 1 || pulls[0].Head != branch || pulls[0].Base != "main" || !strings.Contains(pulls[0].Body, "Nothing is made in the cloud by this. ") {
		t.Fatalf("pull requests %+v", pulls)
	}
	if len(h.writer.Commits["operator/padaria"]) != main || h.vendor.Written["operator/padaria"][repository.ProjectFilePath] != before {
		t.Fatal("the main line was written")
	}
	file := h.writer.Branches["operator/padaria"][branch][repository.ProjectFilePath]
	if problems := project.Check([]byte(file)); len(problems) > 0 {
		t.Fatalf("the file proposed is not valid: %+v", problems)
	}
	// Everything that was there stays byte for byte; the environment comes
	// last, with what was asked, closed and with no tenant.
	cut := strings.LastIndex(before, "\n  ]")
	if cut < 0 || !strings.HasPrefix(file, before[:cut]) || !strings.HasSuffix(file, before[cut:]) {
		t.Fatalf("the file changed elsewhere:\n%s", file)
	}
	var got struct {
		Environments []struct {
			Name, Region, Access string
			Versions             struct {
				Source, From string
				Confirm      *bool
			}
			Database json.RawMessage
			Address  struct{ Kind string }
			Alias    bool
			Tenants  []any
		}
	}
	if err := json.Unmarshal([]byte(file), &got); err != nil || len(got.Environments) != 2 {
		t.Fatalf("%v %+v", err, got)
	}
	made := got.Environments[1]
	if made.Name != "demo" || made.Region != "us-central1" || string(made.Database) != string(got.Environments[0].Database) || made.Access != "closed" ||
		made.Versions.Source != "promoted" || made.Versions.From != "dev" || made.Versions.Confirm == nil || !*made.Versions.Confirm ||
		made.Address.Kind != "aleogr" || !made.Alias || made.Tenants == nil {
		t.Fatalf("demo: %+v", made)
	}
}

func TestAnEnvironmentThatIsThereIsNotAddedAgain(t *testing.T) {
	h := padaria(t)
	h.raiseForTask()
	code, body := h.send("POST", TasksPath, addEnvironmentBody("dev", "from", ""))
	var m madeTask
	if code != 201 || json.Unmarshal([]byte(body), &m) != nil {
		t.Fatalf("%d %s", code, body)
	}
	done := h.finish(m.ID)
	if done.State == "done" || !strings.Contains(done.Steps[0].Detail, "already has the environment dev") {
		t.Fatalf("the task: %+v", done)
	}
	if len(h.writer.Pulls["operator/padaria"]) != 0 || len(h.writer.Branches["operator/padaria"]) != 0 {
		t.Fatal("something was written")
	}
}

// A file written by hand keeps its own way of writing: the environment is
// put after the last one and nothing else changes.
func TestAFileWrittenByHandKeepsItsShape(t *testing.T) {
	h := padaria(t)
	var whole map[string]json.RawMessage
	if err := json.Unmarshal([]byte(h.vendor.Written["operator/padaria"][repository.ProjectFilePath]), &whole); err != nil {
		t.Fatal(err)
	}
	var environments []json.RawMessage
	_ = json.Unmarshal(whole["environments"], &environments)
	head, _ := json.Marshal(map[string]json.RawMessage{"name": whole["name"], "displayName": whole["displayName"], "test": whole["test"]})
	rest := map[string]json.RawMessage{}
	for k, v := range whole {
		if k != "name" && k != "displayName" && k != "test" && k != "environments" {
			rest[k] = v
		}
	}
	tail, _ := json.Marshal(rest)
	// Odd on purpose: keys out of order, the list on few lines, tabs.
	before := string(head[:len(head)-1]) + ",\n\t\"environments\": [\n\t\t" + string(environments[0]) + "\n\t],\n" + string(tail[1:]) + "\n"
	got, err := withEnvironment([]byte(before), envAsked("demo"))
	if err != nil {
		t.Fatal(err)
	}
	cut := strings.Index(before, "\n\t],")
	if !strings.HasPrefix(string(got), before[:cut]+",\n\t\t{\n\t\t  \"name\": \"demo\",") || !strings.HasSuffix(string(got), "\n\t\t}"+before[cut:]) {
		t.Fatalf("the file changed elsewhere:\n%s", got)
	}
	// On one line, it stays on one line.
	flat, _ := json.Marshal(json.RawMessage(before))
	got, err = withEnvironment(flat, envAsked("demo"))
	if err != nil || strings.Contains(string(got), "\n") || len(project.Check(got)) > 0 {
		t.Fatalf("%v\n%s", err, got)
	}
}

func TestAFileWithoutEnvironmentsTakesNone(t *testing.T) {
	file := []byte("{\n  \"z\": 1,\n  \"environments\": [],\n  \"a\": 2\n}\n")
	if _, err := withEnvironment(file, envAsked("demo")); err == nil || !strings.Contains(err.Error(), "no environments") {
		t.Fatalf("%v", err)
	}
	if _, err := withEnvironment([]byte("[]"), envAsked("demo")); err == nil {
		t.Fatal("a list was taken for a project file")
	}
}

// With a database the environment goes to the shared instance, which has a
// place in one region only; what the rules refuse is said by its name.
func TestAnEnvironmentFollowsTheProject(t *testing.T) {
	h := padaria(t)
	with := []byte(h.vendor.Written["operator/padaria"][repository.ProjectFilePath])
	before := strings.Count(string(with), "\"instance\": \"shared\"")
	var without map[string]any
	if err := json.Unmarshal(with, &without); err != nil || without["database"] == nil {
		t.Fatalf("%v %s", err, with)
	}
	without["database"] = nil
	for _, c := range without["components"].([]any) {
		if c := c.(map[string]any); c["database"] != nil {
			c["database"] = "none"
		}
	}
	for _, e := range without["environments"].([]any) {
		e := e.(map[string]any)
		e["database"] = nil
		for _, n := range e["tenants"].([]any) {
			n.(map[string]any)["database"] = "none"
		}
	}
	plain, _ := json.Marshal(without)
	if problems := project.Check(plain); len(problems) > 0 {
		t.Fatalf("%+v", problems)
	}
	got, err := withEnvironment(with, envAsked("demo"))
	if err != nil || strings.Count(string(got), "\"instance\": \"shared\"") != before+1 {
		t.Fatalf("%v\n%s", err, got)
	}
	far := envAsked("demo")
	far.Region = "southamerica-east1"
	if _, err := withEnvironment(with, far); err == nil || !strings.Contains(err.Error(), "us-central1") {
		t.Fatalf("%v", err)
	}
	if _, err := withEnvironment(plain, far); err != nil {
		t.Fatal(err)
	}
	newest := addEnvironmentInput{Environment: "other", Region: "us-central1"}
	if got, err := withEnvironment(plain, newest); err != nil || strings.Count(string(got), "\"source\":\"latest\"") != 2 {
		t.Fatalf("%v\n%s", err, got)
	}
	lost := envAsked("demo")
	lost.From = "gone"
	if _, err := withEnvironment(plain, lost); err == nil || !strings.Contains(err.Error(), "gone") {
		t.Fatalf("%v", err)
	}
	if _, err := withEnvironment(plain, envAsked("web")); err == nil || !strings.Contains(err.Error(), "name of a component") {
		t.Fatalf("%v", err)
	}
}
