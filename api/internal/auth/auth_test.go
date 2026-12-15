package auth

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// doorkeeper is a stand-in OpenID Connect provider. Its fields bend its
// answers, one at a time, to the shape of each refusal.
type doorkeeper struct {
	t      *testing.T
	srv    *httptest.Server
	key    *rsa.PrivateKey
	signer *rsa.PrivateKey // signs the tokens; differs from key in one test

	subject    string
	change     func(c map[string]any) // edits the token content
	alg        string
	authError  string // answers the authorization with this error
	tokenFails bool
	swapState  bool
	lastAuth   url.Values
	lastToken  url.Values
}

func newDoorkeeper(t *testing.T) *doorkeeper {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	d := &doorkeeper{t: t, key: key, signer: key, subject: "1234567890", alg: "RS256"}
	mux := http.NewServeMux()
	mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		json.NewEncoder(w).Encode(map[string]string{
			"issuer":                 d.srv.URL,
			"authorization_endpoint": d.srv.URL + "/authorize",
			"token_endpoint":         d.srv.URL + "/token",
			"jwks_uri":               d.srv.URL + "/keys",
		})
	})
	mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
		e := []byte{1, 0, 1}
		json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "kid": "k1", "use": "sig",
			"n": b64(d.key.N.Bytes()), "e": b64(e),
		}}})
	})
	mux.HandleFunc("/authorize", func(w http.ResponseWriter, r *http.Request) {
		d.lastAuth = r.URL.Query()
		back := url.Values{"state": {d.lastAuth.Get("state")}}
		if d.swapState {
			back.Set("state", "someone-else")
		}
		if d.authError != "" {
			back.Set("error", d.authError)
		} else {
			back.Set("code", "the-code")
		}
		http.Redirect(w, r, d.lastAuth.Get("redirect_uri")+"?"+back.Encode(), http.StatusFound)
	})
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		r.ParseForm()
		d.lastToken = r.PostForm
		if d.tokenFails {
			w.WriteHeader(http.StatusBadRequest)
			json.NewEncoder(w).Encode(map[string]string{"error": "invalid_grant"})
			return
		}
		sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
		if b64(sum[:]) != d.lastAuth.Get("code_challenge") {
			t.Errorf("the code verifier does not match the challenge")
		}
		c := map[string]any{
			"iss":   d.srv.URL,
			"sub":   d.subject,
			"aud":   r.PostForm.Get("client_id"),
			"exp":   time.Now().Add(time.Hour).Unix(),
			"nonce": d.lastAuth.Get("nonce"),
			"email": "must-not-be-used",
		}
		if d.change != nil {
			d.change(c)
		}
		json.NewEncoder(w).Encode(map[string]string{"id_token": d.sign(c)})
	})
	d.srv = httptest.NewServer(mux)
	t.Cleanup(d.srv.Close)
	return d
}

func (d *doorkeeper) sign(c map[string]any) string {
	head, _ := json.Marshal(map[string]string{"alg": d.alg, "kid": "k1"})
	body, _ := json.Marshal(c)
	signed := b64(head) + "." + b64(body)
	sum := sha256.Sum256([]byte(signed))
	sig, err := rsa.SignPKCS1v15(rand.Reader, d.signer, crypto.SHA256, sum[:])
	if err != nil {
		d.t.Fatal(err)
	}
	return signed + "." + b64(sig)
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// console is the service side under test, with a browser that keeps cookies.
type console struct {
	srv     *httptest.Server
	browser *http.Client
	who     *Identity
	auth    *Auth
}

func newConsole(t *testing.T, d *doorkeeper) *console {
	c := &console{}
	mux := http.NewServeMux()
	c.srv = httptest.NewServer(mux)
	t.Cleanup(c.srv.Close)
	a := New(Config{
		Issuer:       d.srv.URL,
		ClientID:     "the-console",
		ClientSecret: "the-secret",
		RedirectURL:  c.srv.URL + CallbackPath,

		AllowedSubject: "1234567890",
	})
	c.auth = a
	a.Entered = func(who Identity) { c.who = &who }
	mux.HandleFunc(LoginPath, a.Login)
	mux.HandleFunc(CallbackPath, a.Callback)
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {})
	jar, _ := cookiejar.New(nil)
	c.browser = &http.Client{Jar: jar}
	return c
}

