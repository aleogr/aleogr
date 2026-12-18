package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aleogr/aleogr/api/internal/auth"
	"github.com/aleogr/aleogr/api/internal/dns/cloudflare"
	"github.com/aleogr/aleogr/api/internal/dns/cloudflare/cloudflaretest"
)

const (
	gitHubRaisePath = ConnectionsPath + "/github/raise"
	gitHubLowerPath = ConnectionsPath + "/github/lower"
	gcpRaisePath    = ConnectionsPath + "/gcp/raise"
	gcpLowerPath    = ConnectionsPath + "/gcp/lower"
)

func (h *hosted) lower(path string) string {
	h.t.Helper()
	code, body, _ := h.call("POST", path)
	var a struct{ Reconnect string }
	if code != 200 || json.Unmarshal([]byte(body), &a) != nil {
		h.t.Fatalf("lowering: %d %s", code, body)
	}
	return a.Reconnect
}

func TestAConnectionStartsAtReading(t *testing.T) {
	h := newHosted(t)
	h.connect()
	_, a := h.status()
	gh := a.Connections[0]
	if gh.Access != "read" || gh.Write != nil || gh.Raise != "vendor" || gh.LowerEndsReading {
		t.Fatalf("github: %+v", gh)
	}
	if gcp := a.Connections[1]; gcp.Access != "" || gcp.Raise != "vendor" || !gcp.LowerEndsReading {
		t.Fatalf("gcp, not connected: %+v", gcp)
	}
	if cf := a.Connections[2]; cf.Access != "read" || cf.Raise != "store" || cf.Write != nil {
		t.Fatalf("cloudflare: %+v", cf)
	}
}

func TestRaisingNeedsAReadingThatWorks(t *testing.T) {
	h := newHosted(t)
	if _, _, at := h.call("GET", gitHubRaisePath); at != "/console/connections?github=failed" {
		t.Fatalf("the browser is at %s", at)
	}
	if len(h.writer.Calls) != 0 || len(h.writer.Codes) != 0 || h.cookie(githubWriteCookie) != nil {
		t.Fatal("the app that writes was asked without a reading")
	}
}

func TestRaisingGitHubBorrowsFromTheSecondAppAndLoweringEndsOnlyThat(t *testing.T) {
	h := newHosted(t)
	h.connect()
	if _, _, at := h.call("GET", gitHubRaisePath); at != "/console/connections?github=raised" {
		t.Fatalf("the browser is at %s", at)
	}
	kept := h.cookie(githubWriteCookie)
	if kept == nil || strings.Contains(kept.Value, "ghu_") {
		t.Fatalf("the access to write is not kept sealed: %v", kept)
	}
	_, a := h.status()
	gh := a.Connections[0]
	if gh.Status != "connected" || gh.Access != "write" || gh.Write == nil || gh.Write.Until != "with the session" || gh.Write.Since == nil {
		t.Fatalf("after raising: %+v", gh)
	}
	if got := strings.Join(gh.Write.Reach.Can, ", "); got != "contents: write, metadata: read, pull_requests: write" {
		t.Fatalf("can write: %s", got)
	}
	if got := strings.Join(gh.Reach.Can, ", "); got != "contents: read, metadata: read" {
		t.Fatalf("can read: %s", got)
	}

	if again := h.lower(gitHubLowerPath); again != "" {
		t.Fatalf("lowering asks to connect again: %q", again)
	}
	if len(h.writer.Revoked) != 1 || len(h.writer.Tokens) != 0 || h.cookie(githubWriteCookie) != nil {
		t.Fatalf("the access to write was not given back: %v", h.writer.Revoked)
	}
	if len(h.vendor.Revoked) != 0 {
		t.Fatal("lowering ended the reading")
	}
	if status, a := h.status(); status != "connected" || a.Connections[0].Access != "read" || a.Connections[0].Write != nil {
		t.Fatalf("after lowering: %s %+v", status, a.Connections[0])
	}
}

func TestAnAccessToWriteFromAnotherAccountIsRefusedAndGivenBack(t *testing.T) {
	h := newHosted(t)
	h.connect()
	h.writer.Login = "somebody-else"
	if _, _, at := h.call("GET", gitHubRaisePath); at != "/console/connections?github=failed" {
		t.Fatalf("the browser is at %s", at)
	}
	if h.cookie(githubWriteCookie) != nil || len(h.writer.Revoked) != 1 {
		t.Fatalf("kept %v, given back %v", h.cookie(githubWriteCookie), h.writer.Revoked)
	}
}

