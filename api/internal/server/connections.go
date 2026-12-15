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
	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/dns/cloudflare"
	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
	"github.com/aleogr/aleogr/api/internal/repository/github"
	"github.com/aleogr/aleogr/api/internal/seal"
)

const (
	// ConnectionsPath tells the state of each connection. Below it,
	// /{vendor}/connect sends the browser to the vendor to authorize,
	// /{vendor}/callback is where the vendor sends it back, and
	// /{vendor}/disconnect gives the access back.
	ConnectionsPath = "/api/connections"

	GitHubConnectPath    = ConnectionsPath + "/github/connect"
	GitHubCallbackPath   = ConnectionsPath + "/github/callback"
	GitHubDisconnectPath = ConnectionsPath + "/github/disconnect"
	GCPConnectPath       = ConnectionsPath + "/gcp/connect"
	GCPCallbackPath      = ConnectionsPath + "/gcp/callback"
	GCPDisconnectPath    = ConnectionsPath + "/gcp/disconnect"

	// RepositoriesPath lists the repositories; below it,
	// /{owner}/{name}/project reads and validates a project file.
	RepositoriesPath = "/api/repositories"

	githubCookie  = "aleogr_github"
	gcpCookie     = "aleogr_gcp"
	connectCookie = "aleogr_connect"
	connectMaxAge = 10 * time.Minute

	// Where the browser lands after the vendor. The screen reads the
	// result from the address: ?github=connected, ?gcp=cancelled.
	afterConnect = "/console/connections?"

	// An access this close to its end is renewed before it is used.
	renewBefore = 5 * time.Minute
	// How long the answer of a renewal is remembered, for the requests
	// that arrived together with the old access: a renewal may work once.
	renewedFor = 2 * time.Minute
)

// Vendors holds the connections of the console. The zero value works: no
// connection is configured.
type Vendors struct {
	Sealer *seal.Sealer   // closes what the browser keeps; nil: a key made at start
	GitHub *github.GitHub // nil: not configured
	GCP    *gcp.GCP       // nil: not configured
	// Cloudflare is not borrowed: its token lives in the secret store.
	Cloudflare *cloudflare.Cloudflare // nil: not configured
	Secure     bool                   // the console answers on https
	Now        func() time.Time       // nil: time.Now
}

// lender is what every vendor that lends an access in the operator's name
// answers (docs/families.md, "The connection").
type lender interface {
	Configured() bool
	AuthorizeURL(state, challenge string) string
	Exchange(ctx context.Context, code, verifier string) (family.Access, error)
	Renew(ctx context.Context, renewal string) (family.Access, error)
	Revoke(ctx context.Context, token string) error
	Account(ctx context.Context, token string) (string, error)
	Reach(ctx context.Context, access family.Access) (family.Reach, error)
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
	Vendor   string `json:"n"`
	State    string `json:"s"`
	Verifier string `json:"v"`
}

type failure struct {
	What string    `json:"what"`
	When time.Time `json:"when"`
}

// link is the connection with one vendor.
type link struct {
	c      *connections
	vendor string // the representative's name: github, gcp
	family string
	cookie string
	lender lender // nil: not configured

	mu        sync.Mutex
	lastError *failure
	renewing  sync.Mutex
	renewed   map[string]renewal // by the renewal that was used
}

type renewal struct {
	access family.Access
	at     time.Time
}

type connections struct {
	Vendors
	signIn *auth.Auth
	links  []*link
	github *link
	gcp    *link
	// cloudflare is no link: nothing is borrowed, kept or given back.
	cloudflare *vault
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
	c := &connections{Vendors: v, signIn: signIn}
	c.github = &link{c: c, vendor: "github", family: "repository", cookie: githubCookie, renewed: map[string]renewal{}}
	if v.GitHub != nil {
		c.github.lender = v.GitHub
	}
	c.gcp = &link{c: c, vendor: "gcp", family: "cloud", cookie: gcpCookie, renewed: map[string]renewal{}}
	if v.GCP != nil {
		c.gcp.lender = v.GCP
	}
	c.links = []*link{c.github, c.gcp}
	c.cloudflare = &vault{c: c, reader: v.Cloudflare}
	return c
}

