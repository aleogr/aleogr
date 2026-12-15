// Package auth is the sign-in of the console, with the open standard OpenID
// Connect (authorization code flow with PKCE). The doorkeeper is whatever
// issuer the configuration names; nothing here is specific to one vendor.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	// LoginPath starts a sign-in; CallbackPath is where the doorkeeper
	// sends the browser back.
	LoginPath    = "/api/auth/login"
	CallbackPath = "/api/auth/callback"

	flowCookie  = "aleogr_signin"
	flowMaxAge  = 10 * time.Minute
	cacheMaxAge = time.Hour
	maxBody     = 1 << 20

	// Where the browser lands. The screen reads the reason from the address.
	pathAfterSignIn = "/console"
	pathCancelled   = "/"
	pathFailed      = "/?signin=failed"
	pathRefused     = "/?signin=refused"
)

// Config says who the doorkeeper is and how the console presents itself to
// it. It comes from the service configuration, never from the repository.
type Config struct {
	Issuer       string // for example https://accounts.example
	ClientID     string
	ClientSecret string
	RedirectURL  string // the public address of CallbackPath

	// AllowedSubject is the one account that may enter: its internal subject
	// number at the issuer, never an e-mail address. Empty: nobody enters.
	AllowedSubject string

	// SessionKey signs the sessions. Empty: a key made at start, so every
	// restart of the service ends the sessions.
	SessionKey []byte

	HTTP *http.Client     // nil: a client with a short timeout
	Now  func() time.Time // nil: time.Now
}

// Identity is who signed in, as the doorkeeper tells it: the issuer and the
// account's internal subject number. No name and no e-mail address.
type Identity struct {
	Issuer  string
	Subject string
}

// Auth holds the sign-in handlers.
type Auth struct {
	cfg Config

	// Entered, when set, is told each time the allowed identity signs in.
	Entered func(who Identity)

	mu        sync.Mutex
	provider  *provider
	fetchedAt time.Time
	keys      map[string]jwk
	keysAt    time.Time
}

type provider struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
}

// flow is what one sign-in attempt must remember between leaving for the
// doorkeeper and coming back. It lives in a short-lived cookie.
type flow struct {
	State    string `json:"s"`
	Nonce    string `json:"n"`
	Verifier string `json:"v"`
	Next     string `json:"p"` // the console page to go back to
}

// New returns the sign-in for cfg.
func New(cfg Config) *Auth {
	cfg.Issuer = strings.TrimRight(cfg.Issuer, "/")
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: 10 * time.Second}
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if len(cfg.SessionKey) == 0 {
		cfg.SessionKey = make([]byte, 32)
		if _, err := rand.Read(cfg.SessionKey); err != nil {
			panic(err)
		}
	}
	return &Auth{cfg: cfg}
}

// Configured tells whether every needed value was given.
func (a *Auth) Configured() bool {
	c := a.cfg
	return c.Issuer != "" && c.ClientID != "" && c.ClientSecret != "" && c.RedirectURL != ""
}

// Login sends the browser to the doorkeeper.
func (a *Auth) Login(w http.ResponseWriter, r *http.Request) {
	if !a.Configured() {
		a.fail(w, r, errors.New("sign-in is not configured"))
		return
	}
	p, err := a.discover(r.Context())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	f := flow{State: random(), Nonce: random(), Verifier: random(), Next: ReturnPath(r.URL.Query().Get("next"))}
	a.setFlow(w, &f)

	challenge := sha256.Sum256([]byte(f.Verifier))
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {a.cfg.ClientID},
		"redirect_uri":          {a.cfg.RedirectURL},
		"scope":                 {"openid"},
		"state":                 {f.State},
		"nonce":                 {f.Nonce},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(challenge[:])},
		"code_challenge_method": {"S256"},
		"prompt":                {"select_account"},
	}
	sep := "?"
	if strings.Contains(p.AuthorizationEndpoint, "?") {
		sep = "&"
	}
	http.Redirect(w, r, p.AuthorizationEndpoint+sep+q.Encode(), http.StatusSeeOther)
}

