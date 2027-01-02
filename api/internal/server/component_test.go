package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/automation"
	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
)

func addComponentBody(c newComponent) string {
	body, _ := json.Marshal(map[string]any{"kind": addComponentKind, "input": map[string]any{
		"owner": "operator", "name": "padaria", "project": "padaria", "component": c}})
	return string(body)
}

func changeComponentBody(component, kind string, was, will componentProperties) string {
	body, _ := json.Marshal(map[string]any{"kind": changeComponentKind, "input": map[string]any{
		"owner": "operator", "name": "padaria", "project": "padaria", "component": component, "kind": kind, "was": was, "will": will}})
	return string(body)
}

func job(name string) newComponent {
	return newComponent{Name: name, Kind: "job", Path: name, componentProperties: componentProperties{Version: "1.24", Schedule: "0 5 * * *"}}
}

func TestAComponentEntersTheFileAndNothingElseChanges(t *testing.T) {
	h := padaria(t)
	start := h.vendor.Files["operator/padaria"]
	site := newComponent{Name: "docs", Kind: "static", Path: "docs", componentProperties: componentProperties{Address: "path"}}
	service := newComponent{Name: "shop", Kind: "service", Path: "services/shop", componentProperties: componentProperties{Version: "1.24", Address: "none", Database: true}}
	onDemand := job("reports")
	onDemand.Schedule = ""
	for want, c := range map[string]newComponent{
		`{"name":"reports","kind":"job","stack":"go","version":"1.24","path":"reports","schedule":"0 5 * * *","database":"none"}`:                    job("reports"),
		`{"name":"reports","kind":"job","stack":"go","version":"1.24","path":"reports","schedule":null,"database":"none"}`:                           onDemand,
		`{"name":"docs","kind":"static","path":"docs","address":"path","public":false}`:                                                              site,
		`{"name":"shop","kind":"service","stack":"go","version":"1.24","path":"services/shop","address":"none","database":"project","public":false}`: service,
	} {
		got, err := withComponent([]byte(start), c)
		if err != nil || len(project.Check(got)) > 0 {
			t.Fatalf("%s: %v\n%s", c.Name, err, got)
		}
		_, _, all, _ := elements(got, "components")
		var flat strings.Builder
		_ = json.NewEncoder(&flat).Encode(all[len(all)-1].raw)
		if strings.TrimSpace(flat.String()) != want {
			t.Errorf("%s\nwant %s", flat.String(), want)
		}
		// Without it again, the file is the one it was.
		if back, err := withoutComponent(got, c.Name); err != nil || string(back) != start {
			t.Errorf("%s: %v\n%s", c.Name, err, back)
		}
	}
	web, second := job("web"), site
	second.Address = "main"
	inside := job("reports")
	inside.Path = "web/reports"
	for what, c := range map[string]newComponent{"already has the component web": web, "only one component may": second, "is inside the folder": inside} {
		if _, err := withComponent([]byte(start), c); err == nil || !strings.Contains(err.Error(), what) {
			t.Errorf("%s: %v", what, err)
		}
	}
	none := strings.Replace(strings.ReplaceAll(strings.ReplaceAll(start, `"database": "project"`, `"database": "none"`), "\"database\": {\n        \"instance\": \"shared\"\n      }", `"database": null`), "\"database\": {\n    \"provider\": \"gcp-cloud-sql\"\n  }", `"database": null`, 1)
	if _, err := withComponent([]byte(none), service); err == nil || !strings.Contains(err.Error(), "has no database") {
		t.Errorf("a database the project has not: %v", err)
	}
}

// Where each component is in one line, the new one is too.
func TestAComponentIsWrittenAsTheOthersAre(t *testing.T) {
	file := []byte("{\n  \"database\": null,\n  \"components\": [\n    { \"name\": \"web\" }\n  ]\n}\n")
	start, _, list, err := elements(file, "components")
	if err != nil {
		t.Fatal(err)
	}
	got, err := withElement(file, start, list, []byte(`{"name":"a \"b: {c,","schedule":null,"o":{}}`))
	want := "{\n  \"database\": null,\n  \"components\": [\n    { \"name\": \"web\" },\n    { \"name\": \"a \\\"b: {c,\", \"schedule\": null, \"o\": {} }\n  ]\n}\n"
	if err != nil || string(got) != want {
		t.Errorf("%v\n%s", err, got)
	}
}

// The pull request brings what makes its tests pass: the tests of the
// component and its first files. What publishes it does not come yet: in the
// cloud there is nothing to publish to.
func TestAComponentIsAddedWithItsFirstFiles(t *testing.T) {
	h := initializer(t)
	publish := automation.PublishPath("dev")
	h.vendor.Written["operator/padaria"][publish] = "name: Publish dev\n"
	h.writer.Written["operator/padaria"][publish] = "name: Publish dev\n"
	body := addComponentBody(job("reports"))
	code, said := h.send("POST", TasksPath+"/plan", body)
	for _, want := range []string{"Write the component reports in the project file", "the folder reports", "its tests", "Nothing is made in the cloud", `\"Apply the change\"`} {
		if code != 200 || !strings.Contains(said, want) {
			t.Errorf("no %q: %d %s", want, code, said)
		}
	}
	h.raiseForTask()
	wrote := len(h.cloud.Writes)
	done := h.startNew(body)
	if done.State != "done" || done.Name != "Add the component reports" || len(done.Steps) != 4 {
		t.Fatalf("%+v", done)
	}
	branch := h.writer.Branches["operator/padaria"][addComponentBranch+"reports-"+done.ID]
	for path, want := range map[string]string{
		repository.ProjectFilePath: `"name": "reports"`, automation.TestsPath: "  reports:\n", "reports/main.go": "package main", "reports/go.mod": "go 1.24", "reports/Dockerfile": "FROM",
	} {
		if !strings.Contains(branch[path], want) {
			t.Errorf("%s: %q", path, branch[path])
		}
	}
	if branch[publish] != "name: Publish dev\n" {
		t.Errorf("what publishes changed: %s", branch[publish])
	}
	if len(h.cloud.Writes) != wrote {
		t.Error("something was done in the cloud")
	}
}

