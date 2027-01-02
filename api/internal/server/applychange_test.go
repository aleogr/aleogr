package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
)

const padariaJobs = "/run.googleapis.com/v2/projects/" + padariaBox + "/locations/us-central1/jobs/"

// behind is what the screen is told the cloud does not have as the file
// says, as it is sent back.
func behind(t *testing.T, h *hosted) (string, environmentChanges) {
	t.Helper()
	code, body, _ := h.call("GET", ChangesPath+"?owner=operator&name=padaria&project=padaria&environment=dev")
	var raw struct{ Has json.RawMessage }
	var got struct{ Has environmentChanges }
	if code != 200 || json.Unmarshal([]byte(body), &raw) != nil || json.Unmarshal([]byte(body), &got) != nil {
		t.Fatalf("%d %s", code, body)
	}
	return string(raw.Has), got.Has
}

func applyBody(has string) string {
	return `{"kind":"apply change","input":{"owner":"operator","name":"padaria","project":"padaria","environment":"dev","has":` + has + `}}`
}

// rewrite changes the project file in the repository, as a merge does.
func rewrite(t *testing.T, h *hosted, change func(file []byte) ([]byte, error)) {
	t.Helper()
	out, err := change([]byte(h.vendor.Files["operator/padaria"]))
	if err != nil {
		t.Fatal(err)
	}
	h.vendor.Files["operator/padaria"] = string(out)
}

func altered(t *testing.T, h *hosted, component, kind string, change func(*componentProperties)) {
	t.Helper()
	rewrite(t, h, func(file []byte) ([]byte, error) {
		was := propertiesIn(t, file, component)
		will := was
		change(&will)
		return changedComponent(file, component, kind, was, will)
	})
}

func planOf(t *testing.T, h *hosted, body string) (out struct {
	Name, Cost, CostNote string
	Before               []struct{ What, Where, Cost string }
	Steps                []string
}) {
	t.Helper()
	code, said := h.send("POST", TasksPath+"/plan", body)
	if code != 200 || json.Unmarshal([]byte(said), &out) != nil {
		t.Fatalf("%d %s", code, said)
	}
	return out
}

func TestWhatTheCloudHasAsTheFileSaysIsNotAChange(t *testing.T) {
	h := initializer(t)
	if _, has := behind(t, h); has.Box != "" || len(has.Changes) != 0 {
		t.Errorf("not in the cloud: %+v", has)
	}
	if done := h.startTask(initializeWithDoor); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	has, got := behind(t, h)
	if got.Box != padariaBox || len(got.Changes) != 0 {
		t.Errorf("%s", has)
	}
	if code, said := h.send("POST", TasksPath+"/plan", applyBody(has)); code != 400 || !strings.Contains(said, "nothing to apply") {
		t.Errorf("%d %s", code, said)
	}
}