func TestSayingNoToWritingKeepsTheReading(t *testing.T) {
	h := newHosted(t)
	h.connect()
	h.writer.Deny = true
	if _, _, at := h.call("GET", gitHubRaisePath); at != "/console/connections?github=cancelled" {
		t.Fatalf("the browser is at %s", at)
	}
	if status, a := h.status(); status != "connected" || a.Connections[0].Access != "read" {
		t.Fatalf("%s %+v", status, a.Connections[0])
	}
}

func TestDisconnectingAndSigningOutGiveBackTheWritingToo(t *testing.T) {
	for _, path := range []string{GitHubDisconnectPath, LogoutPath} {
		h := newHosted(t)
		h.connect()
		h.call("GET", gitHubRaisePath)
		if code, _, _ := h.call("POST", path); code != http.StatusNoContent {
			t.Fatalf("%s: %d", path, code)
		}
		if len(h.writer.Revoked) != 1 || len(h.vendor.Revoked) != 1 || h.cookie(githubWriteCookie) != nil || h.cookie(githubCookie) != nil {
			t.Fatalf("%s: writing %v, reading %v", path, h.writer.Revoked, h.vendor.Revoked)
		}
	}
}

func TestTheAccessToWriteEndsWithTheSession(t *testing.T) {
	h := newHosted(t)
	h.connect()
	h.call("GET", gitHubRaisePath)
	old := h.cookie(githubWriteCookie)
	h.now = h.now.Add(auth.SessionLength + time.Minute)
	h.enter() // a new session
	h.connect()
	u, _ := url.Parse(h.srv.URL)
	h.browser.Jar.SetCookies(u, []*http.Cookie{{Name: githubWriteCookie, Value: old.Value, Path: "/api"}})
	if _, a := h.status(); a.Connections[0].Status != "connected" || a.Connections[0].Access != "read" {
		t.Fatalf("the access to write passed to another session: %+v", a.Connections[0])
	}
}

func TestRaisingGoogleAsksForTheFullAccessAndLoweringEndsEverything(t *testing.T) {
	h := newHosted(t)
	if _, _, at := h.call("GET", GCPConnectPath); at != "/console/connections?gcp=connected" {
		t.Fatalf("the browser is at %s", at)
	}
	if _, _, at := h.call("GET", gcpRaisePath); at != "/console/connections?gcp=raised" {
		t.Fatalf("the browser is at %s", at)
	}
	if h.cloud.LastScope != "https://www.googleapis.com/auth/cloud-platform" {
		t.Fatalf("asked %q", h.cloud.LastScope)
	}
	_, a := h.status()
	gcp := a.Connections[1]
	if gcp.Access != "write" || gcp.Write == nil || len(gcp.Write.Reach.Can) != 1 || !strings.HasPrefix(gcp.Write.Reach.Can[0], "Google Cloud: full access") {
		t.Fatalf("after raising: %+v", gcp)
	}
	if len(gcp.Reach.Can) != 5 {
		t.Fatalf("the reading changed: %v", gcp.Reach.Can)
	}

	if again := h.lower(gcpLowerPath); again != GCPConnectPath {
		t.Fatalf("lowering sends to %q", again)
	}
	if len(h.cloud.Revoked) != 1 || len(h.cloud.Tokens) != 0 || h.cookie(gcpWriteCookie) != nil || h.cookie(gcpCookie) != nil {
		t.Fatalf("given back %v, still working %v", h.cloud.Revoked, h.cloud.Tokens)
	}
	if _, a := h.status(); a.Connections[1].Status != "not connected" {
		t.Fatalf("after lowering: %+v", a.Connections[1])
	}
	// Connecting again is the reading, nothing more.
	h.call("GET", GCPConnectPath)
	if _, a := h.status(); a.Connections[1].Access != "read" || strings.Contains(h.cloud.LastScope, "auth/cloud-platform ") || strings.HasSuffix(h.cloud.LastScope, "auth/cloud-platform") {
		t.Fatalf("after connecting again: %+v, asked %q", a.Connections[1], h.cloud.LastScope)
	}
}

