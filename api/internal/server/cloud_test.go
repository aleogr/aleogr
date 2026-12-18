package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/aleogr/aleogr/api/internal/cloud"
)

const (
	search = "/cloudresourcemanager.googleapis.com/v3/projects:search"
	uatBox = "aleogr-uat-loja-a4d2"
)

func (h *hosted) connectCloud() {
	h.t.Helper()
	if _, _, at := h.call("GET", GCPConnectPath); at != "/console/connections?gcp=connected" {
		h.t.Fatalf("after connecting the browser is at %s", at)
	}
}

func labelled(project, environment, component string) map[string]any {
	l := map[string]any{"aleogr-managed": "true"}
	for k, v := range map[string]string{cloud.LabelProject: project, cloud.LabelEnvironment: environment, cloud.LabelComponent: component} {
		if v != "" {
			l[k] = v
		}
	}
	return l
}

// landscape puts in the vendor two environments of a project, the shared
// platform, a box with the mark and without the labels, and a box made
// outside.
func (h *hosted) landscape() {
	box := func(id string, labels map[string]any) map[string]any {
		return map[string]any{"projectId": id, "displayName": id, "parent": "folders/9", "state": "ACTIVE", "labels": labels}
	}
	h.cloud.Data[search] = map[string]any{"projects": []any{
		box(uatBox, labelled("loja", "uat", "")), box("aleogr-dev-loja-b7c1", labelled("loja", "dev", "")),
		box("aleogr-shared-k7m2", labelled("shared", "", "")), box("aleogr-lost-x1y2", labelled("", "", "")),
		box("by-hand", nil)}}
	run := "/run.googleapis.com/v2/projects/" + uatBox + "/locations/us-central1/"
	service := func(name string, labels map[string]any) map[string]any {
		return map[string]any{"name": "projects/" + uatBox + "/locations/us-central1/services/" + name, "labels": labels,
			"terminalCondition": map[string]any{"state": "CONDITION_SUCCEEDED"}}
	}
	h.cloud.Data[run+"services"] = map[string]any{"services": []any{
		service("loja-web", labelled("loja", "uat", "web")), service("loja-api", labelled("loja", "uat", "api")), service("handmade", nil)}}
	h.cloud.Data[run+"jobs"] = map[string]any{"jobs": []any{map[string]any{
		"name": "projects/" + uatBox + "/locations/us-central1/jobs/loja-api-migrate", "labels": labelled("loja", "uat", "api")}}}
	h.cloud.Data["/storage.googleapis.com/storage/v1/b"] = map[string]any{"items": []any{
		map[string]any{"name": "some-files", "location": "US"}}}
	h.cloud.Data["/sqladmin.googleapis.com/v1/projects/"+uatBox+"/instances"] = map[string]any{"items": []any{map[string]any{
		"name": "loja-uat", "state": "RUNNABLE", "region": "us-central1",
		"settings": map[string]any{"activationPolicy": "ALWAYS", "userLabels": labelled("loja", "uat", "")}}}}
}

type cloudGot struct {
	Projects []struct {
		Name         string
		Environments []struct {
			Name       string
			Box        cloud.Box
			Components []struct {
				Name      string
				Resources []cloud.Resource
			}
			Tenants []struct {
				Name      string
				Resources []cloud.Resource
			}
			Shared, NotManaged []cloud.Resource
			Regions            []string
			NotRead            []cloud.NotRead
		}
	}
	Mislabelled, NotManaged []struct {
		Box       cloud.Box
		Resources []cloud.Resource
		NotRead   []cloud.NotRead
	}
	ReadAt time.Time
}

func (h *hosted) readCloud() cloudGot {
	h.t.Helper()
	code, body, _ := h.call("GET", CloudPath)
	var got cloudGot
	if code != 200 || json.Unmarshal([]byte(body), &got) != nil {
		h.t.Fatalf("cloud: %d %s", code, body)
	}
	return got
}