func TestANewComponentIsMadeAloneAndThenItsPublicationIsProposed(t *testing.T) {
	h := initializer(t)
	if done := h.startTask(initializeWithDoor); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	h.raiseForTask()
	// The publication of what is there, in the main line.
	if done := h.startNew(automationBody(h.automation().Paths...)); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	for _, files := range []map[string]map[string]string{h.vendor.Written, h.writer.Written} {
		for _, b := range h.writer.Branches["operator/padaria"] {
			for path, content := range b {
				if strings.Contains(path, "publish-dev") {
					files["operator/padaria"][path] = content
				}
			}
		}
	}
	rewrite(t, h, func(file []byte) ([]byte, error) {
		return withComponent(file, newComponent{Name: "docs", Kind: "static", Path: "docs", componentProperties: componentProperties{Address: "path"}})
	})
	if paths := h.automation().Paths; slices.ContainsFunc(paths, func(p string) bool { return strings.Contains(p, "publish-dev") }) {
		t.Errorf("published before it is in the cloud: %v", paths)
	}
	has, got := behind(t, h)
	if want := `[{program docs static site  } {path docs   /docs}]`; fmt.Sprint(got.Changes) != want {
		t.Fatalf("%v", got.Changes)
	}
	plan := planOf(t, h, applyBody(has))
	all := fmt.Sprint(plan.Before)
	if plan.Name != "Apply the change" || plan.Cost != "No cost" || len(plan.Before) != 2 || !strings.Contains(all, "Static site padaria-docs") || !strings.Contains(all, "/docs leads to padaria-docs") {
		t.Fatalf("%+v", plan)
	}
	wrote := len(h.cloud.Writes)
	if done := h.startTask(applyBody(has)); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	if h.cloud.Made(padariaRun+"padaria-docs") == nil {
		t.Error("it was not made")
	}
	for _, w := range h.cloud.Writes[wrote:] {
		if strings.Contains(w, "padaria-web") && !strings.HasSuffix(w, ":getIamPolicy") && !strings.HasSuffix(w, "IamPermissions") {
			t.Errorf("touched: %s", w)
		}
	}
	if who := fmt.Sprint(h.cloud.Made(padariaRun + "padaria-docs:policy")); !strings.Contains(who, "roles/run.developer") || !strings.Contains(who, "roles/run.invoker") {
		t.Errorf("who may use it: %s", who)
	}
	leads := standing(t, h, "docs")
	if !strings.Contains(leads, `"path":"/docs"`) || !strings.Contains(standing(t, h, "web"), `"path":"/"`) {
		t.Errorf("the address: %s", leads)
	}
	if _, got := behind(t, h); len(got.Changes) != 0 {
		t.Errorf("left: %v", got.Changes)
	}
	if paths := h.automation().Paths; !slices.Contains(paths, ".github/workflows/publish-dev.yml") {
		t.Errorf("its publication is not proposed: %v", paths)
	}
}

func TestTheAddressOfAComponentChanges(t *testing.T) {
	h := initializer(t)
	if done := h.startTask(initializeWithDoor); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	altered(t, h, "help", "static", func(p *componentProperties) { p.Address = "host" })
	altered(t, h, "worker", "service", func(p *componentProperties) { p.Address = "path" })
	has, got := behind(t, h)
	if want := `[{path help  /help } {path worker   /worker}]`; fmt.Sprint(got.Changes) != want {
		t.Fatalf("%v", got.Changes)
	}
	if said := fmt.Sprint(planOf(t, h, applyBody(has)).Before); !strings.Contains(said, "/help no longer leads to padaria-help") {
		t.Error(said)
	}
	if done := h.startTask(applyBody(has)); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	if strings.Contains(standing(t, h, "help"), `"path"`) || !strings.Contains(standing(t, h, "worker"), `"path":"/worker"`) {
		t.Error("the address did not change")
	}
}

func TestAScheduleComesChangesAndLeaves(t *testing.T) {
	h := initializer(t)
	if done := h.startTask(initializeWithDoor); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	set := func(when, want string) (plan struct {
		Name, Cost, CostNote string
		Before               []struct{ What, Where, Cost string }
		Steps                []string
	}) {
		t.Helper()
		altered(t, h, "cleanup", "job", func(p *componentProperties) { p.Schedule = when })
		has, got := behind(t, h)
		if fmt.Sprint(got.Changes) != want {
			t.Fatalf("%v", got.Changes)
		}
		plan = planOf(t, h, applyBody(has))
		if done := h.startTask(applyBody(has)); done.State != "done" {
			t.Fatalf("%+v", done)
		}
		if _, got := behind(t, h); len(got.Changes) != 0 {
			t.Errorf("left: %v", got.Changes)
		}
		return plan
	}
	at := padariaSchedules + "padaria-cleanup"
	if plan := set("0 5 * * *", "[{schedule cleanup  0 3 * * * 0 5 * * *}]"); plan.Cost != "No cost" || h.cloud.Made(at)["schedule"] != "0 5 * * *" {
		t.Errorf("%+v %v", plan, h.cloud.Made(at))
	}
	if plan := set("", "[{schedule cleanup  0 5 * * * }]"); plan.Cost != "No cost" || !strings.Contains(fmt.Sprint(plan.Before), "taken out") || h.cloud.Made(at) != nil {
		t.Errorf("%+v", plan)
	}
	if h.cloud.Made(padariaJobs+"padaria-cleanup") == nil {
		t.Error("the job left too")
	}
	// Past the free ones of the vendor, the cost shows first.
	h.elsewhere(3)
	if plan := set("0 6 * * *", "[{schedule cleanup   0 6 * * *}]"); plan.Cost != "US$0.10 a month" || plan.Before[0].Cost != "US$0.10 a month" {
		t.Errorf("%+v", plan)
	}
}