func (c *connections) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+ConnectionsPath, c.list)
	mux.HandleFunc("GET "+ConnectionsPath+"/{vendor}/connect", c.with((*link).connect))
	mux.HandleFunc("GET "+ConnectionsPath+"/{vendor}/callback", c.with((*link).callback))
	mux.HandleFunc("POST "+ConnectionsPath+"/{vendor}/disconnect", c.with(func(l *link, w http.ResponseWriter, r *http.Request) {
		l.end(w, r)
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET "+RepositoriesPath, c.repositories)
	mux.HandleFunc("GET "+RepositoriesPath+"/{owner}/{name}/project", c.projectFile)
	mux.HandleFunc("GET "+DNSPath, c.dns)
	mux.HandleFunc("GET "+CloudPath, c.cloud)
	mux.HandleFunc("GET "+CostsPath, c.costs)
	mux.HandleFunc("GET "+CloudPath+"/boxes", c.boxes)
	mux.HandleFunc("GET "+CloudPath+"/boxes/{box}/resources", c.resources)
}

// with finds the connection a path names.
func (c *connections) with(do func(*link, http.ResponseWriter, *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		for _, l := range c.links {
			if l.vendor == r.PathValue("vendor") {
				do(l, w, r)
				return
			}
		}
		apiNotFound(w, r)
	}
}

// end gives back everything that was borrowed: the session is ending.
func (c *connections) end(w http.ResponseWriter, r *http.Request) {
	for _, l := range c.links {
		l.end(w, r)
	}
}

func (c *connections) setCookie(w http.ResponseWriter, name, path, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: path, MaxAge: maxAge,
		HttpOnly: true, Secure: c.Secure, SameSite: http.SameSiteLaxMode})
}

func (l *link) configured() bool { return l.lender != nil && l.lender.Configured() }

// keep hands the access to the browser, sealed, for as long as the session
// lasts.
func (l *link) keep(w http.ResponseWriter, b borrowed) {
	sealed, err := l.c.Sealer.Seal(l.cookie, b)
	left := int(time.Unix(b.Session, 0).Sub(l.c.Now()) / time.Second)
	if err != nil || left <= 0 {
		l.c.setCookie(w, l.cookie, "/api", "", -1)
		return
	}
	l.c.setCookie(w, l.cookie, "/api", sealed, left)
}

// kept reads the access the browser keeps. It counts only when it was
// borrowed in the session the request is in.
func (l *link) kept(r *http.Request) (borrowed, bool) {
	var b borrowed
	ck, err := r.Cookie(l.cookie)
	if err != nil || l.c.Sealer.Open(l.cookie, ck.Value, &b) != nil {
		return b, false
	}
	ends, ok := l.c.signIn.SessionEnds(r)
	return b, ok && ends.Unix() == b.Session
}

func (l *link) failed(err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lastError = &failure{What: err.Error(), When: l.c.Now().UTC()}
}

func (l *link) land(w http.ResponseWriter, r *http.Request, result string) {
	http.Redirect(w, r, afterConnect+l.vendor+"="+result, http.StatusSeeOther)
}

// connect sends the browser to the vendor.
func (l *link) connect(w http.ResponseWriter, r *http.Request) {
	if !l.configured() {
		l.land(w, r, "failed")
		return
	}
	a := attempt{Vendor: l.vendor, State: random(), Verifier: random()}
	sealed, err := l.c.Sealer.Seal(connectCookie, a)
	if err != nil {
		l.land(w, r, "failed")
		return
	}
	l.c.setCookie(w, connectCookie, ConnectionsPath, sealed, int(connectMaxAge/time.Second))
	challenge := sha256.Sum256([]byte(a.Verifier))
	http.Redirect(w, r, l.lender.AuthorizeURL(a.State, base64.RawURLEncoding.EncodeToString(challenge[:])), http.StatusSeeOther)
}

