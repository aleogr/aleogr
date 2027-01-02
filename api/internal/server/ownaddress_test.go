package server

import (
	"encoding/json"
	"strings"
	"testing"

	doortest "github.com/aleogr/aleogr/api/internal/door/cloudflare/cloudflaretest"
)

const (
	prdDoor = "aleogr-prd-padaria"
	prdPool = "/iam.googleapis.com/v1/projects/" + launchBox + "/locations/global/workloadIdentityPools/door/providers/access"
)

func ownBody(domain, reach string) string {
	return `{"kind":"` + ownAddressKind + `","input":{"owner":"operator","name":"padaria","project":"padaria","environment":"prd","domain":"` + domain + `","door":` + reach + `}}`
}

// domainOf is the domain the example is launched on.
func domainOf(t *testing.T, h *hosted) (string, string) {
	t.Helper()
	said := asInFile([]byte(h.vendor.Files["operator/padaria"]), "prd")
	reach, _ := json.Marshal(said.Reached)
	if said.Domain == "" || len(said.Reached) == 0 {
		t.Fatalf("the example has no address of its own: %+v", said)
	}
	return said.Domain, string(reach)
}

// readyForAddress is a launch whose box is there, on a domain with e-mail.
func readyForAddress(t *testing.T) (h *hosted, domain, body string) {
	h = toLaunch(t, false)
	if done := h.startTask(boxOfLaunch(1)); done.State != "done" {
		t.Fatalf("the box: %+v", done)
	}
	domain, reach := domainOf(t, h)
	h.dns.Zones = map[string]string{domain: "active"}
	h.dns.RecordOf(domain, "MX", domain, "mail.example.com")
	h.dns.RecordOf(domain, "TXT", domain, "v=spf1 -all")
	h.door.Zones[domain] = "active"
	return h, domain, ownBody(domain, reach)
}

func TestTheAddressOfALaunchIsMadeClosedOnTheDomainOfTheProject(t *testing.T) {
	h, domain, body := readyForAddress(t)
	code, answer := h.send("POST", TasksPath+"/plan", body)
	var plan struct {
		Name, Cost, Environment string
		Before                  []struct{ What, Where string }
		Steps                   []string
	}
	if code != 200 || json.Unmarshal([]byte(answer), &plan) != nil || plan.Name != "Make the address" || plan.Cost != "No cost" || plan.Environment != "prd" {
		t.Fatalf("%d %s", code, answer)
	}
	if !strings.Contains(plan.Before[0].What, "Address "+domain+": closed, with a guest list born with nobody on it") ||
		!strings.HasPrefix(plan.Steps[2], "Read the other records of "+domain) || !strings.HasSuffix(plan.Steps[len(plan.Steps)-1], "equal to before") {
		t.Errorf("plan: %+v", plan)
	}
	done := h.startTask(body)
	if done.State != "done" {
		t.Fatalf("the task: %+v", done)
	}
	h.door.See(func() {
		if h.door.Domains[domain] != prdDoor || len(h.door.Domains) != 1 || len(h.door.Apps) != 1 || h.door.Apps[0]["domain"] != domain {
			t.Fatalf("the door: %v %v", h.door.Domains, h.door.Apps)
		}
		if on, _ := h.door.Apps[0]["policies"].([]any); len(on) != 0 {
			t.Errorf("someone is on the list: %v", on)
		}
		if routes := h.door.Scripts[prdDoor].Bindings["ROUTES"]; !strings.Contains(routes, `"`+domain+`":[{"path":"/"`) {
			t.Errorf("leads to %s", routes)
		}
	})
	if h.cloud.Made(prdPool) == nil {
		t.Error("the services do not trust the guest list")
	}
	// What the records say is kept nowhere.
	if raw := h.own.Raw() + said(t, done); strings.Contains(raw, "spf1") || strings.Contains(raw, "mail.example.com") {
		t.Error("the task tells what the records say")
	}
	// Asked again, it ends with nothing more.
	if again := h.startTask(body); again.State != "done" {
		t.Fatalf("again: %+v", again)
	}
	h.door.See(func() {
		if len(h.door.Domains) != 1 || len(h.door.Apps) != 1 {
			t.Errorf("made twice: %v %v", h.door.Domains, h.door.Apps)
		}
	})
}

// Something that already answers at the domain is the operator's: it would
// stop being seen behind a guest list.
func TestADomainWhereSomethingAnswersIsNotTaken(t *testing.T) {
	h, domain, body := readyForAddress(t)
	h.dns.RecordOf(domain, "A", domain, "192.0.2.7")
	done := h.startTask(body)
	if done.State != "stopped" || !strings.Contains(said(t, done), "something already answers at "+domain) || h.door.Wrote() != 0 {
		t.Fatalf("%+v wrote %v", done, h.door.Calls)
	}
	// The record of the door itself is no obstacle.
	h.giveUp(done.ID)
	h.door.See(func() {
		h.door.Domains[domain] = prdDoor
		h.door.Scripts[prdDoor] = &doortest.Script{Tags: []string{"aleogrmanaged"},
			Bindings: map[string]string{"ROUTES": `{"` + domain + `":[{"path":"/","origin":"https://old.example.app"}]}`, "PROVIDER": "p", "ACCOUNT": "a"}}
	})
	if done := h.startTask(body); done.State != "done" {
		t.Fatalf("%+v", done)
	}
}

