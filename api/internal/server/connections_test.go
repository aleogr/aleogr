package server

import (
	"context"
	"encoding/json"
	doorcf "github.com/aleogr/aleogr/api/internal/door/cloudflare"
	doortest "github.com/aleogr/aleogr/api/internal/door/cloudflare/cloudflaretest"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aleogr/aleogr/api/internal/auth"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp/gcptest"
	"github.com/aleogr/aleogr/api/internal/dns/cloudflare"
	"github.com/aleogr/aleogr/api/internal/dns/cloudflare/cloudflaretest"
	"github.com/aleogr/aleogr/api/internal/own"
	"github.com/aleogr/aleogr/api/internal/own/owntest"
	"github.com/aleogr/aleogr/api/internal/repository/github"
	"github.com/aleogr/aleogr/api/internal/repository/github/githubtest"
	"github.com/aleogr/aleogr/api/internal/seal"
	"github.com/aleogr/aleogr/api/internal/task/cloudtasks"
	"github.com/aleogr/aleogr/api/internal/task/firestore"
)

// hosted is the service on an address, the vendor beside it, and a browser
// that keeps cookies, signed in as the operator.
type hosted struct {
	t       *testing.T
	table   string
	now     time.Time
	vendor  *githubtest.Vendor
	writer  *githubtest.Vendor // the second app, the one that can write
	vendors Vendors
	mux     *http.ServeMux
	cloud   *gcptest.Vendor
	dns     *cloudflaretest.Vendor
	door    *doortest.Vendor // Cloudflare as the door family calls it
	own     *owntest.Vendor  // the cloud the service runs in: the notebook and the queue
	signIn  *auth.Auth
	srv     *httptest.Server
	browser *http.Client
}

const validFile = "../../../docs/project.example.json"

func newHosted(t *testing.T) *hosted { return newHostedWith(t, gcptest.BillingTable) }

// newHostedWith starts the console told where the billing export is (or
// not told, with an empty table).
func newHostedWith(t *testing.T, table string) *hosted {
	h := &hosted{table: table, t: t, now: time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC), vendor: githubtest.New(t), writer: githubtest.New(t), cloud: gcptest.New(t), dns: cloudflaretest.New(t), door: doortest.New(t), own: owntest.New(t)}
	clock := func() time.Time { return h.now }
	key := []byte("a key only for this test, 32 bytes long")
	h.signIn = auth.New(auth.Config{AllowedSubject: "42", SessionKey: key, Now: clock})
	mux := http.NewServeMux()
	h.mux = mux
	h.srv = httptest.NewServer(mux)
	t.Cleanup(h.srv.Close)
	h.writer.Permissions = map[string]any{"contents": "write", "metadata": "read", "pull_requests": "write"}
	h.vendors = Vendors{
		Sealer: seal.New(key),
		Now:    clock,
		OwnBox: func(context.Context) (string, error) { return gcptest.BillingProject, nil },
		GitHub: github.New(github.Config{ClientID: githubtest.ClientID, ClientSecret: githubtest.ClientSecret,
			RedirectURL: h.srv.URL + GitHubCallbackPath, WebURL: h.vendor.Srv.URL, APIURL: h.vendor.Srv.URL, Now: clock}),
		GitHubWrite: github.New(github.Config{ClientID: githubtest.ClientID, ClientSecret: githubtest.ClientSecret,
			RedirectURL: h.srv.URL + GitHubCallbackPath, WebURL: h.writer.Srv.URL, APIURL: h.writer.Srv.URL, Now: clock}),
		GCP: gcp.New(gcp.Config{ClientID: gcptest.ClientID, ClientSecret: gcptest.ClientSecret,
			RedirectURL: h.srv.URL + GCPCallbackPath, BaseURL: h.cloud.Srv.URL, BillingTable: h.table, Now: clock}),
		Cloudflare: cloudflare.New(cloudflare.Config{Token: cloudflaretest.Token, ZoneID: cloudflaretest.ZoneID,
			BaseURL: h.dns.Srv.URL, Now: clock}),
		Door: doorcf.New(doorcf.Config{Token: doortest.Token, ReadToken: doortest.ReadToken, ZoneID: doortest.Zone, BaseURL: h.door.Server.URL}),
	}
	identity := &own.Identity{BaseURL: h.own.Srv.URL}
	h.vendors.Notebook = firestore.New(identity, h.own.Srv.URL)
	h.vendors.Queue = cloudtasks.New(cloudtasks.Config{Identity: identity, Sealer: h.vendors.Sealer, Queue: owntest.Queue,
		Target: h.srv.URL + WakePath, BaseURL: h.own.Srv.URL, Now: clock})
	mux.Handle("/", New(page, h.signIn, h.vendors))
	jar, _ := cookiejar.New(nil)
	h.browser = &http.Client{Jar: jar}
	h.enter()
	h.vendor.Installs = []githubtest.Install{{ID: 1, Account: "operator", Selection: "selected",
		Repos: []string{"operator/loja", "operator/broken", "operator/notes"}}}
	h.writer.Installs = []githubtest.Install{{ID: 2, Account: "operator", Selection: "selected", Repos: []string{"operator/loja"}}}
	example, err := os.ReadFile(validFile)
	if err != nil {
		t.Fatal(err)
	}
	h.vendor.Files["operator/loja"] = string(example)
	h.vendor.Files["operator/broken"] = `{"version": 2}`
	return h
}

