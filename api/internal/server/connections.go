package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/aleogr/aleogr/api/internal/auth"
	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
	"github.com/aleogr/aleogr/api/internal/repository/github"
	"github.com/aleogr/aleogr/api/internal/seal"
)

const (
	// ConnectionsPath tells the state of each connection.
	ConnectionsPath = "/api/connections"
	// GitHubConnectPath sends the browser to the vendor to authorize;
	// GitHubCallbackPath is where the vendor sends it back.
	GitHubConnectPath    = "/api/connections/github/connect"
	GitHubCallbackPath   = "/api/connections/github/callback"
	GitHubDisconnectPath = "/api/connections/github/disconnect"
	// RepositoriesPath lists the repositories; below it,
	// /{owner}/{name}/project reads and validates a project file.
	RepositoriesPath = "/api/repositories"

	githubCookie  = "aleogr_github"
	connectCookie = "aleogr_connect"
	connectMaxAge = 10 * time.Minute

	// Where the browser lands after the vendor. The screen reads the
	// result from the address.
	afterConnect = "/console/connections?github="

	// An access this close to its end is renewed before it is used.
	renewBefore = 5 * time.Minute
	// How long the answer of a renewal is remembered, for the requests
	// that arrived together with the old access: a renewal works once.
	renewedFor = 2 * time.Minute
)

// Vendors holds the connections of the console. The zero value works: no
// connection is configured.
type Vendors struct {
	Sealer *seal.Sealer     // closes what the browser keeps; nil: a key made at start
	GitHub *github.GitHub   // nil: not configured
	Secure bool             // the console answers on https
	Now    func() time.Time // nil: time.Now
}

// borrowed is what the browser keeps, sealed, about one connection.
type borrowed struct {
	family.Access
	Account string    `json:"a"`
	Since   time.Time `json:"s"`
	// Session is when the session that borrowed it ends: the access counts
	// only inside that session (decision 6).
	Session int64 `json:"x"`
	// Ended: the vendor stopped accepting it.
	Ended bool `json:"e,omitempty"`
}

type attempt struct {
	State    string `json:"s"`
	Verifier string `json:"v"`
}

type failure struct {
	What string    `json:"what"`
	When time.Time `json:"when"`
}

type connections struct {
	Vendors
	signIn *auth.Auth

	mu        sync.Mutex
	lastError *failure
	renewing  sync.Mutex
	renewed   map[string]renewal // by the renewal that was used
}

type renewal struct {
	access family.Access
	at     time.Time
}

func newConnections(v Vendors, signIn *auth.Auth) *connections {
	if v.Now == nil {
		v.Now = time.Now
	}
	if v.Sealer == nil {
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			panic(err)
		}
		v.Sealer = seal.New(key)
	}
	return &connections{Vendors: v, signIn: signIn, renewed: map[string]renewal{}}
}

func (c *connections) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+ConnectionsPath, c.list)
	mux.HandleFunc("GET "+GitHubConnectPath, c.connect)
	mux.HandleFunc("GET "+GitHubCallbackPath, c.callback)
	mux.HandleFunc("POST "+GitHubDisconnectPath, func(w http.ResponseWriter, r *http.Request) {
		c.end(w, r)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET "+RepositoriesPath, c.repositories)
	mux.HandleFunc("GET "+RepositoriesPath+"/{owner}/{name}/project", c.projectFile)
}

func (c *connections) configured() bool { return c.GitHub != nil && c.GitHub.Configured() }

func (c *connections) cookie(w http.ResponseWriter, name, path, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: path, MaxAge: maxAge,
		HttpOnly: true, Secure: c.Secure, SameSite: http.SameSiteLaxMode})
}

// keep hands the access to the browser, sealed, for as long as the session
// lasts.
func (c *connections) keep(w http.ResponseWriter, b borrowed) {
	sealed, err := c.Sealer.Seal(githubCookie, b)
	left := int(time.Unix(b.Session, 0).Sub(c.Now()) / time.Second)
	if err != nil || left <= 0 {
		c.cookie(w, githubCookie, "/api", "", -1)
		return
	}
	c.cookie(w, githubCookie, "/api", sealed, left)
}

// kept reads the access the browser keeps. It counts only when it was
// borrowed in the session the request is in.
func (c *connections) kept(r *http.Request) (borrowed, bool) {
	var b borrowed
	ck, err := r.Cookie(githubCookie)
	if err != nil || c.Sealer.Open(githubCookie, ck.Value, &b) != nil {
		return b, false
	}
	ends, ok := c.signIn.SessionEnds(r)
	return b, ok && ends.Unix() == b.Session
}