func TestTheAddressOfALaunchStopsWhenItIsNotAsShown(t *testing.T) {
	for why, change := range map[string]func(h *hosted, domain, body string) string{
		"no longer the same": func(_ *hosted, domain, body string) string {
			return strings.Replace(body, `"domain":"`+domain+`"`, `"domain":"acme.com.br"`, 1)
		},
		"no longer leads": func(_ *hosted, _, body string) string {
			return body[:strings.Index(body, `"door":`)] + `"door":{"web":"main"}}}`
		},
		"does not reach": func(h *hosted, _, body string) string {
			h.dns.Zones = nil
			return body
		},
		"there are 0 boxes": func(h *hosted, _, body string) string {
			h.cloud.Forget(func(at string) bool { return strings.Contains(at, launchBox) })
			return body
		},
	} {
		h, domain, body := readyForAddress(t)
		done := h.startTask(change(h, domain, body))
		if done.State != "stopped" || !strings.Contains(said(t, done), why) || h.door.Wrote() != 0 {
			t.Errorf("%s: %+v wrote %v", why, done, h.door.Calls)
		}
	}
	h := newHosted(t)
	for _, bad := range []string{ownBody("aleogr.dev", `{"web":"main"}`), ownBody("loja-dev.aleogr.dev", `{"web":"main"}`), ownBody("x", `{"web":"main"}`),
		ownBody("padaria.com.br", `{}`), ownBody("padaria.com.br", `{"web":"main","api":"main"}`), ownBody("padaria.com.br", `{"web":"elsewhere"}`)} {
		if code, body := h.send("POST", TasksPath+"/plan", bad); code != 400 {
			t.Errorf("accepted %s: %s", bad, body)
		}
	}
}

// The other records, e-mail above all, have to be read the same after it.
func TestARecordThatChangedMeanwhileIsSaid(t *testing.T) {
	h, domain, body := readyForAddress(t)
	h.door.OnAttach = func() { h.dns.RecordOf(domain, "TXT", domain, "another") }
	done := h.startTask(body)
	if done.State != "stopped" || !strings.Contains(said(t, done), "the other records of "+domain+" are not the same as before: 2 then and 3 now") {
		t.Fatalf("%+v", done)
	}
}

// prd leaves the cloud with its own domain, as any environment with its
// address.
func TestALaunchedEnvironmentLeavesWithItsDomain(t *testing.T) {
	h, domain, body := readyForAddress(t)
	if done := h.startTask(body); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	environmentOut(t, h, "prd")
	got := stands(t, h, "prd")
	if !strings.Contains(string(got.Has), `"domain":"`+domain+`"`) || len(got.Way) != 0 {
		t.Fatalf("%s %+v", got.Has, got.Way)
	}
	remove := environmentBody(removeEnvironmentKind, "prd", string(got.Has))
	code, plan := h.send("POST", TasksPath+"/plan", remove)
	if code != 200 || !strings.Contains(plan, "Address "+domain+", and its guest list (nobody on it)") || !strings.Contains(plan, "Take the address "+domain+" off the door") {
		t.Fatalf("%d %s", code, plan)
	}
	if done := h.startTask(remove); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	h.door.See(func() {
		if len(h.door.Domains)+len(h.door.Apps)+len(h.door.Scripts) != 0 {
			t.Errorf("left: %v %v", h.door.Domains, h.door.Apps)
		}
	})
}

// A component whose path changes is led there on the project's domain too.
func TestAPathThatChangesMovesOnTheDomainOfTheProject(t *testing.T) {
	h, domain, body := readyForAddress(t)
	if done := h.startTask(body); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	file := h.vendor.Files["operator/padaria"]
	changed := strings.Replace(file, `"address": "path"`, `"address": "none"`, 1)
	if changed == file {
		t.Fatalf("no component at a path: %s", file)
	}
	h.vendor.Files["operator/padaria"] = changed
	code, answer, _ := h.call("GET", ChangesPath+"?owner=operator&name=padaria&project=padaria&environment=prd")
	var got struct{ Has json.RawMessage }
	if code != 200 || json.Unmarshal([]byte(answer), &got) != nil || !strings.Contains(string(got.Has), `"what":"path"`) || !strings.Contains(string(got.Has), `"domain":"`+domain+`"`) {
		t.Fatalf("%d %s", code, answer)
	}
	if done := h.startTask(strings.Replace(applyBody(string(got.Has)), `"environment":"dev"`, `"environment":"prd"`, 1)); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	h.door.See(func() {
		routes := h.door.Scripts[prdDoor].Bindings["ROUTES"]
		if len(h.door.Domains) != 1 || strings.Contains(routes, `"/api"`) || !strings.Contains(routes, `"/help"`) || !strings.Contains(routes, `"`+domain+`"`) {
			t.Errorf("%v %s", h.door.Domains, routes)
		}
	})
}