// Code that is there is never written over.
func TestAComponentWithCodeKeepsIt(t *testing.T) {
	h := padaria(t)
	for _, files := range []map[string]map[string]string{h.vendor.Written, h.writer.Written} {
		files["operator/padaria"]["reports/Dockerfile"] = "FROM mine\n"
	}
	h.raiseForTask()
	done := h.startNew(addComponentBody(job("reports")))
	branch := h.writer.Branches["operator/padaria"][addComponentBranch+"reports-"+done.ID]
	if _, has := branch["reports/main.go"]; done.State != "done" || has || branch["reports/Dockerfile"] != "FROM mine\n" {
		t.Fatalf("%+v\n%v", done, branch)
	}
}

func TestWhatIsNotAComponentIsRefused(t *testing.T) {
	h := padaria(t)
	with := func(change func(*newComponent)) string {
		c := job("reports")
		change(&c)
		return addComponentBody(c)
	}
	for what, body := range map[string]string{
		"name of a component": with(func(c *newComponent) { c.Name = "dev" }),
		"kind":                with(func(c *newComponent) { c.Kind = "app" }),
		"no address":          with(func(c *newComponent) { c.Address = "path" }),
		"folder":              with(func(c *newComponent) { c.Path = "../x" }),
		"version of Go":       with(func(c *newComponent) { c.Version = "x" }),
		"nothing changes":     changeComponentBody("web", "service", componentProperties{Version: "1.24"}, componentProperties{Version: "1.24"}),
		"has no schedule":     changeComponentBody("web", "service", componentProperties{Version: "1.24", Address: "main"}, componentProperties{Version: "1.24", Address: "main", Schedule: "0 5 * * *"}),
	} {
		if code, said := h.send("POST", TasksPath+"/plan", body); code != 400 || !strings.Contains(said, what) {
			t.Errorf("%s: %d %s", what, code, said)
		}
	}
}

func TestAComponentChangesAndTheRestOfTheFileDoesNot(t *testing.T) {
	h := padaria(t)
	start := h.vendor.Files["operator/padaria"]
	file := []byte(start)
	before := propertiesIn(t, file, "cleanup")
	after := before
	after.Schedule, after.Version = "", "1.25"
	got, err := changedComponent(file, "cleanup", "job", before, after)
	if err != nil || propertiesIn(t, got, "cleanup") != after {
		t.Fatalf("%v\n%s", err, got)
	}
	// And back, byte for byte.
	if back, err := changedComponent(got, "cleanup", "job", after, before); err != nil || string(back) != start {
		t.Fatalf("%v\n%s", err, back)
	}
	web := propertiesIn(t, file, "web")
	open := web
	open.Public = !web.Public
	if got, err := changedComponent(file, "web", "service", web, open); err != nil || propertiesIn(t, got, "web") != open {
		t.Fatalf("%v", err)
	}
	away := web
	away.Address = "none"
	for what, try := range map[string]func() error{
		"is not what was shown":            func() error { _, err := changedComponent(file, "web", "service", open, web); return err },
		"no longer has the component shop": func() error { _, err := changedComponent(file, "shop", "service", web, open); return err },
		"is not a job":                     func() error { _, err := changedComponent(file, "web", "job", web, open); return err },
		"leads nowhere": func() error {
			alone := file
			for _, name := range []string{"api", "help"} {
				if alone, err = withoutComponent(alone, name); err != nil {
					t.Fatal(err)
				}
			}
			_, err := changedComponent(alone, "web", "service", web, away)
			return err
		},
	} {
		if err := try(); err == nil || !strings.Contains(err.Error(), what) {
			t.Errorf("%s: %v", what, err)
		}
	}
}

func propertiesIn(t *testing.T, file []byte, component string) componentProperties {
	t.Helper()
	_, _, all, err := elements(file, "components")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range all {
		if has := componentOf(c.raw); has.Name == component {
			return has.componentProperties
		}
	}
	t.Fatal("no " + component)
	return componentProperties{}
}

func TestAComponentIsChangedByAPullRequest(t *testing.T) {
	h := padaria(t)
	was := propertiesIn(t, []byte(h.vendor.Files["operator/padaria"]), "cleanup")
	will := was
	will.Schedule, will.Version = "0 6 * * *", "1.25"
	body := changeComponentBody("cleanup", "job", was, will)
	code, said := h.send("POST", TasksPath+"/plan", body)
	for _, want := range []string{"Change 2 properties of cleanup in the project file", "the version of Go is 1.25", "it starts by itself at 0 6 * * *", "goes on as it is", "go.mod"} {
		if code != 200 || !strings.Contains(said, want) {
			t.Errorf("no %q: %d %s", want, code, said)
		}
	}
	h.raiseForTask()
	done := h.startNew(body)
	branch := h.writer.Branches["operator/padaria"][changeComponentBranch+"cleanup-"+done.ID]
	if done.State != "done" || done.Name != "Change the component cleanup" || propertiesIn(t, []byte(branch[repository.ProjectFilePath]), "cleanup") != will {
		t.Fatalf("%+v\n%v", done, branch)
	}
}
