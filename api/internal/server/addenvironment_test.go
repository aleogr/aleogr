package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
)

func addEnvironmentBody(template string) string {
	body, _ := json.Marshal(map[string]any{"kind": addEnvironmentKind,
		"input": map[string]any{"owner": "operator", "name": "padaria", "project": "padaria", "template": template}})
	return string(body)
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

	code, body := h.send("POST", TasksPath+"/plan", addEnvironmentBody("uat"))
	if code != 200 || !strings.Contains(body, "Write the environment uat in the project file") || !strings.Contains(body, "it receives a version when you promote one") ||
		!strings.Contains(body, "Nothing is made in the cloud") || !strings.Contains(body, "merging also publishes the main line again") || !strings.Contains(body, `"environment":"uat"`) {
		t.Fatalf("%d %s", code, body)
	}
	if code, body := h.send("POST", TasksPath+"/plan", addEnvironmentBody("prd")); code != 400 || !strings.Contains(body, "dev or uat") {
		t.Fatalf("%d %s", code, body)
	}

	h.raiseForTask()
	done := h.startNew(addEnvironmentBody("uat"))
	if done.State != "done" || done.Name != "Add the environment uat" || done.Project != "padaria" || len(done.Steps) != 4 {
		t.Fatalf("the task: %+v", done)
	}
	branch := environmentBranch + "uat-" + done.ID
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
	// last, with the region and the database of the one beside it.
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
	dev, uat := got.Environments[0], got.Environments[1]
	if uat.Name != "uat" || uat.Region != dev.Region || string(uat.Database) != string(dev.Database) || uat.Access != "closed" ||
		uat.Versions.Source != "promoted" || uat.Versions.From != "dev" || uat.Versions.Confirm == nil || *uat.Versions.Confirm ||
		uat.Address.Kind != "aleogr" || uat.Alias || uat.Tenants == nil {
		t.Fatalf("uat: %+v", uat)
	}
}

func TestAnEnvironmentThatIsThereIsNotAddedAgain(t *testing.T) {
	h := padaria(t)
	h.raiseForTask()
	code, body := h.send("POST", TasksPath, addEnvironmentBody("dev"))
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
	got, err := withEnvironment([]byte(before), "uat")
	if err != nil {
		t.Fatal(err)
	}
	cut := strings.Index(before, "\n\t],")
	if !strings.HasPrefix(string(got), before[:cut]+",\n\t\t{\n\t\t  \"name\": \"uat\",") || !strings.HasSuffix(string(got), "\n\t\t}"+before[cut:]) {
		t.Fatalf("the file changed elsewhere:\n%s", got)
	}
	// On one line, it stays on one line.
	flat, _ := json.Marshal(json.RawMessage(before))
	got, err = withEnvironment(flat, "uat")
	if err != nil || strings.Contains(string(got), "\n") || len(project.Check(got)) > 0 {
		t.Fatalf("%v\n%s", err, got)
	}
}

func TestAFileWithoutEnvironmentsTakesNone(t *testing.T) {
	file := []byte("{\n  \"z\": 1,\n  \"environments\": [],\n  \"a\": 2\n}\n")
	if _, err := withEnvironment(file, "uat"); err == nil || !strings.Contains(err.Error(), "no environments") {
		t.Fatalf("%v", err)
	}
	if _, err := withEnvironment([]byte("[]"), "uat"); err == nil {
		t.Fatal("a list was taken for a project file")
	}
}
