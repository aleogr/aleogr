package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
)

// readyToOpen is a launch whose fourth part is done: closed at its own
// domain, with a guest, and every service running a version.
func readyToOpen(t *testing.T) (h *hosted, domain string) {
	t.Helper()
	h, domain, body := readyForAddress(t)
	if done := h.startTask(body); done.State != "done" {
		t.Fatalf("the address: %+v", done)
	}
	for _, s := range []string{"web", "api", "worker", "help"} {
		running(t, h, s, "us-central1-docker.pkg.dev/"+padariaBox+"/padaria/"+s+"@sha256:"+strings.Repeat("a", 64))
	}
	if err := h.vendors.Door.EnsureGuest(t.Context(), prdDoor, "ana@example.org"); err != nil {
		t.Fatal(err)
	}
	return h, domain
}

func running(t *testing.T, h *hosted, service, image string) {
	t.Helper()
	made := h.cloud.Made(launchRun + "padaria-" + service)
	if made == nil {
		t.Fatalf("no service %s", service)
	}
	made["template"].(map[string]any)["containers"].([]any)[0].(map[string]any)["image"] = image
}

func openBody(t *testing.T, h *hosted, domain string) string {
	t.Helper()
	_, reach := domainOf(t, h)
	code, body, _ := h.call("GET", OpeningPath+"?project=padaria&environment=prd&domain="+domain)
	var got struct{ Has json.RawMessage }
	if code != 200 || json.Unmarshal([]byte(body), &got) != nil {
		t.Fatalf("%d %s", code, body)
	}
	return `{"kind":"` + openKind + `","input":{"owner":"operator","name":"padaria","project":"padaria","environment":"prd","domain":"` + domain + `","door":` + reach +
		`,"services":["api","help","web","worker"],"instances":1,"has":` + string(got.Has) + `}}`
}

func closeBody(domain string, alias bool) string {
	return fmt.Sprintf(`{"kind":"%s","input":{"owner":"operator","name":"padaria","project":"padaria","environment":"prd","domain":"%s","alias":%t}}`, closeKind, domain, alias)
}

// anyone tells which services answer whoever calls.
func anyone(h *hosted) (out []string) {
	for _, s := range []string{"web", "api", "worker", "help"} {
		if h.cloud.Made(launchRun + "padaria-" + s)["invokerIamDisabled"] == true {
			out = append(out, s)
		}
	}
	return out
}