// callback receives the browser back from the vendor and borrows the access.
func (l *link) callback(w http.ResponseWriter, r *http.Request) {
	var a attempt
	ck, err := r.Cookie(connectCookie)
	l.c.setCookie(w, connectCookie, ConnectionsPath, "", -1) // an attempt is used once
	q := r.URL.Query()
	if !l.configured() || err != nil || l.c.Sealer.Open(connectCookie, ck.Value, &a) != nil || a.State == "" || a.Vendor != l.vendor ||
		subtle.ConstantTimeCompare([]byte(q.Get("state")), []byte(a.State)) != 1 {
		log.Printf("%s connection failed: the return does not match an attempt started in this browser", l.vendor)
		l.land(w, r, "failed")
		return
	}
	if q.Get("error") != "" || q.Get("code") == "" {
		l.land(w, r, "cancelled")
		return
	}
	ends, ok := l.c.signIn.SessionEnds(r)
	if !ok {
		l.land(w, r, "failed")
		return
	}
	access, err := l.lender.Exchange(r.Context(), q.Get("code"), a.Verifier)
	if err == nil {
		b := borrowed{Access: access, Since: l.c.Now().UTC(), Session: ends.Unix()}
		if b.Account, err = l.lender.Account(r.Context(), access.Token); err == nil {
			l.keep(w, b)
			l.land(w, r, "connected")
			return
		}
	}
	log.Printf("%s connection failed: %v", l.vendor, err)
	l.failed(err)
	l.land(w, r, "failed")
}

// end gives the access back: it is erased from the browser and taken back
// at the vendor. Nothing else changes there.
func (l *link) end(w http.ResponseWriter, r *http.Request) {
	var b borrowed
	if ck, err := r.Cookie(l.cookie); err == nil && l.configured() && l.c.Sealer.Open(l.cookie, ck.Value, &b) == nil && !b.Ended {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		if err := l.lender.Revoke(ctx, b.Token); err != nil {
			log.Printf("%s: the access was erased here and could not be taken back at the vendor: %v", l.vendor, err)
		}
	}
	l.c.setCookie(w, l.cookie, "/api", "", -1)
}

// use returns an access that works, renewing it when it is about to end.
func (l *link) use(w http.ResponseWriter, r *http.Request) (family.Access, error) {
	b, ok := l.kept(r)
	switch {
	case !l.configured() || !ok:
		return family.Access{}, &family.Error{Kind: family.NotConnected}
	case b.Ended:
		return family.Access{}, &family.Error{Kind: family.Expired}
	case b.TokenEnds.IsZero() || l.c.Now().Before(b.TokenEnds.Add(-renewBefore)):
		return b.Access, nil
	}
	access, err := l.renew(r.Context(), b.Renewal)
	if err != nil {
		if family.KindOf(err) == family.Expired || family.KindOf(err) == family.Refused {
			err = &family.Error{Kind: family.Expired, Detail: "the access could not be renewed"}
			l.ended(w, b)
		}
		l.failed(err)
		return family.Access{}, err
	}
	// A vendor that does not give a new renewal lets the same one work
	// again; one that says nothing new about what was granted grants the same.
	if access.Renewal == "" {
		access.Renewal, access.RenewalEnds = b.Renewal, b.RenewalEnds
	}
	if access.Granted == nil {
		access.Granted = b.Granted
	}
	b.Access = access
	l.keep(w, b)
	return b.Access, nil
}

// renew exchanges a renewal once, even when several requests arrive with
// it at the same time.
func (l *link) renew(ctx context.Context, with string) (family.Access, error) {
	l.renewing.Lock()
	defer l.renewing.Unlock()
	now := l.c.Now()
	for old, done := range l.renewed {
		if now.Sub(done.at) > renewedFor {
			delete(l.renewed, old)
		}
	}
	if done, ok := l.renewed[with]; ok {
		return done.access, nil
	}
	if with == "" {
		return family.Access{}, &family.Error{Kind: family.Expired}
	}
	access, err := l.lender.Renew(ctx, with)
	if err == nil {
		l.renewed[with] = renewal{access: access, at: now}
	}
	return access, err
}