func (c *connections) failed(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lastError = &failure{What: err.Error(), When: c.Now().UTC()}
}

// connect sends the browser to the vendor.
func (c *connections) connect(w http.ResponseWriter, r *http.Request) {
	if !c.configured() {
		http.Redirect(w, r, afterConnect+"failed", http.StatusSeeOther)
		return
	}
	a := attempt{State: random(), Verifier: random()}
	sealed, err := c.Sealer.Seal(connectCookie, a)
	if err != nil {
		http.Redirect(w, r, afterConnect+"failed", http.StatusSeeOther)
		return
	}
	c.cookie(w, connectCookie, ConnectionsPath, sealed, int(connectMaxAge/time.Second))
	challenge := sha256.Sum256([]byte(a.Verifier))
	http.Redirect(w, r, c.GitHub.AuthorizeURL(a.State, base64.RawURLEncoding.EncodeToString(challenge[:])), http.StatusSeeOther)
}

// callback receives the browser back from the vendor and borrows the access.
func (c *connections) callback(w http.ResponseWriter, r *http.Request) {
	land := func(result string) { http.Redirect(w, r, afterConnect+result, http.StatusSeeOther) }
	var a attempt
	ck, err := r.Cookie(connectCookie)
	c.cookie(w, connectCookie, ConnectionsPath, "", -1) // an attempt is used once
	q := r.URL.Query()
	if !c.configured() || err != nil || c.Sealer.Open(connectCookie, ck.Value, &a) != nil || a.State == "" ||
		subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(a.State)) != 1 {
		log.Printf("github connection failed: the return does not match an attempt started in this browser")
		land("failed")
		return
	}
	if q.Get("error") != "" || q.Get("code") == "" {
		land("cancelled")
		return
	}
	ends, ok := c.signIn.SessionEnds(r)
	if !ok {
		land("failed")
		return
	}
	access, err := c.GitHub.Exchange(r.Context(), q.Get("code"), a.Verifier)
	if err == nil {
		b := borrowed{Access: access, Since: c.Now().UTC(), Session: ends.Unix()}
		if b.Account, err = c.GitHub.Account(r.Context(), access.Token); err == nil {
			c.keep(w, b)
			land("connected")
			return
		}
	}
	log.Printf("github connection failed: %v", err)
	c.failed(err)
	land("failed")
}

// end gives the access back: it is erased from the browser and taken back
// at the vendor. Nothing else changes there.
func (c *connections) end(w http.ResponseWriter, r *http.Request) {
	var b borrowed
	if ck, err := r.Cookie(githubCookie); err == nil && c.configured() && c.Sealer.Open(githubCookie, ck.Value, &b) == nil && !b.Ended {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		if err := c.GitHub.Revoke(ctx, b.Token); err != nil {
			log.Printf("github: the access was erased here and could not be taken back at the vendor: %v", err)
		}
	}
	c.cookie(w, githubCookie, "/api", "", -1)
}

// use returns an access that works, renewing it when it is about to end.
func (c *connections) use(w http.ResponseWriter, r *http.Request) (string, error) {
	b, ok := c.kept(r)
	switch {
	case !c.configured() || !ok:
		return "", &family.Error{Kind: family.NotConnected}
	case b.Ended:
		return "", &family.Error{Kind: family.Expired}
	case b.TokenEnds.IsZero() || c.Now().Before(b.TokenEnds.Add(-renewBefore)):
		return b.Token, nil
	}
	access, err := c.renew(r.Context(), b.Renewal)
	if err != nil {
		if family.KindOf(err) == family.Expired || family.KindOf(err) == family.Refused {
			err = &family.Error{Kind: family.Expired, Detail: "the access could not be renewed"}
			c.ended(w, b)
		}
		c.failed(err)
		return "", err
	}
	b.Access = access
	c.keep(w, b)
	return b.Token, nil
}

// renew exchanges a renewal once, even when several requests arrive with
// it at the same time.
func (c *connections) renew(ctx context.Context, with string) (family.Access, error) {
	c.renewing.Lock()
	defer c.renewing.Unlock()
	for old, done := range c.renewed {
		if c.Now().Sub(done.at) > renewedFor {
			delete(c.renewed, old)
		}
	}
	if done, ok := c.renewed[with]; ok {
		return done.access, nil
	}
	if with == "" {
		return family.Access{}, &family.Error{Kind: family.Expired}
	}
	access, err := c.GitHub.Renew(ctx, with)
	if err == nil {
		c.renewed[with] = renewal{access: access, at: c.Now()}
	}
	return access, err
}

