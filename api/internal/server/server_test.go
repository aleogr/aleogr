package server

import (
	"encoding/json"
	"github.com/aleogr/aleogr/api/internal/auth"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

var web = fstest.MapFS{
	"index.html":    {Data: []byte("<!doctype html><title>console</title>")},
	"assets/app.js": {Data: []byte("console.log('app')")},
}

func get(t *testing.T, h http.Handler, method, target string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestHealthAnswers(t *testing.T) {
	rec := get(t, New(web, auth.New(auth.Config{}), Vendors{}), http.MethodGet, "/api/health")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	if body["status"] != "ok" {
		t.Fatalf("status field = %q, want ok", body["status"])
	}
}

func TestUnknownAPIPathIsNotFoundInJSON(t *testing.T) {
	rec := get(t, New(web, auth.New(auth.Config{}), Vendors{}), http.MethodGet, "/api/auth/nothing")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("content type = %q, want JSON", ct)
	}
}

func TestHealthRefusesOtherMethods(t *testing.T) {
	rec := get(t, New(web, auth.New(auth.Config{}), Vendors{}), http.MethodPost, "/api/health")
	if rec.Code == http.StatusOK {
		t.Fatal("POST /api/health answered 200")
	}
}

func TestScreenIsServed(t *testing.T) {
	for _, target := range []string{"/", "/about", "/some/public/route"} {
		rec := get(t, New(web, auth.New(auth.Config{}), Vendors{}), http.MethodGet, target)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, want 200", target, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), "<title>console</title>") {
			t.Fatalf("%s: did not get index.html", target)
		}
	}
}

func TestAssetIsServedAsItself(t *testing.T) {
	rec := get(t, New(web, auth.New(auth.Config{}), Vendors{}), http.MethodGet, "/assets/app.js")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "console.log") {
		t.Fatalf("status = %d, body = %q", rec.Code, rec.Body.String())
	}
}

func TestScreenRefusesWrites(t *testing.T) {
	rec := get(t, New(web, auth.New(auth.Config{}), Vendors{}), http.MethodPost, "/")
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d, want 405", rec.Code)
	}
}

func TestWithoutScreenOnlyTheAPIAnswers(t *testing.T) {
	h := New(nil, auth.New(auth.Config{}), Vendors{})
	if rec := get(t, h, http.MethodGet, "/api/health"); rec.Code != http.StatusOK {
		t.Fatalf("health status = %d, want 200", rec.Code)
	}
	if rec := get(t, h, http.MethodGet, "/"); rec.Code != http.StatusNotFound {
		t.Fatalf("root status = %d, want 404", rec.Code)
	}
}

func TestSignInAnswersUnderTheAPI(t *testing.T) {
	// Not configured here, so the service sends the browser back with the
	// reason instead of answering "not found".
	for _, target := range []string{auth.LoginPath, auth.CallbackPath} {
		rec := get(t, New(nil, auth.New(auth.Config{}), Vendors{}), http.MethodGet, target)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/?signin=failed" {
			t.Errorf("%s: status %d, sent to %q", target, rec.Code, rec.Header().Get("Location"))
		}
	}
}
