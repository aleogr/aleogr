package server

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	doortest "github.com/aleogr/aleogr/api/internal/door/cloudflare/cloudflaretest"
	"github.com/aleogr/aleogr/api/internal/project"
)

const (
	acmePadaria  = "acme-" + padariaAddress
	padariaTrust = "/iam.googleapis.com/v1/projects/" + padariaBox + "/locations/global/workloadIdentityPools/door/providers/access"
)

func addressBody(tenant string) string {
	return strings.Replace(addTenantBody("dev", tenant), addTenantKind, tenantAddressKind, 1)
}

// merged writes tenants in the project file, as if their pull requests had
// been merged.
func merged(t *testing.T, h *hosted, tenants ...string) {
	t.Helper()
	for _, tenant := range tenants {
		out, err := withTenant([]byte(h.vendor.Files["operator/padaria"]), "dev", tenant)
		if err != nil || len(project.Check(out)) > 0 {
			t.Fatalf("%s: %v", tenant, err)
		}
		h.vendor.Files["operator/padaria"] = string(out)
	}
}

func audiences(t *testing.T, h *hosted) []string {
	t.Helper()
	var oidc struct {
		Allowed []string `json:"allowedAudiences"`
	}
	if err := json.Unmarshal([]byte(said(t, h.cloud.Made(padariaTrust)["oidc"])), &oidc); err != nil {
		t.Fatal(err)
	}
	return oidc.Allowed
}

func TestTheAddressOfATenantIsMadeAtTheDoorOfItsEnvironment(t *testing.T) {
	h := initializer(t)
	if done := h.startTask(withGuest("ana@example.com")); done.State != "done" {
		t.Fatalf("the environment: %+v", done)
	}
	merged(t, h, "acme", "bistro")

	code, body := h.send("POST", TasksPath+"/plan", addressBody("acme"))
	if code != 200 || !strings.Contains(body, "Address acme-padaria-dev, of the tenant acme") || !strings.Contains(body, `"No cost"`) ||
		!strings.Contains(body, `{"vendor":"cloudflare","write":true}`) || !strings.Contains(body, `{"vendor":"gcp","write":true}`) {
		t.Fatalf("plan: %d %s", code, body)
	}
	wrote := len(h.cloud.Writes)
	done := h.startTask(addressBody("acme"))
	if done.State != "done" || done.Name != "Make the address of acme" || len(done.Steps) != 6 {
		t.Fatalf("the task: %+v", done)
	}
	if got := audiences(t, h); len(got) != 2 {
		t.Errorf("the trust lets in %v", got)
	}
	// In the cloud only the trust is changed: no program, no account.
	for _, w := range h.cloud.Writes[wrote:] {
		if w != "PATCH "+padariaTrust {
			t.Errorf("wrote %s", w)
		}
	}
	h.door.See(func() {
		if len(h.door.Apps) != 2 || h.door.Apps[1]["domain"] != acmePadaria || h.door.Apps[1]["name"] != "aleogr-dev-padaria-acme" {
			t.Fatalf("the guest lists: %v", h.door.Apps)
		}
		if on, _ := h.door.Apps[1]["policies"].([]any); len(on) != 1 {
			t.Errorf("the guests of the environment do not stand there: %v", on)
		}
		routes := h.door.Scripts["aleogr-dev-padaria"].Bindings["ROUTES"]
		if !strings.Contains(routes, `"`+acmePadaria+`":"`+padariaAddress+`"`) || h.door.Domains[acmePadaria] != "aleogr-dev-padaria" {
			t.Errorf("the door: %s %v", routes, h.door.Domains)
		}
	})
	if raw := h.own.Raw(); strings.Contains(raw, "ana@") {
		t.Error("the notebook has the guest")
	}

	// The second one leaves the first as it is; the first again changes nothing.
	if done := h.startTask(addressBody("bistro")); done.State != "done" {
		t.Fatalf("the second: %+v", done)
	}
	if done := h.startTask(addressBody("acme")); done.State != "done" {
		t.Fatalf("again: %+v", done)
	}
	if got := audiences(t, h); len(got) != 3 {
		t.Errorf("the trust lets in %v", got)
	}
	h.door.See(func() {
		if len(h.door.Apps) != 3 || len(h.door.Domains) != 3 || !strings.Contains(h.door.Scripts["aleogr-dev-padaria"].Bindings["ROUTES"], `"bistro-`+padariaAddress+`":`) {
			t.Errorf("the door lost one: %v", h.door.Domains)
		}
	})
}

