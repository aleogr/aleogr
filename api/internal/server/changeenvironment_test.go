package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/automation"
	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
)

func changeEnvironmentBody(name string, was, will environmentProperties) string {
	body, _ := json.Marshal(map[string]any{"kind": changeEnvironmentKind, "input": map[string]any{
		"owner": "operator", "name": "padaria", "project": "padaria", "environment": name, "was": was, "will": will}})
	return string(body)
}

func TestAnEnvironmentChangesAndTheRestOfTheFileDoesNot(t *testing.T) {
	h := padaria(t)
	start := h.vendor.Written["operator/padaria"][repository.ProjectFilePath]
	fromDev, asks := environmentProperties{From: "dev"}, environmentProperties{From: "dev", Confirm: true}
	swap := func(file, environment, old, now string) string {
		at := strings.Index(file, `"name": "`+environment+`"`)
		// The fixture writes the keys by the alphabet: the alias comes before.
		if strings.Contains(old, "alias") && at >= 0 {
			at = strings.LastIndex(file[:at], old)
		}
		if at < 0 || !strings.Contains(file[at:], old) {
			t.Fatalf("no %q in %s", old, file)
		}
		return file[:at] + strings.Replace(file[at:], old, now, 1)
	}

	got, err := changedEnvironment([]byte(start), "uat", fromDev, asks)
	if want := swap(start, "uat", `"confirm": false`, `"confirm": true`); err != nil || string(got) != want {
		t.Fatalf("%v\n%s", err, got)
	}
	// On many lines, it stays on many, and comes back as it was asked.
	const in = "\n        "
	newest, err := changedEnvironment([]byte(start), "uat", fromDev, environmentProperties{})
	if want := swap(start, "uat", `{`+in+`"confirm": false,`+in+`"from": "dev",`+in+`"source": "promoted"`, `{`+in+`"source": "latest"`); err != nil || string(newest) != want {
		t.Fatalf("%v\n%s", err, newest)
	}
	again, err := changedEnvironment(newest, "uat", environmentProperties{}, asks)
	if want := swap(string(newest), "uat", `{`+in+`"source": "latest"`, `{`+in+`"source": "promoted",`+in+`"from": "dev",`+in+`"confirm": true`); err != nil || string(again) != want {
		t.Fatalf("%v\n%s", err, again)
	}
	// Written on one line, it stays on one line.
	var flat strings.Builder
	d := json.NewEncoder(&flat)
	if err := d.Encode(json.RawMessage(start)); err != nil {
		t.Fatal(err)
	}
	got, err = changedEnvironment([]byte(flat.String()), "uat", fromDev, environmentProperties{})
	if want := strings.Replace(flat.String(), `"versions":{"confirm":false,"from":"dev","source":"promoted"}`, `"versions":{"source":"latest"}`, 1); err != nil || string(got) != want || want == flat.String() {
		t.Fatalf("%v\n%s", err, got)
	}
	const spaced = `{"source": "promoted", "from": "dev", "confirm": true}`
	byHand := strings.Replace(flat.String(), `{"confirm":false,"from":"dev","source":"promoted"}`, strings.Replace(spaced, "true", "false", 1), 1)
	got, err = changedEnvironment([]byte(byHand), "uat", fromDev, asks)
	if err != nil || !strings.Contains(string(got), spaced) {
		t.Fatalf("%v\n%s", err, got)
	}

	for what, try := range map[string]struct {
		environment string
		was, will   environmentProperties
	}{
		"no longer has the environment gone": {"gone", fromDev, asks},
		"is not what was shown":              {"uat", asks, fromDev},
		"prd receives only promoted":         {"prd", environmentProperties{From: "uat", Confirm: true, Alias: true}, environmentProperties{From: "uat", Alias: true}},
		"make a loop":                        {"dev", environmentProperties{}, environmentProperties{From: "uat"}},
		"only one environment may have":      {"uat", fromDev, environmentProperties{From: "dev", Alias: true}},
		`"gone" is not an environment`:       {"uat", fromDev, environmentProperties{From: "gone"}},
	} {
		if _, err := changedEnvironment([]byte(start), try.environment, try.was, try.will); err == nil || !strings.Contains(err.Error(), what) {
			t.Errorf("%s: %v", what, err)
		}
	}
	// The alias leaves one, and then the other may take it.
	free, err := changedEnvironment([]byte(start), "prd", environmentProperties{From: "uat", Confirm: true, Alias: true}, environmentProperties{From: "uat", Confirm: true})
	if err != nil || string(free) != swap(start, "prd", `"alias": true`, `"alias": false`) {
		t.Fatalf("%v\n%s", err, free)
	}
	if got, err := changedEnvironment(free, "uat", fromDev, environmentProperties{From: "dev", Alias: true}); err != nil || string(got) != swap(string(free), "uat", `"alias": false`, `"alias": true`) {
		t.Fatalf("%v\n%s", err, got)
	}
}