// signIn clicks the button and follows the browser to where it lands.
func (c *console) signIn(t *testing.T) string {
	t.Helper()
	res, err := c.browser.Get(c.srv.URL + LoginPath)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	return res.Request.URL.RequestURI()
}

func TestSignInProvesTheIdentity(t *testing.T) {
	d := newDoorkeeper(t)
	c := newConsole(t, d)
	if got := c.signIn(t); got != "/console" {
		t.Fatalf("landed on %q, want /console", got)
	}
	if c.who == nil || c.who.Subject != "1234567890" || c.who.Issuer != d.srv.URL {
		t.Fatalf("identity = %+v", c.who)
	}
	if got := d.lastAuth.Get("scope"); got != "openid" {
		t.Errorf("asked for scope %q; only the identity is needed", got)
	}
	if d.lastAuth.Get("code_challenge_method") != "S256" || d.lastAuth.Get("response_type") != "code" {
		t.Errorf("not the code flow with PKCE: %v", d.lastAuth)
	}
	if d.lastToken.Get("client_secret") != "the-secret" {
		t.Errorf("the secret did not go to the token endpoint")
	}
	if d.lastAuth.Get("client_secret") != "" {
		t.Errorf("the secret went through the browser")
	}
}

func TestEachSignInUsesFreshValues(t *testing.T) {
	d := newDoorkeeper(t)
	c := newConsole(t, d)
	c.signIn(t)
	first := d.lastAuth
	c.signIn(t)
	for _, k := range []string{"state", "nonce", "code_challenge"} {
		if first.Get(k) == d.lastAuth.Get(k) || len(first.Get(k)) < 40 {
			t.Errorf("%s is repeated or short", k)
		}
	}
}

func TestRefusals(t *testing.T) {
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	cases := []struct {
		name string
		bend func(d *doorkeeper)
		want string
	}{
		{"the answer belongs to another sign-in", func(d *doorkeeper) { d.swapState = true }, "/?signin=failed"},
		{"the doorkeeper answers with an error", func(d *doorkeeper) { d.authError = "server_error" }, "/?signin=failed"},
		{"the person gives up at the doorkeeper", func(d *doorkeeper) { d.authError = "access_denied" }, "/"},
		{"the code is not accepted", func(d *doorkeeper) { d.tokenFails = true }, "/?signin=failed"},
		{"signed by someone else", func(d *doorkeeper) { d.signer = other }, "/?signin=failed"},
		{"no signature kind", func(d *doorkeeper) { d.alg = "none" }, "/?signin=failed"},
		{"issued by someone else", func(d *doorkeeper) { d.change = func(c map[string]any) { c["iss"] = "https://other.example" } }, "/?signin=failed"},
		{"made for another application", func(d *doorkeeper) { d.change = func(c map[string]any) { c["aud"] = "another-app" } }, "/?signin=failed"},
		{"asked for by another application", func(d *doorkeeper) {
			d.change = func(c map[string]any) { c["aud"] = []string{"the-console", "another-app"}; c["azp"] = "another-app" }
		}, "/?signin=failed"},
		{"expired", func(d *doorkeeper) {
			d.change = func(c map[string]any) { c["exp"] = time.Now().Add(-time.Minute).Unix() }
		}, "/?signin=failed"},
		{"from another attempt", func(d *doorkeeper) { d.change = func(c map[string]any) { c["nonce"] = "replayed" } }, "/?signin=failed"},
		{"no attempt mark", func(d *doorkeeper) { d.change = func(c map[string]any) { delete(c, "nonce") } }, "/?signin=failed"},
		{"no subject", func(d *doorkeeper) { d.change = func(c map[string]any) { delete(c, "sub") } }, "/?signin=failed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := newDoorkeeper(t)
			tc.bend(d)
			c := newConsole(t, d)
			if got := c.signIn(t); got != tc.want {
				t.Errorf("landed on %q, want %q", got, tc.want)
			}
			if c.who != nil {
				t.Errorf("an identity was accepted: %+v", c.who)
			}
		})
	}
}