// Callback receives the browser back from the doorkeeper, proves the
// sign-in and hands the identity to OnSignIn.
func (a *Auth) Callback(w http.ResponseWriter, r *http.Request) {
	f, err := a.takeFlow(w, r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	q := r.URL.Query()
	if subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(f.State)) != 1 {
		a.fail(w, r, errors.New("the answer does not belong to this sign-in (state)"))
		return
	}
	if e := q.Get("error"); e != "" {
		if e == "access_denied" { // the person gave up at the doorkeeper
			http.Redirect(w, r, pathCancelled, http.StatusSeeOther)
			return
		}
		a.fail(w, r, fmt.Errorf("the doorkeeper answered %q", e))
		return
	}
	code := q.Get("code")
	if code == "" {
		a.fail(w, r, errors.New("the answer has no code"))
		return
	}
	token, err := a.exchange(r.Context(), code, f.Verifier)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	who, err := a.verify(r.Context(), token, f.Nonce)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if !a.allowed(who) {
		// The log names the subject so the operator can find the number of
		// their own account. The browser learns nothing about who may enter.
		log.Printf("sign-in refused: subject %q is not the allowed identity", who.Subject)
		http.Redirect(w, r, pathRefused, http.StatusSeeOther)
		return
	}
	if a.Entered != nil {
		a.Entered(who)
	}
	a.startSession(w, who)
	http.Redirect(w, r, ReturnPath(f.Next), http.StatusSeeOther)
}

// allowed tells whether who is the one identity that may enter. The issuer
// was already proven to be the configured one.
func (a *Auth) allowed(who Identity) bool {
	want := a.cfg.AllowedSubject
	return want != "" && subtle.ConstantTimeCompare([]byte(who.Subject), []byte(want)) == 1
}

// fail logs the reason for the operator and tells the browser only that it
// did not work.
func (a *Auth) fail(w http.ResponseWriter, r *http.Request, err error) {
	log.Printf("sign-in failed: %v", err)
	http.Redirect(w, r, pathFailed, http.StatusSeeOther)
}

func (a *Auth) setFlow(w http.ResponseWriter, f *flow) {
	c := &http.Cookie{
		Name:     flowCookie,
		Path:     "/api/auth",
		HttpOnly: true,
		Secure:   strings.HasPrefix(a.cfg.RedirectURL, "https://"),
		SameSite: http.SameSiteLaxMode,
	}
	if f == nil {
		c.MaxAge = -1
	} else {
		raw, _ := json.Marshal(f)
		c.Value = base64.RawURLEncoding.EncodeToString(raw)
		c.MaxAge = int(flowMaxAge / time.Second)
	}
	http.SetCookie(w, c)
}

// takeFlow reads the attempt and erases it: an attempt is used once.
func (a *Auth) takeFlow(w http.ResponseWriter, r *http.Request) (flow, error) {
	var f flow
	c, err := r.Cookie(flowCookie)
	if err != nil {
		return f, errors.New("no sign-in was started in this browser")
	}
	a.setFlow(w, nil)
	raw, err := base64.RawURLEncoding.DecodeString(c.Value)
	if err != nil || json.Unmarshal(raw, &f) != nil || f.State == "" || f.Nonce == "" || f.Verifier == "" {
		return f, errors.New("the started sign-in cannot be read")
	}
	return f, nil
}

// discover reads the doorkeeper's own description of itself.
func (a *Auth) discover(ctx context.Context) (*provider, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.provider != nil && a.cfg.Now().Sub(a.fetchedAt) < cacheMaxAge {
		return a.provider, nil
	}
	var p provider
	if err := a.getJSON(ctx, a.cfg.Issuer+"/.well-known/openid-configuration", &p); err != nil {
		return nil, fmt.Errorf("reading the doorkeeper's description: %w", err)
	}
	if p.Issuer != a.cfg.Issuer {
		return nil, fmt.Errorf("the doorkeeper calls itself %q, not the configured issuer", p.Issuer)
	}
	if p.AuthorizationEndpoint == "" || p.TokenEndpoint == "" || p.JWKSURI == "" {
		return nil, errors.New("the doorkeeper's description is incomplete")
	}
	a.provider, a.fetchedAt = &p, a.cfg.Now()
	return a.provider, nil
}

// exchange trades the code for the identity token, directly with the
// doorkeeper.
func (a *Auth) exchange(ctx context.Context, code, verifier string) (string, error) {
	p, err := a.discover(ctx)
	if err != nil {
		return "", err
	}
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {a.cfg.RedirectURL},
		"client_id":     {a.cfg.ClientID},
		"client_secret": {a.cfg.ClientSecret},
		"code_verifier": {verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	res, err := a.cfg.HTTP.Do(req)
	if err != nil {
		return "", fmt.Errorf("trading the code: %w", err)
	}
	defer res.Body.Close()
	var out struct {
		IDToken string `json:"id_token"`
		Error   string `json:"error"`
	}
	body, _ := io.ReadAll(io.LimitReader(res.Body, maxBody))
	_ = json.Unmarshal(body, &out)
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("trading the code: the doorkeeper answered %d %q", res.StatusCode, out.Error)
	}
	if out.IDToken == "" {
		return "", errors.New("trading the code: the answer has no identity token")
	}
	return out.IDToken, nil
}

func (a *Auth) getJSON(ctx context.Context, address string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	res, err := a.cfg.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("status %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(v)
}

func random() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