func TestBeforeConnectingNothingOfTheCloudIsRead(t *testing.T) {
	h := newHosted(t)
	_, a := h.status()
	if c := a.Connections[1]; c.Vendor != "gcp" || c.Family != "cloud" || c.Status != "not connected" {
		t.Fatalf("got %+v", c)
	}
	for _, path := range []string{CloudPath, CloudPath + "/boxes", CloudPath + "/boxes/" + uatBox + "/resources"} {
		h.wantError(path, http.StatusConflict, "not connected")
	}
	if len(h.cloud.Calls) != 0 {
		t.Fatalf("the vendor was called: %v", h.cloud.Calls)
	}
}

func TestConnectingTheCloudBorrowsOnlyWhatWasAgreed(t *testing.T) {
	h := newHosted(t)
	h.connectCloud()
	_, a := h.status()
	hub, c := a.Connections[0], a.Connections[1]
	if c.Status != "connected" || c.Until != "with the session" || c.Since == nil || c.Reach == nil || len(c.Reach.Can) != 5 || c.LastError != nil {
		t.Fatalf("got %+v", c)
	}
	if hub.Status != "not connected" {
		t.Errorf("connecting one vendor connected another: %+v", hub)
	}
	for _, s := range strings.Fields(h.cloud.LastScope) {
		if strings.HasSuffix(s, "/cloud-platform") {
			t.Errorf("the full access was asked for: %s", h.cloud.LastScope)
		}
	}
	// What the operator did not grant is told.
	h.cloud.Grant = []string{"run.readonly"}
	h.connectCloud()
	_, a = h.status()
	if c := a.Connections[1]; len(c.Reach.Can) != 1 || !strings.Contains(c.Reach.Sees, "Not granted") {
		t.Errorf("got %+v", c.Reach)
	}
}

func TestTheCloudIsReadGroupedByProjectEnvironmentAndComponent(t *testing.T) {
	h := newHosted(t)
	h.landscape()
	h.connectCloud()
	got := h.readCloud()

	if len(got.Projects) != 2 || got.Projects[0].Name != "loja" || got.Projects[1].Name != "shared" {
		t.Fatalf("projects: %+v", got.Projects)
	}
	envs := got.Projects[0].Environments
	if len(envs) != 2 || envs[0].Name != "dev" || envs[1].Name != "uat" || envs[1].Box.ID != uatBox {
		t.Fatalf("environments: %+v", envs)
	}
	uat := envs[1]
	if len(uat.Components) != 2 || uat.Components[0].Name != "api" || uat.Components[1].Name != "web" {
		t.Fatalf("components: %+v", uat.Components)
	}
	if api := uat.Components[0].Resources; len(api) != 2 || api[0].Kind != cloud.Job || api[1].Kind != cloud.Service {
		t.Errorf("what the api has: %+v", api)
	}
	if len(uat.Shared) != 1 || uat.Shared[0].Kind != cloud.DatabaseInstance {
		t.Errorf("what belongs to the environment as a whole: %+v", uat.Shared)
	}
	// Made outside, inside a box of the console: shown, apart.
	names := ""
	for _, r := range uat.NotManaged {
		names += r.Name + " "
	}
	if names != "handmade some-files " {
		t.Errorf("not managed in the box: %q", names)
	}
	if len(uat.Regions) == 0 || len(uat.NotRead) != 1 || uat.NotRead[0].What != "Secret Manager secrets" {
		t.Errorf("regions %v, not read %+v", uat.Regions, uat.NotRead)
	}
	if shared := got.Projects[1].Environments; len(shared) != 1 || shared[0].Box.ID != "aleogr-shared-k7m2" {
		t.Errorf("the shared platform: %+v", shared)
	}
	if len(got.Mislabelled) != 1 || got.Mislabelled[0].Box.ID != "aleogr-lost-x1y2" {
		t.Errorf("mislabelled: %+v", got.Mislabelled)
	}
	if len(got.NotManaged) != 1 || got.NotManaged[0].Box.ID != "by-hand" || got.NotManaged[0].Box.Managed || len(got.NotManaged[0].Resources) != 1 {
		t.Errorf("boxes made outside: %+v", got.NotManaged)
	}
	if !got.ReadAt.Equal(h.now) {
		t.Errorf("read at %v", got.ReadAt)
	}
}