// ended remembers, in the browser, that the vendor stopped accepting the
// access: the connection shows as expired until the operator connects again.
func (l *link) ended(w http.ResponseWriter, b borrowed) {
	b.Ended, b.Token, b.Renewal = true, "", ""
	l.keep(w, b)
}

// refuse answers an error of a family in common words.
func (l *link) refuse(w http.ResponseWriter, r *http.Request, err error) {
	kind := family.KindOf(err)
	status := http.StatusBadGateway
	switch kind {
	case family.NotConnected:
		status = http.StatusConflict
	case family.Expired:
		status = http.StatusConflict
		if b, ok := l.kept(r); ok && !b.Ended {
			l.ended(w, b)
		}
	case family.Refused:
		status = http.StatusForbidden
	case family.NotFound:
		status = http.StatusNotFound
	case family.TooManyCalls:
		status = http.StatusTooManyRequests
	}
	if kind != family.NotConnected && kind != family.NotFound {
		l.failed(err)
	}
	writeJSON(w, status, map[string]string{"error": string(kind), "detail": err.Error()})
}

type connection struct {
	Family    string        `json:"family"`
	Vendor    string        `json:"vendor"`
	Status    string        `json:"status"` // connected, expired, unknown, not connected, not configured
	Account   string        `json:"account,omitempty"`
	Kept      string        `json:"kept"`
	Since     *time.Time    `json:"since,omitempty"`
	Until     string        `json:"until,omitempty"`
	Reach     *family.Reach `json:"reach,omitempty"`
	LastError *failure      `json:"lastError,omitempty"`
}

func (l *link) state(w http.ResponseWriter, r *http.Request) connection {
	conn := connection{Family: l.family, Vendor: l.vendor, Status: "not connected",
		Kept: "Borrowed for the session, sealed in a cookie of this browser. Nothing is stored at the service."}
	b, ok := l.kept(r)
	switch {
	case !l.configured():
		conn.Status = "not configured"
	case ok:
		conn.Account, conn.Since = b.Account, &b.Since
		conn.Status = "expired"
		if access, err := l.use(w, r); err == nil {
			conn.Status, conn.Until = "connected", "with the session"
			reach, err := l.lender.Reach(r.Context(), access)
			switch {
			case err == nil:
				conn.Reach = &reach
			case family.KindOf(err) == family.Expired:
				conn.Status, conn.Until = "expired", ""
				l.ended(w, b)
				l.failed(err)
			default:
				l.failed(err)
			}
		}
	}
	l.mu.Lock()
	conn.LastError = l.lastError
	l.mu.Unlock()
	return conn
}

func (c *connections) list(w http.ResponseWriter, r *http.Request) {
	all := make([]connection, 0, len(c.links))
	for _, l := range c.links {
		all = append(all, l.state(w, r))
	}
	all = append(all, c.cloudflare.state(r))
	writeJSON(w, http.StatusOK, map[string]any{"connections": all})
}

func (c *connections) repositories(w http.ResponseWriter, r *http.Request) {
	access, err := c.github.use(w, r)
	if err != nil {
		c.github.refuse(w, r, err)
		return
	}
	token := access.Token
	list, err := c.GitHub.Repositories(r.Context(), token)
	if err != nil {
		c.github.refuse(w, r, err)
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
	access, err := c.github.use(w, r)
	if err != nil {
		c.github.refuse(w, r, err)
		return
	}
	token := access.Token
	file, err := c.GitHub.ProjectFile(r.Context(), token, r.PathValue("owner"), r.PathValue("name"))
	if err != nil {
		c.github.refuse(w, r, err)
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