// ended remembers, in the browser, that the vendor stopped accepting the
// access: the connection shows as expired until the operator connects again.
func (c *connections) ended(w http.ResponseWriter, b borrowed) {
	b.Ended, b.Token, b.Renewal = true, "", ""
	c.keep(w, b)
}

// refuse answers an error of a family in common words.
func (c *connections) refuse(w http.ResponseWriter, r *http.Request, err error) {
	kind := family.KindOf(err)
	status := http.StatusBadGateway
	switch kind {
	case family.NotConnected:
		status = http.StatusConflict
	case family.Expired:
		status = http.StatusConflict
		if b, ok := c.kept(r); ok && !b.Ended {
			c.ended(w, b)
		}
	case family.Refused:
		status = http.StatusForbidden
	case family.NotFound:
		status = http.StatusNotFound
	case family.TooManyCalls:
		status = http.StatusTooManyRequests
	}
	if kind != family.NotConnected && kind != family.NotFound {
		c.failed(err)
	}
	writeJSON(w, status, map[string]string{"error": string(kind), "detail": err.Error()})
}

type connection struct {
	Family    string            `json:"family"`
	Vendor    string            `json:"vendor"`
	Status    string            `json:"status"` // connected, expired, not connected, not configured
	Account   string            `json:"account,omitempty"`
	Kept      string            `json:"kept"`
	Since     *time.Time        `json:"since,omitempty"`
	Until     string            `json:"until,omitempty"`
	Reach     *repository.Reach `json:"reach,omitempty"`
	LastError *failure          `json:"lastError,omitempty"`
}

func (c *connections) list(w http.ResponseWriter, r *http.Request) {
	conn := connection{Family: "repository", Vendor: "github", Status: "not connected",
		Kept: "Borrowed for the session, sealed in a cookie of this browser. Nothing is stored at the service."}
	b, ok := c.kept(r)
	switch {
	case !c.configured():
		conn.Status = "not configured"
	case ok:
		conn.Account, conn.Since = b.Account, &b.Since
		conn.Status = "expired"
		if token, err := c.use(w, r); err == nil {
			conn.Status, conn.Until = "connected", "with the session"
			reach, err := c.GitHub.Reach(r.Context(), token)
			switch {
			case err == nil:
				conn.Reach = &reach
			case family.KindOf(err) == family.Expired:
				conn.Status, conn.Until = "expired", ""
				c.ended(w, b)
				c.failed(err)
			default:
				c.failed(err)
			}
		}
	}
	c.mu.Lock()
	conn.LastError = c.lastError
	c.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"connections": []connection{conn}})
}

func (c *connections) repositories(w http.ResponseWriter, r *http.Request) {
	token, err := c.use(w, r)
	if err != nil {
		c.refuse(w, r, err)
		return
	}
	list, err := c.GitHub.Repositories(r.Context(), token)
	if err != nil {
		c.refuse(w, r, err)
		return
	}
	if list == nil {
		list = []repository.Repository{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"repositories": list, "readAt": c.Now().UTC()})
}

type projectFile struct {
	Found    bool              `json:"found"`
	Valid    bool              `json:"valid"`
	Problems []project.Problem `json:"problems"`
	Commit   string            `json:"commit,omitempty"`
	Link     string            `json:"link,omitempty"`
	ReadAt   time.Time         `json:"readAt"`
	// Content is the file, when it is JSON at all.
	Content json.RawMessage `json:"content,omitempty"`
}

func (c *connections) projectFile(w http.ResponseWriter, r *http.Request) {
	token, err := c.use(w, r)
	if err != nil {
		c.refuse(w, r, err)
		return
	}
	file, err := c.GitHub.ProjectFile(r.Context(), token, r.PathValue("owner"), r.PathValue("name"))
	if err != nil {
		c.refuse(w, r, err)
		return
	}
	answer := projectFile{Problems: []project.Problem{}, ReadAt: c.Now().UTC()}
	if file != nil {
		answer.Found, answer.Commit, answer.Link, answer.ReadAt = true, file.Commit, file.Link, file.ReadAt
		if found := project.Check(file.Content); len(found) > 0 {
			answer.Problems = found
		} else {
			answer.Valid = true
		}
		if json.Valid(file.Content) {
			answer.Content = file.Content
		}
	}
	writeJSON(w, http.StatusOK, answer)
}

func random() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