// The change is a pull request, and nothing else: the plan says what stays
// to be done in the cloud.
func TestAnEnvironmentIsChangedByAPullRequest(t *testing.T) {
	h := padaria(t)
	before := h.vendor.Written["operator/padaria"][repository.ProjectFilePath]
	fromDev := environmentProperties{From: "dev"}
	plan := func(body string, code int, wants ...string) {
		t.Helper()
		got, said := h.send("POST", TasksPath+"/plan", body)
		for _, want := range wants {
			if got != code || !strings.Contains(said, want) {
				t.Errorf("no %q: %d %s", want, got, said)
			}
		}
	}
	asks := changeEnvironmentBody("uat", fromDev, environmentProperties{From: "dev", Confirm: true})
	plan(asks, 200, "Change 1 property of uat in the project file", "each promotion to it asks for a yes of its own", "Nothing changes in the cloud", `"environment":"uat"`)
	plan(changeEnvironmentBody("uat", fromDev, environmentProperties{Alias: true}), 200, "Change 2 properties of uat", "it always runs the newest version", "the clean alias is marked for it",
		`\"Initialize\" or \"Initialize again\"`, "the address of the clean alias is not made yet")
	plan(changeEnvironmentBody("dev", environmentProperties{}, environmentProperties{From: "uat"}), 200, "it receives a version when you promote one from uat", automation.PublishPath("dev"), "goes on running")
	plan(changeEnvironmentBody("uat", fromDev, fromDev), 400, "nothing changes")
	plan(changeEnvironmentBody("uat", fromDev, environmentProperties{From: "uat"}), 400, "itself")
	plan(changeEnvironmentBody("uat", fromDev, environmentProperties{Confirm: true}), 400, "nothing to ask")
	plan(changeEnvironmentBody("uat", fromDev, environmentProperties{From: "a-b"}), 400, "versions come from")
	plan(changeEnvironmentBody("prd", environmentProperties{From: "uat", Confirm: true}, environmentProperties{From: "uat"}), 400, "prd")

	h.raiseForTask()
	done := h.startNew(asks)
	if done.State != "done" || done.Name != "Change the environment uat" || len(done.Steps) != 4 {
		t.Fatalf("the task: %+v", done)
	}
	pulls := h.writer.Pulls["operator/padaria"]
	branch := changeEnvironmentBranch + "uat-" + done.ID
	if len(pulls) != 1 || pulls[0].Head != branch || h.vendor.Written["operator/padaria"][repository.ProjectFilePath] != before {
		t.Fatalf("%+v", pulls)
	}
	file := []byte(h.writer.Branches["operator/padaria"][branch][repository.ProjectFilePath])
	if len(project.Check(file)) > 0 || string(file) == before {
		t.Fatalf("%s", file)
	}
}

// One that stops running the newest version stops being published to: its
// workflow leaves with the same pull request.
func TestAnEnvironmentThatIsPromotedLosesItsWorkflow(t *testing.T) {
	h := padaria(t)
	path := automation.PublishPath("uat")
	file, err := changedEnvironment([]byte(h.vendor.Written["operator/padaria"][repository.ProjectFilePath]), "uat", environmentProperties{From: "dev"}, environmentProperties{})
	if err != nil {
		t.Fatal(err)
	}
	h.vendor.Files["operator/padaria"] = string(file)
	h.vendor.Written["operator/padaria"][path] = "name: Publish uat\n"
	h.writer.Written["operator/padaria"][path] = "name: Publish uat\n"
	h.raiseForTask()
	done := h.startNew(changeEnvironmentBody("uat", environmentProperties{}, environmentProperties{From: "dev"}))
	if done.State != "done" {
		t.Fatalf("%+v", done)
	}
	branch := h.writer.Branches["operator/padaria"][changeEnvironmentBranch+"uat-"+done.ID]
	if _, has := branch[path]; has || branch[repository.ProjectFilePath] == "" {
		t.Fatalf("the workflow stays: %v", branch)
	}
}