func TestBoxesAndOneBoxCanBeReadAlone(t *testing.T) {
	h := newHosted(t)
	h.landscape()
	h.connectCloud()
	code, body, _ := h.call("GET", CloudPath+"/boxes")
	var boxes struct{ Boxes []cloud.Box }
	if code != 200 || json.Unmarshal([]byte(body), &boxes) != nil || len(boxes.Boxes) != 5 {
		t.Fatalf("boxes: %d %s", code, body)
	}
	code, body, _ = h.call("GET", CloudPath+"/boxes/"+uatBox+"/resources")
	var reading cloud.Reading
	if code != 200 || json.Unmarshal([]byte(body), &reading) != nil || len(reading.Resources) != 6 {
		t.Fatalf("resources: %d %s", code, body)
	}
}

func TestABoxThatCannotBeReadShowsBesideTheOthers(t *testing.T) {
	h := newHosted(t)
	h.landscape()
	h.connectCloud()
	h.cloud.Off["/run.googleapis.com/v2/projects/by-hand/"] = true
	h.cloud.Off["/run.googleapis.com/v1/projects/by-hand/"] = true
	got := h.readCloud()
	if len(got.Projects) != 2 || len(got.NotManaged) != 1 {
		t.Fatalf("got %+v", got)
	}
	off := 0
	for _, n := range got.NotManaged[0].NotRead {
		if n.Kind == "turned off" {
			off++
		}
	}
	if off != 2 {
		t.Errorf("not read: %+v", got.NotManaged[0].NotRead)
	}
}

func TestTheAccessOfTheCloudNeverShows(t *testing.T) {
	h := newHosted(t)
	h.landscape()
	h.connectCloud()
	kept := h.cookie(gcpCookie)
	if kept == nil {
		t.Fatalf("the cookie that keeps the access: %+v", kept)
	}
	var tokens []string
	for tok := range h.cloud.Tokens {
		tokens = append(tokens, tok)
	}
	for ren := range h.cloud.Renewals {
		tokens = append(tokens, ren)
	}
	if len(tokens) != 2 {
		t.Fatalf("the vendor lent %v", tokens)
	}
	_, connections, _ := h.call("GET", ConnectionsPath)
	_, all, _ := h.call("GET", CloudPath)
	for _, tok := range tokens {
		for where, text := range map[string]string{"the cookie": kept.Value, "connections": connections, "the cloud": all} {
			if strings.Contains(text, tok) {
				t.Errorf("%s shows in %s", tok, where)
			}
		}
	}
}

func TestDisconnectingOneVendorLeavesTheOther(t *testing.T) {
	h := newHosted(t)
	h.connect()
	h.connectCloud()
	if code, _, _ := h.call("POST", GCPDisconnectPath); code != http.StatusNoContent {
		t.Fatalf("got %d", code)
	}
	_, a := h.status()
	if a.Connections[0].Status != "connected" || a.Connections[1].Status != "not connected" {
		t.Fatalf("got %+v", a)
	}
	if len(h.cloud.Revoked) != 1 || len(h.vendor.Revoked) != 0 {
		t.Errorf("taken back: cloud %v, repositories %v", h.cloud.Revoked, h.vendor.Revoked)
	}
	h.wantError(CloudPath, http.StatusConflict, "not connected")

	// Signing out gives back everything that is left.
	h.connectCloud()
	if code, _, _ := h.call("POST", LogoutPath); code != http.StatusNoContent {
		t.Fatalf("got %d", code)
	}
	if len(h.cloud.Revoked) != 2 || len(h.vendor.Revoked) != 1 {
		t.Errorf("after signing out: cloud %v, repositories %v", h.cloud.Revoked, h.vendor.Revoked)
	}
}