func isOpen(t *testing.T, h *hosted, address string) (there, open bool, to string) {
	t.Helper()
	doors, err := h.vendors.Door.Doors(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range doors {
		if d.Address == address {
			return true, !d.Closed, d.To
		}
	}
	return false, false, ""
}

func TestALaunchedEnvironmentOpensToAnyoneAndClosesAgain(t *testing.T) {
	h, domain := readyToOpen(t)
	body := openBody(t, h, domain)
	if !strings.Contains(body, `"guests":1`) || !strings.Contains(body, `"records":2`) {
		t.Errorf("what it has: %s", body)
	}
	code, answer := h.send("POST", TasksPath+"/plan", body)
	var plan struct {
		Name, Cost, CostNote   string
		Before, Stays, Monthly []struct{ What, Where, Now, After, Cost, Worst string }
		Steps                  []string
	}
	if code != 200 || json.Unmarshal([]byte(answer), &plan) != nil || plan.Name != "Open to everyone" {
		t.Fatalf("%d %s", code, answer)
	}
	if len(plan.Monthly) != 6 || plan.Monthly[5].Cost != "US$0.00" || !strings.HasPrefix(plan.Monthly[5].Worst, "About US$262") || plan.CostNote == "" {
		t.Errorf("the cost: %+v", plan.Monthly)
	}
	if b := plan.Before; len(b) != 5 || b[0].What != "Who opens "+domain || b[0].Now != "1 guest" || b[0].After != "Anyone" || b[4].Now != "Points to no environment" ||
		b[4].After != "Sends the visitor to "+domain {
		t.Errorf("what changes: %+v", plan.Before)
	}
	if len(plan.Stays) < 2 || !strings.Contains(plan.Stays[0].What, "The other records of "+domain+": 2") {
		t.Errorf("what stays: %+v", plan.Stays)
	}
	for range 2 {
		if done := h.startTask(body); done.State != "done" {
			t.Fatalf("the task: %+v", done)
		}
	}
	// The cost that was seen is kept with the task.
	if _, kept := h.send("GET", TasksPath, ""); !strings.Contains(kept, "About US$262") {
		t.Errorf("the task does not say the cost that was seen: %s", kept)
	}
	if there, open, _ := isOpen(t, h, domain); !there || !open {
		t.Error("the address is not open")
	}
	if there, _, to := isOpen(t, h, "padaria.example.dev"); !there || to != domain {
		t.Errorf("the alias sends to %q", to)
	}
	// The worker has no address: it goes on refusing who has no pass.
	if got := strings.Join(anyone(h), " "); got != "web api help" {
		t.Errorf("who answers anyone: %s", got)
	}

	shut := closeBody(domain, true)
	code, answer = h.send("POST", TasksPath+"/plan", shut)
	if code != 200 || !strings.Contains(answer, `"name":"Close"`) || !strings.Contains(answer, "No cost") {
		t.Fatalf("%d %s", code, answer)
	}
	for range 2 {
		if done := h.startTask(shut); done.State != "done" {
			t.Fatalf("closing: %+v", done)
		}
	}
	if there, open, _ := isOpen(t, h, domain); !there || open {
		t.Error("the address is still open")
	}
	if there, _, _ := isOpen(t, h, "padaria.example.dev"); there {
		t.Error("the alias still answers")
	}
	if got := anyone(h); len(got) != 0 {
		t.Errorf("who still answers anyone: %v", got)
	}
	if on, err := h.vendors.Door.GuestsOf(t.Context(), prdDoor); err != nil || len(on.Guests) != 1 {
		t.Errorf("the guests: %+v %v", on, err)
	}
}

func TestTheCleanAliasMovesFromItsEnvironmentWhenTheProjectOpens(t *testing.T) {
	h, domain := readyToOpen(t)
	if done := h.startTask(initializeWithDoor); done.State != "done" {
		t.Fatalf("dev: %+v", done)
	}
	if err := h.vendors.Door.EnsureAlias(t.Context(), "aleogr-dev-padaria"); err != nil {
		t.Fatal(err)
	}
	body := openBody(t, h, domain)
	if !strings.Contains(body, `"alias":"dev"`) {
		t.Fatalf("%s", body)
	}
	if done := h.startTask(strings.Replace(body, `"alias":"dev"`, `"alias":"uat"`, 1)); done.State != "stopped" || len(anyone(h)) != 0 {
		t.Fatalf("with another alias than shown: %+v", done)
	} else {
		h.giveUp(done.ID)
	}
	if done := h.startTask(body); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	if _, _, to := isOpen(t, h, "padaria.example.dev"); to != domain {
		t.Errorf("the alias sends to %q", to)
	}
	// The file still marks dev for it: while the project is open that is
	// nothing to apply.
	file := h.vendor.Files["operator/padaria"]
	marked := strings.Replace(strings.Replace(file, `"alias": true`, `"alias": false`, 1), `"alias": false`, `"alias": true`, 1)
	if !asInFile([]byte(marked), "dev").Alias {
		t.Fatalf("dev is not marked: %s", marked)
	}
	h.vendor.Files["operator/padaria"] = marked
	code, answer, _ := h.call("GET", ChangesPath+"?owner=operator&name=padaria&project=padaria&environment=dev")
	if code != 200 || strings.Contains(answer, `"what":"alias"`) {
		t.Errorf("%d %s", code, answer)
	}
}

func TestNothingOpensWhenItIsNotAsShown(t *testing.T) {
	for why, change := range map[string]func(t *testing.T, h *hosted, body string) string{
		"vendor's sample page": func(t *testing.T, h *hosted, body string) string {
			running(t, h, "api", gcp.Placeholder)
			return body
		},
		"ceiling": func(t *testing.T, h *hosted, body string) string {
			h.cloud.Made(launchRun + "padaria-worker")["scaling"] = map[string]any{"maxInstanceCount": float64(5)}
			return body
		},
		"its cost may be another": func(_ *testing.T, _ *hosted, body string) string {
			return strings.Replace(body, `,"worker"]`, `]`, 1)
		},
		"how many instances": func(_ *testing.T, _ *hosted, body string) string {
			return strings.Replace(body, `"instances":1`, `"instances":2`, 1)
		},
		"does not stand": func(_ *testing.T, h *hosted, body string) string {
			h.door.See(func() { clear(h.door.Domains) })
			return body
		},
	} {
		h, domain := readyToOpen(t)
		body := change(t, h, openBody(t, h, domain))
		done := h.startTask(body)
		if _, open, _ := isOpen(t, h, domain); done.State != "stopped" || !strings.Contains(said(t, done), why) || open || len(anyone(h)) != 0 {
			t.Errorf("%s: %+v; open %v, %v", why, done, open, anyone(h))
		}
	}
}

// What the file changes at an open address goes on open: a component that
// gets a path answers anyone, and one that loses it stops.
func TestAPathOfAnOpenAddressIsOpenedAndClosedWithIt(t *testing.T) {
	h, domain := readyToOpen(t)
	if done := h.startTask(openBody(t, h, domain)); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	apply := func() string {
		t.Helper()
		code, answer, _ := h.call("GET", ChangesPath+"?owner=operator&name=padaria&project=padaria&environment=prd")
		var got struct{ Has json.RawMessage }
		if code != 200 || json.Unmarshal([]byte(answer), &got) != nil {
			t.Fatalf("%d %s", code, answer)
		}
		body := strings.Replace(applyBody(string(got.Has)), `"environment":"dev"`, `"environment":"prd"`, 1)
		_, plan := h.send("POST", TasksPath+"/plan", body)
		if done := h.startTask(body); done.State != "done" {
			t.Fatalf("%+v", done)
		}
		return plan
	}
	file := h.vendor.Files["operator/padaria"]
	h.vendor.Files["operator/padaria"] = strings.Replace(file, `"address": "path"`, `"address": "none"`, 1)
	apply()
	if got := strings.Join(anyone(h), " "); got != "web help" {
		t.Errorf("after the path left: %s", got)
	}
	h.vendor.Files["operator/padaria"] = file
	if plan := apply(); !strings.Contains(plan, "about US$65 a month at worst") {
		t.Errorf("the cost is not said: %s", plan)
	}
	if got := strings.Join(anyone(h), " "); got != "web api help" {
		t.Errorf("after the path came back: %s", got)
	}
	if _, open, _ := isOpen(t, h, domain); !open {
		t.Error("the address closed")
	}
}

func TestAnOpenEnvironmentLeavesWithItsRedirect(t *testing.T) {
	h, domain := readyToOpen(t)
	if done := h.startTask(openBody(t, h, domain)); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	environmentOut(t, h, "prd")
	got := stands(t, h, "prd")
	remove := environmentBody(removeEnvironmentKind, "prd", string(got.Has))
	code, plan := h.send("POST", TasksPath+"/plan", remove)
	if code != 200 || len(got.Way) != 0 || !strings.Contains(plan, "the clean alias, which sends the visitor to "+domain) {
		t.Fatalf("%d %+v %s", code, got.Way, plan)
	}
	if done := h.startTask(remove); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	h.door.See(func() {
		if len(h.door.Domains)+len(h.door.Apps)+len(h.door.Scripts)+len(h.door.Policies) != 0 {
			t.Errorf("left: %v %v %v", h.door.Domains, h.door.Apps, h.door.Policies)
		}
	})
}

func TestOnlyAnEnvironmentOfAProjectOnItsDomainIsOpened(t *testing.T) {
	h := newHosted(t)
	good := `{"kind":"` + openKind + `","input":{"owner":"o","name":"p","project":"padaria","environment":"prd","domain":"padaria.com.br","door":{"web":"main"},"services":["web"],"instances":1,"has":{"guests":1,"records":2}}}`
	if code, body := h.send("POST", TasksPath+"/plan", good); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	for _, swap := range [][2]string{{"padaria.com.br", "padaria.aleogr.dev"}, {`"instances":1`, `"instances":0`}, {`"instances":1`, `"instances":4`}, {`["web"]`, `["api"]`}, {`["web"]`, `[]`}, {`"guests":1`, `"guests":-1`}, {`"records":2`, `"records":2,"alias":"prd"`}} {
		if code, body := h.send("POST", TasksPath+"/plan", strings.Replace(good, swap[0], swap[1], 1)); code != 400 {
			t.Errorf("accepted %v: %s", swap, body)
		}
	}
	if code, body := h.send("POST", TasksPath+"/plan", closeBody("x.aleogr.dev", false)); code != 400 {
		t.Errorf("accepted: %s", body)
	}
}
