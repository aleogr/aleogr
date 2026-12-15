package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

type projectsGot struct {
	Projects []struct {
		Repository struct {
			Name, Owner, Link string
			Managed           bool
			Properties        map[string]any
		}
		File projectAnswer
	}
	NotRead []struct {
		Repository struct{ Name string }
		Kind, Why  string
	}
	WithoutFile int
	ReadAt      time.Time
}

func (h *hosted) projects() projectsGot {
	h.t.Helper()
	code, body, _ := h.call("GET", ProjectsPath)
	var a projectsGot
	if code != 200 || json.Unmarshal([]byte(body), &a) != nil {
		h.t.Fatalf("got %d %s", code, body)
	}
	return a
}

func TestBeforeConnectingNoProjectIsRead(t *testing.T) {
	h := newHosted(t)
	h.wantError(ProjectsPath, http.StatusConflict, "not connected")
	if len(h.vendor.Calls) != 0 {
		t.Fatalf("the vendor was called: %v", h.vendor.Calls)
	}
}

func TestEveryRepositoryWithAProjectFileIsAProject(t *testing.T) {
	h := newHosted(t)
	h.connect()
	a := h.projects()
	if len(a.Projects) != 2 || a.WithoutFile != 1 || len(a.NotRead) != 0 || !a.ReadAt.Equal(h.now) {
		t.Fatalf("got %+v", a)
	}
	loja, broken := a.Projects[0], a.Projects[1]
	if loja.Repository.Name != "loja" || loja.Repository.Owner != "operator" || loja.Repository.Link == "" ||
		!loja.File.Found || !loja.File.Valid || loja.File.Content["displayName"] != "Loja do Bairro" || loja.File.Commit != "c0ffee" {
		t.Errorf("got %+v", loja)
	}
	if broken.Repository.Name != "broken" || !broken.File.Found || broken.File.Valid || len(broken.File.Problems) == 0 {
		t.Errorf("got %+v", broken)
	}
	// The whole answer of the vendor about each repository is not repeated here.
	if loja.Repository.Properties != nil {
		t.Errorf("the properties came: %v", loja.Repository.Properties)
	}
}

func TestWithNoProjectFileTheListIsEmptyAndNotMissing(t *testing.T) {
	h := newHosted(t)
	delete(h.vendor.Files, "operator/loja")
	delete(h.vendor.Files, "operator/broken")
	h.connect()
	_, body, _ := h.call("GET", ProjectsPath)
	if !strings.Contains(body, `"projects":[]`) || !strings.Contains(body, `"notRead":[]`) || !strings.Contains(body, `"withoutFile":3`) {
		t.Fatalf("got %s", body)
	}
}

func TestAProjectFileThatCannotBeReadShowsBesideTheOthers(t *testing.T) {
	h := newHosted(t)
	h.connect()
	h.vendor.Fail = func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path == "/repos/operator/broken" {
			w.WriteHeader(http.StatusInternalServerError)
			return true
		}
		return false
	}
	a := h.projects()
	if len(a.Projects) != 1 || a.Projects[0].Repository.Name != "loja" || len(a.NotRead) != 1 ||
		a.NotRead[0].Repository.Name != "broken" || a.NotRead[0].Kind == "" || a.NotRead[0].Why == "" {
		t.Fatalf("got %+v", a)
	}
}