func TestTheAddressOfATenantIsNotMadeWhereItDoesNotBelong(t *testing.T) {
	h := initializer(t)
	merged(t, h, "acme")
	try := func(tenant, why string) {
		t.Helper()
		wrote := h.door.Wrote()
		stopped := h.startTask(addressBody(tenant))
		if stopped.State != "stopped" || !strings.Contains(said(t, stopped), why) {
			t.Fatalf("%s: %+v", tenant, stopped)
		}
		if h.door.Wrote() != wrote {
			t.Errorf("wrote at Cloudflare: %v", h.door.Calls[wrote:])
		}
		h.giveUp(stopped.ID)
	}
	try("bistro", "no tenant bistro in dev")
	try("acme", "there are 0 boxes of dev")
	// In the cloud and with no address of its own.
	if done := h.startTask(initializeBody); done.State != "done" {
		t.Fatalf("the environment: %+v", done)
	}
	try("acme", "has no closed address yet")
	for _, bad := range []string{"", "a-b", "Acme"} {
		if code, _ := h.send("POST", TasksPath+"/plan", addressBody(bad)); code != 400 {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// Someone added a list of their own to the trust by hand: the console does
// not add to it, and says so.
func TestATrustSomeoneChangedIsNotWidened(t *testing.T) {
	h := initializer(t)
	if done := h.startTask(initializeWithDoor); done.State != "done" {
		t.Fatalf("the environment: %+v", done)
	}
	merged(t, h, "acme")
	h.cloud.Made(padariaTrust)["oidc"].(map[string]any)["allowedAudiences"] = []any{"aud-1", "by hand"}
	stopped := h.startTask(addressBody("acme"))
	if stopped.State != "stopped" || !strings.Contains(said(t, stopped), "the guests of another list") {
		t.Fatalf("the task: %+v", stopped)
	}
	if got := audiences(t, h); !slices.Equal(got, []string{"aud-1", "by hand"}) {
		t.Errorf("the trust was changed: %v", got)
	}
	h.door.See(func() {
		if h.door.Domains[acmePadaria] != "" {
			t.Error("the address was opened")
		}
	})
}

func TestInitializeTakesCareOfTheTenants(t *testing.T) {
	h := initializer(t)
	if done := h.startTask(initializeWithDoor); done.State != "done" {
		t.Fatalf("the environment: %+v", done)
	}
	merged(t, h, "acme", "bistro")
	// What was shown did not have them.
	stopped := h.startTask(initializeWithDoor)
	if stopped.State != "stopped" || !strings.Contains(said(t, stopped), "the tenants of the environment are no longer the same") {
		t.Fatalf("the task: %+v", stopped)
	}
	h.giveUp(stopped.ID)
	with := strings.Replace(initializeWithDoor, `"door":`, `"tenants":["bistro","acme"],"door":`, 1)
	code, body := h.send("POST", TasksPath+"/plan", with)
	if code != 200 || !strings.Contains(body, "of the tenant acme") || !strings.Contains(body, "Close the address bistro-padaria-dev") {
		t.Fatalf("plan: %d %s", code, body)
	}
	if done := h.startTask(with); done.State != "done" {
		t.Fatalf("again: %+v", done)
	}
	if got := audiences(t, h); len(got) != 3 {
		t.Errorf("the trust lets in %v", got)
	}
	h.door.See(func() {
		if len(h.door.Apps) != 3 || h.door.Domains["bistro-padaria-dev."+doortest.Domain] == "" || h.door.Domains[acmePadaria] == "" {
			t.Errorf("the door: %v", h.door.Domains)
		}
	})
	many := `"tenants":["t01","t02","t03","t04","t05","t06","t07","t08","t09","t10"],"door":`
	for _, bad := range []string{
		strings.Replace(initializeWithDoor, `"door":`, many, 1),
		strings.Replace(initializeWithDoor, `"door":`, `"tenants":["acme","acme"],"door":`, 1),
		strings.Replace(initializeWithDoor, `"door":`, `"tenants":["web"],"door":`, 1),
		strings.Replace(initializeBody, `"services":`, `"tenants":["acme"],"services":`, 1),
	} {
		if code, body := h.send("POST", TasksPath+"/plan", bad); code != 400 {
			t.Errorf("accepted %s: %s", bad, body)
		}
	}
}