// enter signs the operator in: a new session in the browser.
func (h *hosted) enter() {
	u, _ := url.Parse(h.srv.URL)
	h.browser.Jar.SetCookies(u, []*http.Cookie{auth.SessionForTest(h.signIn, "42")})
}

func (h *hosted) cookie(name string) *http.Cookie {
	u, _ := url.Parse(h.srv.URL + "/api/x")
	for _, c := range h.browser.Jar.Cookies(u) {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// call asks the service and returns the status, the body and where the
// browser ended.
func (h *hosted) call(method, path string) (int, string, string) {
	h.t.Helper()
	req, _ := http.NewRequest(method, h.srv.URL+path, nil)
	res, err := h.browser.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(body), res.Request.URL.RequestURI()
}

func (h *hosted) connect() {
	h.t.Helper()
	if _, _, at := h.call("GET", GitHubConnectPath); at != "/console/connections?github=connected" {
		h.t.Fatalf("after connecting the browser is at %s", at)
	}
}

type connectionAnswer struct {
	Connections []struct {
		Family, Vendor, Status, Account, Kept, Until string
		Access, Raise                                string
		LowerEndsReading                             bool
		Write                                        *struct {
			Until string
			Since *time.Time
			Reach *struct{ Can []string }
		}
		Since *time.Time
		Reach *struct {
			Accounts, Can []string
			Sees, Manage  string
		}
		LastError *struct {
			What string
			When time.Time
		}
	}
}

func (h *hosted) status() (string, connectionAnswer) {
	h.t.Helper()
	code, body, _ := h.call("GET", ConnectionsPath)
	var a connectionAnswer
	if code != 200 || json.Unmarshal([]byte(body), &a) != nil || len(a.Connections) != 3 || a.Connections[0].Vendor != "github" || a.Connections[1].Vendor != "gcp" || a.Connections[2].Vendor != "cloudflare" {
		h.t.Fatalf("connections: %d %s", code, body)
	}
	return a.Connections[0].Status, a
}

func (h *hosted) wantError(path string, code int, word string) {
	h.t.Helper()
	got, body, _ := h.call("GET", path)
	var e struct{ Error string }
	_ = json.Unmarshal([]byte(body), &e)
	if got != code || e.Error != word {
		h.t.Fatalf("%s: got %d %s, want %d %q", path, got, body, code, word)
	}
}

func TestBeforeConnectingNothingOfTheVendorIsRead(t *testing.T) {
	h := newHosted(t)
	if status, a := h.status(); status != "not connected" || a.Connections[0].Vendor != "github" || a.Connections[0].Family != "repository" {
		t.Fatalf("got %+v", a)
	}
	h.wantError(RepositoriesPath, http.StatusConflict, "not connected")
	h.wantError(RepositoriesPath+"/operator/loja/project", http.StatusConflict, "not connected")
	if len(h.vendor.Calls) != 0 {
		t.Fatalf("the vendor was called: %v", h.vendor.Calls)
	}
}

func TestConnectingBorrowsTheAccessAndTellsWhatItReaches(t *testing.T) {
	h := newHosted(t)
	h.connect()
	status, a := h.status()
	c := a.Connections[0]
	if status != "connected" || c.Account != "operator" || c.Since == nil || !c.Since.Equal(h.now) || c.Until != "with the session" {
		t.Fatalf("got %+v", c)
	}
	if c.Reach == nil || strings.Join(c.Reach.Can, ", ") != "contents: read, metadata: read" || strings.Join(c.Reach.Accounts, ",") != "operator" {
		t.Fatalf("got %+v", c.Reach)
	}
	if !strings.Contains(c.Kept, "cookie") || c.LastError != nil {
		t.Fatalf("got %+v", c)
	}
}

func TestTheBorrowedAccessNeverShows(t *testing.T) {
	h := newHosted(t)
	h.connect()
	kept := h.cookie(githubCookie)
	if kept == nil {
		t.Fatal("no cookie keeps the access")
	}
	var tokens []string
	for tok := range h.vendor.Tokens {
		tokens = append(tokens, tok)
	}
	for ren := range h.vendor.Renewals {
		tokens = append(tokens, ren)
	}
	if len(tokens) != 2 {
		t.Fatalf("the vendor lent %v", tokens)
	}
	_, connections, _ := h.call("GET", ConnectionsPath)
	_, repositories, _ := h.call("GET", RepositoriesPath)
	for _, tok := range tokens {
		for where, text := range map[string]string{"the cookie": kept.Value, "connections": connections, "repositories": repositories} {
			if strings.Contains(text, tok) {
				t.Errorf("%s shows in %s", tok, where)
			}
		}
	}
}

func TestTheCookieOfTheAccessIsClosedToTheScreen(t *testing.T) {
	for name, path := range map[string]string{githubCookie: GitHubConnectPath, gcpCookie: GCPConnectPath} {
		h := newHosted(t)
		h.browser.CheckRedirect = func(req *http.Request, _ []*http.Request) error {
			if strings.HasPrefix(req.URL.Path, "/console") {
				return http.ErrUseLastResponse
			}
			return nil
		}
		res, err := h.browser.Get(h.srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, c := range res.Cookies() {
			if c.Name == name {
				found = true
				if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.MaxAge <= 0 || c.MaxAge > int(auth.SessionLength/time.Second) {
					t.Fatalf("got %+v", c)
				}
			}
		}
		if !found {
			t.Fatalf("%s was not kept", name)
		}
	}
}

func TestRepositoriesAreListedWithWhichAreManaged(t *testing.T) {
	h := newHosted(t)
	h.connect()
	code, body, _ := h.call("GET", RepositoriesPath)
	var a struct {
		Repositories []struct {
			Name, Owner, Visibility, Link, ID string
			Managed                           bool
			Properties                        map[string]any
		}
		ReadAt time.Time
	}
	if code != 200 || json.Unmarshal([]byte(body), &a) != nil || len(a.Repositories) != 3 {
		t.Fatalf("got %d %s", code, body)
	}
	managed := map[string]bool{}
	for _, r := range a.Repositories {
		managed[r.Name] = r.Managed
		if r.Owner != "operator" || r.Link == "" || r.ID == "" || r.Properties["default_branch"] != "main" {
			t.Errorf("got %+v", r)
		}
	}
	if !managed["loja"] || !managed["broken"] || managed["notes"] || !a.ReadAt.Equal(h.now) {
		t.Fatalf("got %v at %v", managed, a.ReadAt)
	}
}

type projectAnswer struct {
	Found    bool
	Valid    bool
	Commit   string
	Link     string
	Problems []struct{ Where, What string }
	Content  map[string]any
}

func (h *hosted) project(name string) projectAnswer {
	h.t.Helper()
	code, body, _ := h.call("GET", RepositoriesPath+"/operator/"+name+"/project")
	var a projectAnswer
	if code != 200 || json.Unmarshal([]byte(body), &a) != nil {
		h.t.Fatalf("%s: got %d %s", name, code, body)
	}
	return a
}

func TestAProjectFileIsReadAndValidated(t *testing.T) {
	h := newHosted(t)
	h.connect()
	a := h.project("loja")
	if !a.Found || !a.Valid || len(a.Problems) != 0 || a.Commit != "c0ffee" || a.Link == "" || a.Content["name"] != "loja" {
		t.Fatalf("got %+v", a)
	}
}

func TestAnInvalidProjectFileShowsWhy(t *testing.T) {
	h := newHosted(t)
	h.connect()
	a := h.project("broken")
	if !a.Found || a.Valid || len(a.Problems) < 2 {
		t.Fatalf("got %+v", a)
	}
	if a.Problems[0].What == "" || a.Content["version"] != float64(2) {
		t.Fatalf("got %+v", a)
	}
	h.vendor.Files["operator/broken"] = `{"version": 1,`
	if a := h.project("broken"); a.Valid || len(a.Problems) != 1 || !strings.Contains(a.Problems[0].What, "not valid JSON") || a.Content != nil {
		t.Fatalf("got %+v", a)
	}
}

func TestARepositoryWithoutAFileSaysSo(t *testing.T) {
	h := newHosted(t)
	h.connect()
	if a := h.project("notes"); a.Found || a.Valid {
		t.Fatalf("got %+v", a)
	}
	h.wantError(RepositoriesPath+"/operator/elsewhere/project", http.StatusNotFound, "not found")
}

func TestDisconnectingEndsTheAccessHereAndAtTheVendor(t *testing.T) {
	h := newHosted(t)
	h.connect()
	if code, _, _ := h.call("POST", GitHubDisconnectPath); code != http.StatusNoContent {
		t.Fatalf("got %d", code)
	}
	if status, _ := h.status(); status != "not connected" {
		t.Fatalf("got %s", status)
	}
	if len(h.vendor.Revoked) != 1 || len(h.vendor.Tokens) != 0 || h.cookie(githubCookie) != nil {
		t.Fatalf("revoked %v, still good %v", h.vendor.Revoked, h.vendor.Tokens)
	}
	if code, _, _ := h.call("GET", GitHubDisconnectPath); code == http.StatusNoContent {
		t.Fatal("a link must not be able to disconnect")
	}
}

func TestSigningOutEndsTheBorrowedAccessToo(t *testing.T) {
	h := newHosted(t)
	h.connect()
	if code, _, _ := h.call("POST", LogoutPath); code != http.StatusNoContent {
		t.Fatalf("got %d", code)
	}
	if len(h.vendor.Revoked) != 1 || h.cookie(githubCookie) != nil {
		t.Fatalf("revoked %v, cookie %v", h.vendor.Revoked, h.cookie(githubCookie))
	}
}

func TestTheAccessEndsWithTheSession(t *testing.T) {
	h := newHosted(t)
	h.connect()
	old := h.cookie(githubCookie)
	h.now = h.now.Add(auth.SessionLength + time.Minute)
	h.enter() // a new session
	u, _ := url.Parse(h.srv.URL)
	h.browser.Jar.SetCookies(u, []*http.Cookie{{Name: githubCookie, Value: old.Value, Path: "/api"}})
	if status, _ := h.status(); status != "not connected" {
		t.Fatalf("the access of the previous session still counts: %s", status)
	}
	h.wantError(RepositoriesPath, http.StatusConflict, "not connected")
}

func TestSayingNoAtTheVendorConnectsNothing(t *testing.T) {
	h := newHosted(t)
	h.vendor.Deny = true
	if _, _, at := h.call("GET", GitHubConnectPath); at != "/console/connections?github=cancelled" {
		t.Fatalf("the browser is at %s", at)
	}
	if status, _ := h.status(); status != "not connected" {
		t.Fatalf("got %s", status)
	}
}

func TestAReturnThatWasNotStartedHereIsRefused(t *testing.T) {
	h := newHosted(t)
	h.vendor.Codes["stolen"] = githubtest.Challenge("x")
	for _, path := range []string{GitHubCallbackPath + "?code=stolen&state=guess", GitHubCallbackPath + "?code=stolen"} {
		if _, _, at := h.call("GET", path); at != "/console/connections?github=failed" {
			t.Fatalf("the browser is at %s", at)
		}
	}
	if status, _ := h.status(); status != "not connected" || len(h.vendor.Tokens) != 0 {
		t.Fatalf("got %s, tokens %v", status, h.vendor.Tokens)
	}
}

func TestTheAccessIsRenewedWhileTheSessionLasts(t *testing.T) {
	h := newHosted(t)
	h.connect()
	before := h.cookie(githubCookie).Value
	h.now = h.now.Add(8*time.Hour - time.Minute) // the access is about to end; the session is not
	if code, body, _ := h.call("GET", RepositoriesPath); code != 200 {
		t.Fatalf("got %d %s", code, body)
	}
	if h.cookie(githubCookie).Value == before || len(h.vendor.Renewals) != 1 {
		t.Fatal("the renewed access was not kept")
	}
	if status, a := h.status(); status != "connected" || !a.Connections[0].Since.Equal(time.Date(2026, 1, 1, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("got %+v", a)
	}
}

func TestWhenTheRenewalFailsTheConnectionIsExpired(t *testing.T) {
	h := newHosted(t)
	h.connect()
	clear(h.vendor.Renewals)
	h.now = h.now.Add(8 * time.Hour)
	h.wantError(RepositoriesPath, http.StatusConflict, "expired")
	status, a := h.status()
	if status != "expired" || a.Connections[0].LastError == nil || !a.Connections[0].LastError.When.Equal(h.now) {
		t.Fatalf("got %+v", a)
	}
	h.connect()
	if status, _ := h.status(); status != "connected" {
		t.Fatalf("connecting again: %s", status)
	}
}

func TestAnAccessTakenBackAtTheVendorShowsAsExpired(t *testing.T) {
	h := newHosted(t)
	h.connect()
	clear(h.vendor.Tokens)
	h.wantError(RepositoriesPath, http.StatusConflict, "expired")
	if status, _ := h.status(); status != "expired" {
		t.Fatalf("got %s", status)
	}
}

func TestAFailureOfTheVendorIsToldAndRemembered(t *testing.T) {
	h := newHosted(t)
	h.connect()
	h.vendor.Fail = func(w http.ResponseWriter, _ *http.Request) bool {
		w.WriteHeader(http.StatusServiceUnavailable)
		return true
	}
	h.wantError(RepositoriesPath, http.StatusFailedDependency, "vendor unavailable")
	h.vendor.Fail = nil
	status, a := h.status()
	if status != "connected" || a.Connections[0].LastError == nil || !strings.Contains(a.Connections[0].LastError.What, "vendor unavailable") {
		t.Fatalf("got %+v", a)
	}
}

func TestWithoutItsSettingsTheConnectionSaysSo(t *testing.T) {
	w := newWorld("42")
	session := auth.SessionForTest(w.signIn, "42")
	rec := w.do("GET", ConnectionsPath, session)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"status":"not configured"`) {
		t.Fatalf("got %d %s", rec.Code, rec.Body)
	}
	if rec := w.do("GET", GitHubConnectPath, session); rec.Header().Get("Location") != "/console/connections?github=failed" {
		t.Fatalf("got %d to %q", rec.Code, rec.Header().Get("Location"))
	}
	if rec := w.do("GET", RepositoriesPath, session); rec.Code != http.StatusConflict {
		t.Fatalf("got %d", rec.Code)
	}
	if rec := w.do("GET", GCPConnectPath, session); rec.Header().Get("Location") != "/console/connections?gcp=failed" {
		t.Fatalf("got %d to %q", rec.Code, rec.Header().Get("Location"))
	}
	for _, path := range []string{CloudPath, CloudPath + "/boxes", CloudPath + "/boxes/some-box/resources"} {
		if rec := w.do("GET", path, session); rec.Code != http.StatusConflict {
			t.Fatalf("%s: got %d", path, rec.Code)
		}
	}
}

func TestConnectionsNeedTheSession(t *testing.T) {
	w := newWorld("42")
	for _, path := range []string{ConnectionsPath, GitHubConnectPath, GitHubCallbackPath + "?code=x&state=y", RepositoriesPath, RepositoriesPath + "/a/b/project"} {
		if rec := w.do("GET", path); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: got %d", path, rec.Code)
		}
	}
	if rec := w.do("POST", GitHubDisconnectPath); rec.Code != http.StatusUnauthorized {
		t.Errorf("disconnect: got %d", rec.Code)
	}
}

func TestAReturnWithAnotherStateIsRefused(t *testing.T) {
	h := newHosted(t)
	// The attempt starts here, and the vendor answers it with a good code;
	// the browser comes back with a state that is not the attempt's.
	h.browser.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	res, err := h.browser.Get(h.srv.URL + GitHubConnectPath)
	if err != nil {
		t.Fatal(err)
	}
	res, err = h.browser.Get(res.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	back, _ := url.Parse(res.Header.Get("Location"))
	q := back.Query()
	q.Set("state", "another")
	h.browser.CheckRedirect = nil
	if _, _, at := h.call("GET", GitHubCallbackPath+"?"+q.Encode()); at != "/console/connections?github=failed" {
		t.Fatalf("the browser is at %s", at)
	}
	if status, _ := h.status(); status != "not connected" || len(h.vendor.Tokens) != 0 {
		t.Fatalf("got %s, tokens %v", status, h.vendor.Tokens)
	}
}

func TestTheSessionSaysTheDoorkeeperAndSinceWhenAndNoName(t *testing.T) {
	h := newHosted(t)
	code, body, _ := h.call("GET", SessionPath)
	var got struct {
		SignedIn     bool
		Doorkeeper   string
		Since, Until time.Time
	}
	if code != 200 || json.Unmarshal([]byte(body), &got) != nil {
		t.Fatalf("session: %d %s", code, body)
	}
	if !got.SignedIn || got.Doorkeeper != "google" || !got.Since.Equal(h.now) || !got.Until.Equal(h.now.Add(auth.SessionLength)) {
		t.Errorf("got %+v", got)
	}
	// The account's number, an e-mail or a name never come.
	if strings.Contains(body, "42") || strings.Contains(body, "@") || strings.Contains(body, "sub") {
		t.Errorf("the session names who is in: %s", body)
	}
}