func TestLoweringGoogleWithoutAWritingKeepsTheReading(t *testing.T) {
	h := newHosted(t)
	h.call("GET", GCPConnectPath)
	if again := h.lower(gcpLowerPath); again != "" || len(h.cloud.Revoked) != 0 || h.cookie(gcpCookie) == nil {
		t.Fatalf("again %q, given back %v", again, h.cloud.Revoked)
	}
}

func TestGoogleLendingLessThanWritingIsNotARaise(t *testing.T) {
	h := newHosted(t)
	h.call("GET", GCPConnectPath)
	h.cloud.Grant = []string{"cloud-platform.read-only"}
	if _, _, at := h.call("GET", gcpRaisePath); at != "/console/connections?gcp=cancelled" {
		t.Fatalf("the browser is at %s", at)
	}
	if h.cookie(gcpWriteCookie) != nil {
		t.Fatal("an access that cannot write was kept as the one that writes")
	}
}

func TestWithoutTheSecondAppTheAccessCannotBeRaised(t *testing.T) {
	h := newHosted(t)
	v := h.vendors
	v.GitHubWrite = nil
	h.mux.Handle("/api/other/", http.StripPrefix("/api/other", New(page, h.signIn, v)))
	h.connect()
	code, body, _ := h.call("GET", "/api/other"+ConnectionsPath)
	var a connectionAnswer
	if code != 200 || json.Unmarshal([]byte(body), &a) != nil || a.Connections[0].Raise != "not configured" || a.Connections[0].Access != "read" {
		t.Fatalf("%d %s", code, body)
	}
	if _, _, at := h.call("GET", "/api/other"+gitHubRaisePath); at != "/console/connections?github=failed" {
		t.Fatalf("the browser is at %s", at)
	}
}

// An action that writes asks for the access that can write; at reading, the
// answer says what is missing.
func TestWritingAtReadingSaysWhatIsMissing(t *testing.T) {
	h := newHosted(t)
	c := newConnections(h.vendors, h.signIn)
	h.mux.HandleFunc("GET /api/try-to-write", func(w http.ResponseWriter, r *http.Request) {
		access, err := c.github.useWrite(w, r)
		if err != nil {
			c.github.refuse(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"works": h.writer.Tokens[access.Token]})
	})
	h.wantError("/api/try-to-write", http.StatusConflict, "not connected")
	h.connect()
	h.wantError("/api/try-to-write", http.StatusConflict, "needs write")
	if _, a := h.status(); a.Connections[0].LastError != nil {
		t.Fatalf("missing the writing is no failure of the vendor: %+v", a.Connections[0].LastError)
	}
	h.call("GET", gitHubRaisePath)
	if code, body, _ := h.call("GET", "/api/try-to-write"); code != 200 || !strings.Contains(body, "true") {
		t.Fatalf("raised: %d %s", code, body)
	}
	// The vendor took the writing back: the level is at reading again.
	h.writer.Tokens = map[string]bool{}
	if _, a := h.status(); a.Connections[0].Status != "connected" || a.Connections[0].Access != "read" {
		t.Fatalf("after the vendor took it back: %+v", a.Connections[0])
	}
	h.wantError("/api/try-to-write", http.StatusConflict, "needs write")
}

func TestASecondTokenInTheStoreRaisesCloudflare(t *testing.T) {
	h := newHosted(t)
	v := h.vendors
	v.CloudflareWrite = cloudflare.New(cloudflare.Config{Token: cloudflaretest.WriteToken, ZoneID: cloudflaretest.ZoneID,
		BaseURL: h.dns.Srv.URL, Now: func() time.Time { return h.now }})
	h.mux.Handle("/api/other/", http.StripPrefix("/api/other", New(page, h.signIn, v)))
	read := func() connectionAnswer {
		code, body, _ := h.call("GET", "/api/other"+ConnectionsPath)
		var a connectionAnswer
		if code != 200 || json.Unmarshal([]byte(body), &a) != nil || len(a.Connections) != 3 {
			t.Fatalf("%d %s", code, body)
		}
		return a
	}
	cf := read().Connections[2]
	if cf.Status != "connected" || cf.Access != "write" || cf.Raise != "store" || cf.Write == nil || cf.Write.Until != "no end" ||
		len(cf.Write.Reach.Can) != 1 {
		t.Fatalf("with a second token: %+v", cf)
	}
	h.dns.WriteRevoked = true
	if cf := read().Connections[2]; cf.Status != "connected" || cf.Access != "read" || cf.Write != nil {
		t.Fatalf("with the second token taken back: %+v", cf)
	}
}
