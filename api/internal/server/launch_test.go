package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
)

func launchBody(more ...any) string {
	input := map[string]any{"owner": "operator", "name": "padaria", "project": "padaria", "region": "us-central1", "from": "dev",
		"domain": "padaria.com.br", "instances": 1, "services": []string{"web", "api", "worker", "help"}, "database": true}
	for i := 0; i+1 < len(more); i += 2 {
		input[more[i].(string)] = more[i+1]
	}
	body, _ := json.Marshal(map[string]any{"kind": launchKind, "input": input})
	return string(body)
}

// inIncubation is padaria with dev alone: nothing launched yet.
func inIncubation(t *testing.T) *hosted {
	h := wizard(t)
	h.raiseForTask()
	if done := h.startNew(newProjectBody(t, "padaria", "padaria", func(file map[string]any) { file["environments"] = file["environments"].([]any)[:1] })); done.State != "done" {
		t.Fatalf("the wizard: %+v", done)
	}
	h.dns.Zones = map[string]string{"padaria.com.br": "active", "acme.com.br": "pending"}
	return h
}

// The first part of a launch writes prd in the project file, by a pull
// request, with what it costs each month shown before: expected, and at
// worst.
func TestALaunchStartsByTheProjectFile(t *testing.T) {
	h := inIncubation(t)
	code, body := h.send("POST", TasksPath+"/plan", launchBody("services", []string{"web"}, "database", false))
	var plan struct {
		Name    string
		Monthly []struct{ What, Cost, Worst string }
	}
	if code != 200 || json.Unmarshal([]byte(body), &plan) != nil || plan.Name != "Launch: prd in the project file" || len(plan.Monthly) != 3 {
		t.Fatalf("%d %s", code, body)
	}
	if m := plan.Monthly[0]; !strings.Contains(m.What, "web") || !strings.HasPrefix(m.Cost, "US$0.00") || !strings.Contains(m.Worst, "US$65") {
		t.Errorf("the service: %+v", m)
	}
	if m := plan.Monthly[2]; m.What != "Total" || m.Cost != "US$0.00" || !strings.Contains(m.Worst, "US$65, plus US$0.19 for each GiB sent") || !strings.Contains(m.Worst, "US$0.40 for each million visits") {
		t.Errorf("the total: %+v", m)
	}
	// Two services with two instances each, and a database of its own.
	_, body = h.send("POST", TasksPath+"/plan", launchBody("services", []string{"api", "web"}, "instances", 2))
	if json.Unmarshal([]byte(body), &plan) != nil || len(plan.Monthly) != 5 || !strings.Contains(plan.Monthly[2].What, "always on") ||
		!strings.Contains(plan.Monthly[2].Cost, "US$9.37") || plan.Monthly[4].Cost != "About US$9.37" || !strings.Contains(plan.Monthly[4].Worst, "US$271") {
		t.Fatalf("%s", body)
	}
	for what, bad := range map[string]string{
		"1 to 3":                 launchBody("instances", 0),
		"only the prices of":     launchBody("region", "southamerica-east1"),
		"not a domain":           launchBody("domain", "padaria"),
		"under the console's":    launchBody("domain", "padaria.aleogr.dev"),
		"versions come from":     launchBody("from", ""),
		"from itself":            launchBody("from", "prd"),
		"has no service to open": launchBody("services", []string{}),
	} {
		if code, body := h.send("POST", TasksPath+"/plan", bad); code != 400 || !strings.Contains(body, what) {
			t.Errorf("%s: %d %s", what, code, body)
		}
	}

	before := h.vendor.Written["operator/padaria"][repository.ProjectFilePath]
	h.raiseForTask()
	done := h.startNew(launchBody())
	if done.State != "done" || len(done.Steps) != 4 {
		t.Fatalf("the task: %+v", done)
	}
	if h.vendor.Written["operator/padaria"][repository.ProjectFilePath] != before {
		t.Fatal("the main line was written")
	}
	file := h.writer.Branches["operator/padaria"][launchBranch+"-"+done.ID][repository.ProjectFilePath]
	if problems := project.Check([]byte(file)); len(problems) > 0 {
		t.Fatalf("the file proposed is not valid: %+v", problems)
	}
	var got struct {
		Environments []struct {
			Name, Region, Access string
			Instances            int
			Versions             struct {
				Source, From string
				Confirm      bool
			}
			Database struct{ Instance string }
			Address  struct{ Kind, Domain string }
			Alias    bool
		}
	}
	if err := json.Unmarshal([]byte(file), &got); err != nil || len(got.Environments) != 2 {
		t.Fatalf("%v %s", err, file)
	}
	if p := got.Environments[1]; p.Name != "prd" || p.Region != "us-central1" || p.Access != "open" || p.Instances != 1 || p.Versions.Source != "promoted" ||
		p.Versions.From != "dev" || !p.Versions.Confirm || p.Database.Instance != "own" || p.Address.Kind != "own" || p.Address.Domain != "padaria.com.br" || p.Alias {
		t.Fatalf("prd: %+v", p)
	}
}

func TestALaunchStopsWhenItIsNotAsShown(t *testing.T) {
	for what, body := range map[string]string{
		"is not what was shown":              launchBody("services", []string{"web"}),
		"does not reach acme.org.br":         launchBody("domain", "acme.org.br"),
		"acme.com.br is not active":          launchBody("domain", "acme.com.br"),
		"not an environment of this project": launchBody("from", "uat"),
	} {
		h := inIncubation(t)
		h.raiseForTask()
		done := h.startNew(body)
		if done.State == "done" || !strings.Contains(done.Steps[0].Detail, what) || len(h.writer.Branches["operator/padaria"]) != 0 {
			t.Errorf("%s: %+v", what, done)
		}
	}
}

func TestTheOtherDomainsAreTold(t *testing.T) {
	h := newHosted(t)
	h.dns.Zones = map[string]string{"padaria.com.br": "pending"}
	code, body, _ := h.call("GET", DomainsPath)
	if code != 200 || !strings.Contains(body, `"domains":[{"name":"padaria.com.br","active":false}]`) {
		t.Fatalf("%d %s", code, body)
	}
	h.dns.NoZones = true
	if code, body, _ := h.call("GET", DomainsPath); code != 403 || !strings.Contains(body, "refused") {
		t.Fatalf("%d %s", code, body)
	}
}