func TestAudienceListWithThisApplicationIsAccepted(t *testing.T) {
	d := newDoorkeeper(t)
	d.change = func(c map[string]any) { c["aud"] = []string{"the-console"}; c["azp"] = "the-console" }
	c := newConsole(t, d)
	if got := c.signIn(t); got != "/console" || c.who == nil {
		t.Fatalf("landed on %q, identity %+v", got, c.who)
	}
}

func TestCallbackWithoutAStartedSignInIsRefused(t *testing.T) {
	d := newDoorkeeper(t)
	c := newConsole(t, d)
	res, err := c.browser.Get(c.srv.URL + CallbackPath + "?code=x&state=y")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if got := res.Request.URL.RequestURI(); got != "/?signin=failed" || c.who != nil {
		t.Fatalf("landed on %q, identity %+v", got, c.who)
	}
}

func TestAnAttemptIsUsedOnce(t *testing.T) {
	d := newDoorkeeper(t)
	c := newConsole(t, d)
	c.signIn(t)
	c.who = nil
	// The same answer again: the attempt was erased from the browser.
	again := c.srv.URL + CallbackPath + "?code=the-code&state=" + url.QueryEscape(d.lastAuth.Get("state"))
	res, err := c.browser.Get(again)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if got := res.Request.URL.RequestURI(); got != "/?signin=failed" || c.who != nil {
		t.Fatalf("landed on %q, identity %+v", got, c.who)
	}
}

func TestTheAttemptCookieIsClosed(t *testing.T) {
	d := newDoorkeeper(t)
	a := New(Config{Issuer: d.srv.URL, ClientID: "c", ClientSecret: "s", RedirectURL: "https://console.example" + CallbackPath})
	w := httptest.NewRecorder()
	a.Login(w, httptest.NewRequest("GET", LoginPath, nil))
	cs := w.Result().Cookies()
	if len(cs) != 1 {
		t.Fatalf("cookies = %v", cs)
	}
	c := cs[0]
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/api/auth" || c.MaxAge <= 0 || c.MaxAge > 600 {
		t.Errorf("cookie = %+v", c)
	}
}

func TestNotConfiguredFailsWithoutLeaving(t *testing.T) {
	a := New(Config{})
	if a.Configured() {
		t.Fatal("an empty configuration counts as configured")
	}
	w := httptest.NewRecorder()
	a.Login(w, httptest.NewRequest("GET", LoginPath, nil))
	if got := w.Result().Header.Get("Location"); got != "/?signin=failed" {
		t.Fatalf("sent to %q", got)
	}
}

func TestADoorkeeperWithAnotherNameIsRefused(t *testing.T) {
	d := newDoorkeeper(t)
	// The configured issuer answers, but describes itself with another name.
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res, err := http.Get(d.srv.URL + r.URL.Path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var v map[string]any
		json.NewDecoder(res.Body).Decode(&v)
		json.NewEncoder(w).Encode(v)
	}))
	defer proxy.Close()
	a := New(Config{Issuer: proxy.URL, ClientID: "c", ClientSecret: "s", RedirectURL: "http://x" + CallbackPath})
	w := httptest.NewRecorder()
	a.Login(w, httptest.NewRequest("GET", LoginPath, nil))
	if got := w.Result().Header.Get("Location"); !strings.HasPrefix(got, "/?signin=failed") {
		t.Fatalf("sent to %q", got)
	}
}

func TestAnotherAccountIsRefused(t *testing.T) {
	d := newDoorkeeper(t)
	d.subject = "999" // a real account, proven by the doorkeeper, but not the operator's
	c := newConsole(t, d)
	if got := c.signIn(t); got != "/?signin=refused" {
		t.Errorf("landed on %q, want /?signin=refused", got)
	}
	if c.who != nil {
		t.Errorf("another account entered: %+v", c.who)
	}
}

func TestAnAccountThatOnlyLooksLikeTheAllowedOneIsRefused(t *testing.T) {
	for _, subject := range []string{"12345678901", "123456789", " 1234567890", "1234567890 "} {
		d := newDoorkeeper(t)
		d.subject = subject
		c := newConsole(t, d)
		if got := c.signIn(t); got != "/?signin=refused" || c.who != nil {
			t.Errorf("subject %q: landed on %q, identity %+v", subject, got, c.who)
		}
	}
}