func TestAProgramEntersAndLeavesTheDatabase(t *testing.T) {
	h := withDatabase(t)
	h.elsewhere(1)
	if done := h.startTask(databaseBody); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	altered(t, h, "worker", "service", func(p *componentProperties) { p.Database = true })
	altered(t, h, "cleanup", "job", func(p *componentProperties) { p.Database = false })
	has, got := behind(t, h)
	got.Changes = slices.DeleteFunc(got.Changes, func(c change) bool { return c.What == "path" })
	if want := `[{database cleanup job yes } {database worker service  yes}]`; fmt.Sprint(got.Changes) != want {
		t.Fatalf("%v", got.Changes)
	}
	plan := planOf(t, h, applyBody(has))
	if said := fmt.Sprint(plan.Before); !strings.Contains(said, "the data stays") || !strings.Contains(plan.CostNote, "has to be on") {
		t.Errorf("%+v", plan)
	}
	if done := h.startTask(applyBody(has)); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	worker, _ := json.Marshal(h.cloud.Made(padariaRun + "padaria-worker")["template"])
	cleanup, _ := json.Marshal(h.cloud.Made(padariaJobs + "padaria-cleanup")["template"])
	if !strings.Contains(string(worker), "vpcAccess") || !strings.Contains(string(worker), "DATABASE_USER") || strings.Contains(string(cleanup), "vpcAccess") || strings.Contains(string(cleanup), "DATABASE_") ||
		!strings.Contains(string(cleanup), gcp.PlaceholderJob) {
		t.Errorf("%s\n%s", worker, cleanup)
	}
	if h.cloud.Made(sharedSQL+"/users/padaria-cleanup@"+padariaBox+".iam") != nil || h.cloud.Made(sharedSQL+"/users/padaria-worker@"+padariaBox+".iam") == nil || h.cloud.Made(sharedSQL+"/databases/padaria_dev_a4d2") == nil {
		t.Error("who signs in is not who the file says, or the data left")
	}
}

func TestAChangeThatIsNotAsShownIsNotApplied(t *testing.T) {
	h := initializer(t)
	if done := h.startTask(initializeWithDoor); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	altered(t, h, "cleanup", "job", func(p *componentProperties) { p.Schedule = "0 5 * * *" })
	has, _ := behind(t, h)
	altered(t, h, "cleanup", "job", func(p *componentProperties) { p.Schedule = "0 6 * * *" })
	wrote := len(h.cloud.Writes)
	done := h.startTask(applyBody(has))
	if done.State != "stopped" || !strings.Contains(fmt.Sprint(done.Steps), "no longer the same") || len(h.cloud.Writes) != wrote {
		t.Errorf("%+v", done)
	}
	for what, bad := range map[string]string{
		"box":      strings.Replace(has, padariaBox, "aleogr-dev-loja-a4d2", 1),
		"change":   strings.Replace(has, `"cleanup"`, `"../x"`, 1),
		"schedule": strings.Replace(has, "0 5 * * *", "now", 1),
	} {
		if code, said := h.send("POST", TasksPath+"/plan", applyBody(bad)); code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", what, code, said)
		}
	}
}

