package server

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
)

func addTenantBody(environment, tenant string) string {
	body, _ := json.Marshal(map[string]any{"kind": addTenantKind,
		"input": map[string]any{"owner": "operator", "name": "padaria", "project": "padaria", "environment": environment, "tenant": tenant}})
	return string(body)
}

type tenantsOf struct {
	Environments []struct {
		Name    string
		Tenants []struct{ Name, Services, Database, Versions string }
	}
}

// A tenant is only written in the project file, in a pull request: the
// main line is not written and the cloud is not touched.
func TestATenantIsAddedByAPullRequest(t *testing.T) {
	h := padaria(t)
	before := h.vendor.Written["operator/padaria"][repository.ProjectFilePath]
	main := len(h.writer.Commits["operator/padaria"])

	code, body := h.send("POST", TasksPath+"/plan", addTenantBody("dev", "acme"))
	if code != 200 || !strings.Contains(body, "Write the tenant acme in the environment dev") || !strings.Contains(body, "Nothing is made in the cloud") ||
		!strings.Contains(body, "merging also publishes the main line again") || !strings.Contains(body, `"environment":"dev"`) {
		t.Fatalf("%d %s", code, body)
	}
	for _, bad := range []string{"", "ac", "Acme", "acme-x", "1acme", "uat", "prd", "dev", strings.Repeat("a", 15)} {
		if code, body := h.send("POST", TasksPath+"/plan", addTenantBody("dev", bad)); code != 400 || !strings.Contains(body, "not the name of a tenant") {
			t.Fatalf("%q: %d %s", bad, code, body)
		}
	}

	h.raiseForTask()
	done := h.startNew(addTenantBody("dev", "acme"))
	if done.State != "done" || done.Name != "Add the tenant acme" || done.Project != "padaria" || len(done.Steps) != 4 {
		t.Fatalf("the task: %+v", done)
	}
	branch := tenantBranch + "dev-acme-" + done.ID
	pulls := h.writer.Pulls["operator/padaria"]
	if len(pulls) != 1 || pulls[0].Head != branch || pulls[0].Base != "main" || pulls[0].Title != "Add the tenant acme to dev" || !strings.Contains(pulls[0].Body, "Nothing is made in the cloud by this") {
		t.Fatalf("pull requests %+v", pulls)
	}
	if len(h.writer.Commits["operator/padaria"]) != main || h.vendor.Written["operator/padaria"][repository.ProjectFilePath] != before {
		t.Fatal("the main line was written")
	}
	file := h.writer.Branches["operator/padaria"][branch][repository.ProjectFilePath]
	if problems := project.Check([]byte(file)); len(problems) > 0 {
		t.Fatalf("the file proposed is not valid: %+v", problems)
	}
	var got tenantsOf
	if err := json.Unmarshal([]byte(file), &got); err != nil || len(got.Environments[0].Tenants) != 1 || got.Environments[0].Tenants[0].Name != "acme" ||
		got.Environments[0].Tenants[0].Services != "shared" || got.Environments[0].Tenants[0].Versions != "system" {
		t.Fatalf("%v %+v", err, got)
	}
}

func TestATenantThatDoesNotFitIsNotWritten(t *testing.T) {
	h := padaria(t)
	h.raiseForTask()
	code, body := h.send("POST", TasksPath, addTenantBody("uat2", "acme"))
	var m madeTask
	if code != 201 || json.Unmarshal([]byte(body), &m) != nil {
		t.Fatalf("%d %s", code, body)
	}
	if done := h.finish(m.ID); done.State == "done" || !strings.Contains(done.Steps[0].Detail, "no environment uat2") {
		t.Fatalf("the task: %+v", done)
	}
	if len(h.writer.Pulls["operator/padaria"]) != 0 || len(h.writer.Branches["operator/padaria"]) != 0 {
		t.Fatal("something was written")
	}
}

// Added one after the other, each stands after the last, in its own
// environment, and what was there stays byte for byte. The tenth does not
// fit in a closed environment.
func TestTenantsAreAddedOneAfterTheOther(t *testing.T) {
	h := padaria(t)
	start := h.vendor.Written["operator/padaria"][repository.ProjectFilePath]
	flat, _ := json.Marshal(json.RawMessage(start))
	tabs := strings.ReplaceAll(start, "  ", "\t")
	for name, shape := range map[string]string{"by the console": start, "on one line": string(flat), "tabs": tabs} {
		file := []byte(shape)
		for i := 1; i <= maxTenants; i++ {
			tenant := "tenant" + strconv.Itoa(i)
			next, err := withTenant(file, "dev", tenant)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			at := strings.Index(string(next), `{"name": "`+tenant+`"`)
			length := strings.Index(string(next)[at:], "}") + 1
			// Taken out again, with what sets it apart, the file is the one before.
			squeeze := func(s string) string {
				return strings.ReplaceAll(strings.NewReplacer(" ", "", "\n", "", "\t", "").Replace(s), ",]", "]")
			}
			if at < 0 || squeeze(string(next[:at])+string(next[at+length:])) != squeeze(string(file)) {
				t.Fatalf("%s: the file changed elsewhere:\n%s", name, next)
			}
			if name == "on one line" && strings.Contains(string(next), "\n") {
				t.Fatal("it does not stay on one line")
			}
			file = next
		}
		var got tenantsOf
		if err := json.Unmarshal(file, &got); err != nil || len(got.Environments[0].Tenants) != maxTenants || got.Environments[0].Tenants[8].Name != "tenant9" {
			t.Fatalf("%s: %v %+v", name, err, got)
		}
		if name == "by the console" && !strings.Contains(string(file), "\"system\"},\n        {\"name\": \"tenant9\"") {
			t.Fatalf("not one on each line:\n%s", file)
		}
		if _, err := withTenant(file, "dev", "tenant5"); err == nil || !strings.Contains(err.Error(), "already has the tenant") {
			t.Fatalf("%v", err)
		}
		if _, err := withTenant(file, "dev", "onemore"); err == nil || !strings.Contains(err.Error(), "already has 9 tenants") {
			t.Fatalf("%v", err)
		}
	}
}

// The name of a component is an address already.
func TestATenantDoesNotTakeTheNameOfAComponent(t *testing.T) {
	h := padaria(t)
	file := h.vendor.Written["operator/padaria"][repository.ProjectFilePath]
	var has struct{ Components []struct{ Name string } }
	_ = json.Unmarshal([]byte(file), &has)
	if _, err := withTenant([]byte(file), "dev", has.Components[0].Name); err == nil || !strings.Contains(err.Error(), "is the name of a component") {
		t.Fatalf("%v", err)
	}
}
