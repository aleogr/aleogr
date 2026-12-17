package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/aleogr/aleogr/api/internal/auth"
)

var page = fstest.MapFS{"index.html": {Data: []byte("<html>console</html>")}}

// world is the service with a clock the test moves.
type world struct {
	now    time.Time
	signIn *auth.Auth
	h      http.Handler
}

func newWorld(allowed string) *world {
	w := &world{now: time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)}
	w.signIn = auth.New(auth.Config{
		AllowedSubject: allowed,
		SessionKey:     []byte("a key only for this test, 32 bytes long"),
		Now:            func() time.Time { return w.now },
	})
	w.h = New(page, w.signIn, Vendors{})
	return w
}

func (w *world) do(method, target string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	w.h.ServeHTTP(rec, req)
	return rec
}

func TestWithoutASessionTheConsoleAndTheAPIRefuse(t *testing.T) {
	w := newWorld("42")
	for _, target := range []string{"/console", "/console/", "/console/projects/loja", "/console/../console"} {
		rec := w.do("GET", target)
		if rec.Code != http.StatusSeeOther || !strings.HasPrefix(rec.Header().Get("Location"), "/?next=%2Fconsole") {
			t.Errorf("%s: status %d, sent to %q", target, rec.Code, rec.Header().Get("Location"))
		}
		if strings.Contains(rec.Body.String(), "console</html>") {
			t.Errorf("%s: the console page was served", target)
		}
	}
	for _, target := range []string{SessionPath, "/api/projects", "/api/anything/else"} {
		if rec := w.do("GET", target); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: status %d, want 401", target, rec.Code)
		}
	}
}

func TestWithoutASessionThePublicPartStillAnswers(t *testing.T) {
	w := newWorld("42")
	for _, target := range []string{"/", "/?signin=refused", "/api/health", "/consolex"} {
		if rec := w.do("GET", target); rec.Code != http.StatusOK {
			t.Errorf("%s: status %d, want 200", target, rec.Code)
		}
	}
}

func TestWithASessionTheConsoleAndTheAPIAnswer(t *testing.T) {
	w := newWorld("42")
	c := auth.SessionForTest(w.signIn, "42")
	if rec := w.do("GET", "/console/projects/loja", c); rec.Code != http.StatusOK {
		t.Errorf("console: status %d", rec.Code)
	}
	rec := w.do("GET", SessionPath, c)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"signedIn":true`) {
		t.Errorf("session: status %d, body %s", rec.Code, rec.Body)
	}
	if rec := w.do("GET", "/api/nothing", c); rec.Code != http.StatusNotFound {
		t.Errorf("unknown API path: status %d, want 404", rec.Code)
	}
}

func TestASessionEndsWithTime(t *testing.T) {
	w := newWorld("42")
	c := auth.SessionForTest(w.signIn, "42")
	w.now = w.now.Add(auth.SessionLength - time.Minute)
	if rec := w.do("GET", SessionPath, c); rec.Code != http.StatusOK {
		t.Fatalf("just before the end: status %d", rec.Code)
	}
	w.now = w.now.Add(2 * time.Minute)
	if rec := w.do("GET", SessionPath, c); rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "session ended") {
		t.Errorf("after the end: status %d, body %s", rec.Code, rec.Body)
	}
	rec := w.do("GET", "/console/projects/loja", c)
	if got := rec.Header().Get("Location"); got != "/?next=%2Fconsole%2Fprojects%2Floja&signin=ended" {
		t.Errorf("sent to %q", got)
	}
}

func TestAForgedOrForeignSessionIsRefused(t *testing.T) {
	w := newWorld("42")
	good := auth.SessionForTest(w.signIn, "42")

	// Signed with another key.
	other := auth.New(auth.Config{AllowedSubject: "42", SessionKey: []byte("another key")})
	// A true session of an identity that is not allowed.
	stranger := auth.SessionForTest(w.signIn, "999")
	// The content changed after signing.
	changed := *good
	changed.Value = "x" + good.Value
	// The signature cut off.
	cut := *good
	cut.Value = strings.SplitN(good.Value, ".", 2)[0]

	for name, c := range map[string]*http.Cookie{
		"another key": auth.SessionForTest(other, "42"), "not allowed": stranger,
		"changed": &changed, "no signature": &cut, "empty": {Name: good.Name, Value: ""},
	} {
		if rec := w.do("GET", SessionPath, c); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: status %d, want 401", name, rec.Code)
		}
	}
}

func TestChangingTheAllowedIdentityEndsTheOldSessions(t *testing.T) {
	before := newWorld("42")
	c := auth.SessionForTest(before.signIn, "42")
	after := newWorld("77") // same key, another allowed identity
	if rec := after.do("GET", SessionPath, c); rec.Code != http.StatusUnauthorized {
		t.Errorf("status %d, want 401", rec.Code)
	}
}

func TestSignOutEndsTheSession(t *testing.T) {
	w := newWorld("42")
	c := auth.SessionForTest(w.signIn, "42")
	rec := w.do("POST", LogoutPath, c)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status %d", rec.Code)
	}
	// Signing out erases the session and what was borrowed with it.
	cs := rec.Result().Cookies()
	erased := map[string]bool{}
	for _, got := range cs {
		erased[got.Name] = got.MaxAge < 0 && got.Value == ""
	}
	if len(cs) != 5 || !erased[c.Name] || !erased[githubCookie] || !erased[gcpCookie] || !erased[githubWriteCookie] || !erased[gcpWriteCookie] {
		t.Errorf("the session and the borrowed access were not erased: %v", cs)
	}
	if rec := w.do("GET", LogoutPath, c); rec.Code == http.StatusNoContent {
		t.Errorf("a plain link can sign out")
	}
}