func TestWithNoAllowedIdentityNobodyEnters(t *testing.T) {
	d := newDoorkeeper(t)
	c := newConsole(t, d)
	c.auth.cfg.AllowedSubject = ""
	d.subject = ""
	if got := c.signIn(t); got == "/console" || c.who != nil {
		t.Errorf("an empty subject entered: landed on %q", got)
	}
	d.subject = "1234567890"
	if got := c.signIn(t); got != "/?signin=refused" || c.who != nil {
		t.Errorf("landed on %q, identity %+v", got, c.who)
	}
}

func TestTheEmailAddressNeverDecides(t *testing.T) {
	d := newDoorkeeper(t)
	d.subject = "999"
	d.change = func(c map[string]any) { c["email"] = "1234567890" }
	c := newConsole(t, d)
	if got := c.signIn(t); got != "/?signin=refused" || c.who != nil {
		t.Errorf("landed on %q, identity %+v", got, c.who)
	}
}

func TestSignInStartsAClosedSession(t *testing.T) {
	d := newDoorkeeper(t)
	c := newConsole(t, d)
	c.signIn(t)
	u, _ := url.Parse(c.srv.URL)
	var found *http.Cookie
	for _, k := range c.browser.Jar.Cookies(u) {
		if k.Name == sessionCookie {
			found = k
		}
	}
	if found == nil {
		t.Fatal("no session after the sign-in")
	}
	req := httptest.NewRequest("GET", "/console", nil)
	req.AddCookie(found)
	if c.auth.Session(req) != SignedIn {
		t.Errorf("the session is not accepted")
	}
	if strings.Contains(found.Value, "1234567890") {
		t.Errorf("the subject number is readable at a glance in the cookie")
	}

	w := httptest.NewRecorder()
	c.auth.startSession(w, Identity{Subject: "1"})
	k := w.Result().Cookies()[0]
	if !k.HttpOnly || k.SameSite != http.SameSiteLaxMode || k.Path != "/" {
		t.Errorf("cookie = %+v", k)
	}
}

func TestARefusedSignInStartsNoSession(t *testing.T) {
	d := newDoorkeeper(t)
	d.subject = "999"
	c := newConsole(t, d)
	c.signIn(t)
	u, _ := url.Parse(c.srv.URL)
	for _, k := range c.browser.Jar.Cookies(u) {
		if k.Name == sessionCookie {
			t.Errorf("a refused account got a session")
		}
	}
}

func TestSignInLeadsBackToWhereTheOperatorWas(t *testing.T) {
	d := newDoorkeeper(t)
	c := newConsole(t, d)
	res, err := c.browser.Get(c.srv.URL + LoginPath + "?next=" + url.QueryEscape("/console/projects/loja"))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if got := res.Request.URL.RequestURI(); got != "/console/projects/loja" {
		t.Errorf("landed on %q", got)
	}
}

func TestReturnPathStaysInsideTheConsole(t *testing.T) {
	for next, want := range map[string]string{
		"/console":               "/console",
		"/console/projects/loja": "/console/projects/loja",
		"":                       "/console",
		"/":                      "/console",
		"https://evil.example":   "/console",
		"//evil.example/console": "/console",
		"/console//evil.example": "/console",
		"/consolex":              "/console",
		"/console/../api/health": "/console",
		"/console\\evil":         "/console",
	} {
		if got := ReturnPath(next); got != want {
			t.Errorf("ReturnPath(%q) = %q, want %q", next, got, want)
		}
	}
}

func TestTheSessionTellsWhenItEnds(t *testing.T) {
	d := newDoorkeeper(t)
	c := newConsole(t, d)
	r := httptest.NewRequest("GET", "/api/session", nil)
	if _, ok := c.auth.SessionEnds(r); ok {
		t.Fatal("no session, and yet it has an end")
	}
	r.AddCookie(SessionForTest(c.auth, "1234567890"))
	ends, ok := c.auth.SessionEnds(r)
	if left := time.Until(ends); !ok || left > SessionLength || left < SessionLength-time.Minute {
		t.Fatalf("got %v, %v", ends, ok)
	}
}
