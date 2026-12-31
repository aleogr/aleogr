package server

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
)

func outBody(environment, tenant string) string {
	return strings.Replace(addTenantBody(environment, tenant), addTenantKind, tenantOutKind, 1)
}

func removeBody(tenant string, stands bool, guests int) string {
	body := strings.Replace(addTenantBody("dev", tenant), addTenantKind, removeTenantKind, 1)
	return strings.Replace(body, `"environment":`, `"stands":`+strconv.FormatBool(stands)+`,"guests":`+strconv.Itoa(guests)+`,"database":true,"environment":`, 1)
}

// unmerged takes a tenant out of the project file, as if its pull request
// had been merged.
func unmerged(t *testing.T, h *hosted, tenant string) {
	t.Helper()
	out, err := withoutTenant([]byte(h.vendor.Files["operator/padaria"]), "dev", tenant)
	if err != nil {
		t.Fatal(err)
	}
	h.vendor.Files["operator/padaria"] = string(out)
}

func mustAdd(t *testing.T, file []byte, tenant string) []byte {
	t.Helper()
	out, err := withTenant(file, "dev", tenant)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// Taken out, the file goes back to what it was, byte for byte.
func TestATenantLeavesTheFileAsItWas(t *testing.T) {
	h := padaria(t)
	start := h.vendor.Written["operator/padaria"][repository.ProjectFilePath]
	flat, _ := json.Marshal(json.RawMessage(start))
	add := func(file []byte, tenant string) []byte { return mustAdd(t, file, tenant) }
	for _, shape := range []string{start, string(flat), strings.ReplaceAll(start, "  ", "\t")} {
		one := add([]byte(shape), "acme")
		two := add(one, "bistro")
		three := add(two, "cafe")
		for _, c := range []struct {
			from   []byte
			tenant string
			want   []byte
		}{{two, "bistro", one}, {two, "acme", add([]byte(shape), "bistro")}, {three, "bistro", add(one, "cafe")}} {
			out, err := withoutTenant(c.from, "dev", c.tenant)
			if err != nil || string(out) != string(c.want) {
				t.Errorf("%s: %v\n%s", c.tenant, err, out)
			}
		}
		out, err := withoutTenant(one, "dev", "acme")
		if err != nil || string(out) != shape {
			t.Errorf("the only one: %v\n%s", err, out)
		}
		if got := asInFile(out, "dev"); !got.There || len(got.Tenants) != 0 {
			t.Errorf("the only one: %+v", got)
		}
		if _, err := withoutTenant(one, "dev", "bistro"); err == nil {
			t.Error("one that is not there was taken out")
		}
	}
}

func TestATenantLeavesTheFileByAPullRequest(t *testing.T) {
	h := padaria(t)
	start := h.vendor.Files["operator/padaria"]
	merged(t, h, "acme")
	code, body := h.send("POST", TasksPath+"/plan", outBody("dev", "acme"))
	if code != 200 || !strings.Contains(body, "Take the tenant acme out of the environment dev") || !strings.Contains(body, "Nothing changes in the cloud yet") ||
		!strings.Contains(body, "Closing the pull request gives up") || strings.Contains(body, "Nothing is made in the cloud") {
		t.Fatalf("%d %s", code, body)
	}
	h.raiseForTask()
	done := h.startNew(outBody("dev", "acme"))
	pulls := h.writer.Pulls["operator/padaria"]
	if done.State != "done" || done.Name != "Take acme out of the project file" || len(pulls) != 1 || pulls[0].Title != "Take the tenant acme out of dev" {
		t.Fatalf("%+v %+v", done, pulls)
	}
	file := h.writer.Branches["operator/padaria"][tenantOutBranch+"dev-acme-"+done.ID][repository.ProjectFilePath]
	if file != start || len(project.Check([]byte(file))) > 0 {
		t.Fatalf("the file proposed:\n%s", file)
	}
	if h.door.Wrote() != 0 {
		t.Error("something was done at Cloudflare")
	}
}

// withAcme has the environment dev with the addresses of acme and bistro in
// the cloud, and Bia on the list of acme.
func withAcme(t *testing.T) *hosted {
	t.Helper()
	h := initializer(t)
	if done := h.startTask(withGuest("ana@example.com")); done.State != "done" {
		t.Fatalf("the environment: %+v", done)
	}
	merged(t, h, "acme", "bistro")
	for _, tenant := range []string{"acme", "bistro"} {
		if done := h.startTask(addressBody(tenant)); done.State != "done" {
			t.Fatalf("%s: %+v", tenant, done)
		}
	}
	if code, body := h.send("POST", GuestsPath, `{"project":"padaria","environment":"dev","tenant":"acme","email":"bia@example.com"}`); code != 200 {
		t.Fatalf("the guest: %d %s", code, body)
	}
	return h
}

func TestATenantLeavesTheCloud(t *testing.T) {
	h := withAcme(t)
	unmerged(t, h, "acme")
	var plan struct {
		Name, Cost string
		Before     []struct{ What, Where, Back string }
		Stays      []struct{ What, Where, Until string }
	}
	code, body := h.send("POST", TasksPath+"/plan", removeBody("acme", true, 1))
	if code != 200 || json.Unmarshal([]byte(body), &plan) != nil || len(plan.Before) != 2 || len(plan.Stays) != 2 || plan.Cost != "No cost" {
		t.Fatalf("plan: %d %s", code, body)
	}
	if plan.Before[0].Back != "No. Made again if the tenant is added again" || !strings.Contains(plan.Before[1].What, "Its guest list (1 guest)") ||
		!strings.Contains(plan.Stays[0].What, "does not erase it") || plan.Stays[0].Until != "While dev exists" {
		t.Errorf("plan: %+v", plan)
	}
	wrote := len(h.cloud.Writes)
	done := h.startTask(removeBody("acme", true, 1))
	if done.State != "done" || done.Name != "Remove acme" || len(done.Steps) != 6 {
		t.Fatalf("the task: %+v", done)
	}
	h.door.See(func() {
		if len(h.door.Domains) != 2 || h.door.Domains[acmePadaria] != "" || len(h.door.Apps) != 2 || len(h.door.Out) != 0 {
			t.Errorf("the door: %v %v %v", h.door.Domains, h.door.Apps, h.door.Out)
		}
	})
	if got := audiences(t, h); len(got) != 2 {
		t.Errorf("the trust lets in %v", got)
	}
	for _, w := range h.cloud.Writes[wrote:] {
		if w != "PATCH "+padariaTrust {
			t.Errorf("wrote %s", w)
		}
	}
	if raw := h.own.Raw(); strings.Contains(raw, "bia@") {
		t.Error("the notebook has the guest")
	}
	// The one that stays goes on, and the one that left may come again.
	merged(t, h, "acme")
	if done := h.startTask(addressBody("acme")); done.State != "done" || len(audiences(t, h)) != 3 {
		t.Fatalf("again: %+v", done)
	}
}

func TestATenantIsNotRemovedWhenSomethingIsNotAsShown(t *testing.T) {
	h := withAcme(t)
	try := func(body, why string) {
		t.Helper()
		door, cloud := h.door.Wrote(), len(h.cloud.Writes)
		stopped := h.startTask(body)
		if stopped.State != "stopped" || !strings.Contains(said(t, stopped), why) || !strings.Contains(said(t, stopped), "nothing was removed") {
			t.Fatalf("%+v", stopped)
		}
		if h.door.Wrote() != door || len(h.cloud.Writes) != cloud {
			t.Error("something was changed")
		}
		h.giveUp(stopped.ID)
	}
	try(removeBody("acme", true, 1), "is still in the project file")
	unmerged(t, h, "acme")
	try(removeBody("acme", true, 0), "the guest list is no longer the same")
	try(removeBody("acme", false, 1), "the address is no longer as it was shown")
	h.door.See(func() {
		h.door.Apps[1]["policies"] = append(h.door.Apps[1]["policies"].([]any), map[string]any{"id": "by-hand"})
	})
	try(removeBody("acme", true, 1), "made at the vendor")
	for _, bad := range []string{removeBody("a-b", true, 1), removeBody("acme", true, -1)} {
		if code, _ := h.send("POST", TasksPath+"/plan", bad); code != 400 {
			t.Errorf("accepted %s", bad)
		}
	}
}

// Stopped after the address went, "Continue" goes on; given up, the lists
// answer still says that something is left, and the page starts from there.
func TestARemovalThatStoppedIsFinished(t *testing.T) {
	h := withAcme(t)
	unmerged(t, h, "acme")
	h.door.See(func() { h.door.Refuse = "/access/policies/" })
	stopped := h.startTask(removeBody("acme", true, 1))
	if stopped.State != "stopped" || strings.Contains(said(t, stopped), "@") {
		t.Fatalf("%+v", stopped)
	}
	h.giveUp(stopped.ID)
	h.door.See(func() { h.door.Refuse = "" })
	_, body, _ := h.call("GET", DoorsPath)
	if !strings.Contains(body, `"tenant":"acme","address":"`+acmePadaria+`"`) {
		t.Fatalf("the list left behind is not said: %s", body)
	}
	// They were signed out already, and are off the list.
	if done := h.startTask(removeBody("acme", false, 0)); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	if _, body, _ := h.call("GET", DoorsPath); strings.Contains(body, "acme") {
		t.Errorf("something is left: %s", body)
	}
}