// marked says in the file which environment has the clean alias.
func marked(t *testing.T, h *hosted, environment string, on bool) {
	t.Helper()
	rewrite(t, h, func(file []byte) ([]byte, error) {
		_, _, all, err := elements(file, "environments")
		if err != nil {
			return nil, err
		}
		for _, e := range all {
			var said struct {
				Name  string
				Alias bool
			}
			if json.Unmarshal(e.raw, &said) == nil && said.Name == environment {
				old, new := fmt.Sprintf(`"alias": %t`, !on), fmt.Sprintf(`"alias": %t`, on)
				if said.Alias == on {
					return file, nil
				}
				if !strings.Contains(string(e.raw), old) {
					t.Fatalf("no alias in %s", e.raw)
				}
				return slices.Concat(file[:e.start], []byte(strings.Replace(string(e.raw), old, new, 1)), file[e.end:]), nil
			}
		}
		t.Fatalf("no environment %s", environment)
		return nil, nil
	})
}

func TestTheCleanAliasComesMovesAndLeaves(t *testing.T) {
	h := initializer(t)
	marked(t, h, "prd", false)
	if done := h.startTask(initializeWithDoor); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	marked(t, h, "dev", true)
	has, got := behind(t, h)
	if want := `[{alias    dev}]`; fmt.Sprint(got.Changes) != want {
		t.Fatalf("%v", got.Changes)
	}
	plan := planOf(t, h, applyBody(has))
	if plan.Cost != "No cost" || len(plan.Before) != 1 || plan.Before[0].Where != "Cloudflare" || !strings.Contains(plan.Before[0].What, "Address padaria, the clean alias: opens dev") || !strings.Contains(plan.Before[0].What, "the same guest list") {
		t.Fatalf("%+v", plan)
	}
	wrote := len(h.cloud.Writes)
	if done := h.startTask(applyBody(has)); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	if len(h.cloud.Writes) != wrote {
		t.Errorf("something was done in the cloud: %v", h.cloud.Writes[wrote:])
	}
	alias := "padaria.example.dev"
	h.door.See(func() {
		if h.door.Domains[alias] != "aleogr-dev-padaria" {
			t.Errorf("%v", h.door.Domains)
		}
	})
	if _, got := behind(t, h); len(got.Changes) != 0 {
		t.Errorf("left: %v", got.Changes)
	}

	// Another environment had it: the plan says so, and it is taken from it.
	h.door.See(func() {
		h.door.Scripts["aleogr-uat-padaria"] = h.door.Scripts["aleogr-dev-padaria"]
		h.door.Domains[alias] = "aleogr-uat-padaria"
		for _, a := range h.door.Apps {
			a["destinations"] = []any{map[string]any{"type": "public", "uri": "padaria-dev.example.dev"}}
		}
	})
	has, got = behind(t, h)
	if want := `[{alias   uat dev}]`; fmt.Sprint(got.Changes) != want {
		t.Fatalf("%v", got.Changes)
	}
	plan = planOf(t, h, applyBody(has))
	if !strings.Contains(plan.Before[0].What, "until now it opened uat") || !strings.Contains(fmt.Sprint(plan.Steps), "off the door of uat") {
		t.Errorf("%+v", plan)
	}
	if done := h.startTask(applyBody(has)); done.State != "done" {
		t.Fatalf("%+v", done)
	}

	marked(t, h, "dev", false)
	has, got = behind(t, h)
	if want := `[{alias   dev }]`; fmt.Sprint(got.Changes) != want {
		t.Fatalf("%v", got.Changes)
	}
	if plan := planOf(t, h, applyBody(has)); !strings.Contains(plan.Before[0].What, "no longer answers") {
		t.Errorf("%+v", plan)
	}
	if done := h.startTask(applyBody(has)); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	h.door.See(func() {
		if h.door.Domains[alias] != "" || h.door.Domains["padaria-dev.example.dev"] != "aleogr-dev-padaria" {
			t.Errorf("%v", h.door.Domains)
		}
	})
	for _, bad := range []string{`{"what":"alias","component":"","after":"uat"}`, `{"what":"alias","component":"","now":"uat"}`, `{"what":"alias","component":"web","after":"dev"}`, `{"what":"alias","component":"","now":"../x","after":"dev"}`} {
		body := `{"box":"` + padariaBox + `","region":"us-central1","changes":[` + bad + `]}`
		if code, said := h.send("POST", TasksPath+"/plan", applyBody(body)); code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", bad, code, said)
		}
	}
}