func TestTheAccessOfTheCloudIsRenewedWithTheSameRenewal(t *testing.T) {
	h := newHosted(t)
	h.landscape()
	h.connectCloud()
	for hour := 1; hour <= 3; hour++ {
		h.now = h.now.Add(time.Hour)
		if got := h.readCloud(); len(got.Projects) != 2 {
			t.Fatalf("hour %d: %+v", hour, got)
		}
	}
	if len(h.cloud.Tokens) != 4 || len(h.cloud.Renewals) != 1 {
		t.Errorf("tokens %v, renewals %v", h.cloud.Tokens, h.cloud.Renewals)
	}
	// Taken back at the vendor: the connection shows as expired.
	h.cloud.Tokens, h.cloud.Renewals = map[string]bool{}, map[string]bool{}
	h.wantError(CloudPath, http.StatusConflict, "expired")
	_, a := h.status()
	if c := a.Connections[1]; c.Status != "expired" || c.LastError == nil {
		t.Errorf("got %+v", c)
	}
}

func TestAnAttemptForOneVendorDoesNotFinishAtAnother(t *testing.T) {
	h := newHosted(t)
	h.browser.CheckRedirect = func(req *http.Request, _ []*http.Request) error {
		// The return of GitHub is sent to the callback of the cloud.
		if strings.HasPrefix(req.URL.Path, GitHubCallbackPath) {
			req.URL.Path = GCPCallbackPath
		}
		return nil
	}
	if _, _, at := h.call("GET", GitHubConnectPath); at != "/console/connections?gcp=failed" {
		t.Fatalf("the browser is at %s", at)
	}
	if h.cookie(gcpCookie) != nil || h.cookie(githubCookie) != nil {
		t.Error("an access was kept")
	}
	if h.cloud.Exchanges != 0 {
		t.Error("the code of one vendor was taken to another")
	}
	if code, _, _ := h.call("GET", ConnectionsPath+"/nobody/connect"); code != http.StatusNotFound {
		t.Errorf("a vendor that does not exist: %d", code)
	}
}

func TestWhatIsDedicatedToATenantIsApartFromTheSystem(t *testing.T) {
	h := newHosted(t)
	h.landscape()
	forTenant := labelled("loja", "uat", "api")
	forTenant[cloud.LabelTenant] = "acme"
	run := "/run.googleapis.com/v2/projects/" + uatBox + "/locations/us-central1/"
	h.cloud.Data[run+"services"] = map[string]any{"services": []any{
		map[string]any{"name": "projects/" + uatBox + "/locations/us-central1/services/loja-web", "labels": labelled("loja", "uat", "web"),
			"terminalCondition": map[string]any{"state": "CONDITION_SUCCEEDED"}},
		map[string]any{"name": "projects/" + uatBox + "/locations/us-central1/services/loja-acme-api", "labels": forTenant,
			"terminalCondition": map[string]any{"state": "CONDITION_FAILED"}}}}
	h.connectCloud()
	uat := h.readCloud().Projects[0].Environments[1]
	if len(uat.Tenants) != 1 || uat.Tenants[0].Name != "acme" || len(uat.Tenants[0].Resources) != 1 ||
		uat.Tenants[0].Resources[0].Name != "loja-acme-api" || uat.Tenants[0].Resources[0].Status != cloud.NeedsAttention {
		t.Fatalf("tenants: %+v", uat.Tenants)
	}
	// The failure of the tenant is not among the resources of the system.
	for _, c := range uat.Components {
		for _, r := range c.Resources {
			if r.Name == "loja-acme-api" {
				t.Errorf("the resource of the tenant is under component %s", c.Name)
			}
		}
	}
	// An environment without them answers an empty list, not a missing one.
	if _, body, _ := h.call("GET", CloudPath); !strings.Contains(body, `"tenants":[]`) {
		t.Errorf("no empty list of tenants in %s", body)
	}
}
