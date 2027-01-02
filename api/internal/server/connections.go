package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	doorcf "github.com/aleogr/aleogr/api/internal/door/cloudflare"
	"log"
	"net/http"
	"net/url"
	"strings"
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
	"github.com/aleogr/aleogr/api/internal/task"
)

const (
	// ConnectionsPath tells the state of each connection. Below it,
	// /{vendor}/connect sends the browser to the vendor to authorize,
	// /{vendor}/callback is where the vendor sends it back, and
	// /{vendor}/disconnect gives the access back. /{vendor}/raise borrows
	// the access that can write, the same way, and /{vendor}/lower gives
	// that one back (docs/layout.md, "Connections").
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

	githubCookie = "aleogr_github"
	gcpCookie    = "aleogr_gcp"
	// The access that can write is kept apart from the one that reads.
	githubWriteCookie = "aleogr_github_write"
	gcpWriteCookie    = "aleogr_gcp_write"
	connectCookie     = "aleogr_connect"
	connectMaxAge     = 10 * time.Minute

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
	// GitHubWrite is the second app, the one that can write (decision 59).
	// nil: the access cannot be raised from the console.
	GitHubWrite *github.GitHub
	GCP         *gcp.GCP // nil: not configured
	// Cloudflare is not borrowed: its token lives in the secret store.
	Cloudflare *cloudflare.Cloudflare // nil: not configured
	// CloudflareWrite reads the second token, the one that can write.
	// nil: the operator has not put one in the secret store.
	CloudflareWrite *cloudflare.Cloudflare
	// Door makes the doors of the environments, with that second token.
	// nil: an environment is initialized with no address.
	Door *doorcf.Cloudflare
	// Notebook keeps the tasks (decision 60). nil: the service's memory,
	// lost when it restarts.
	Notebook task.Store
	// Queue wakes the service for each step of a task. nil: the service
	// wakes itself, which works only while it is awake.
	Queue task.Waker
	// OwnBox answers the box the console itself runs in: a box the console
	// creates sits where that one sits and is paid by who pays for it.
	// nil: the console does not know, and creates no box.
	OwnBox func(ctx context.Context) (string, error)
	Secure bool             // the console answers on https
	Now    func() time.Time // nil: time.Now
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
	// ForTask: an access to write that was raised for a task, not by the
	// operator on Connections: the task gives it back when it ends.
	ForTask bool `json:"k,omitempty"`
}

type attempt struct {
	Vendor   string `json:"n"`
	State    string `json:"s"`
	Verifier string `json:"v"`
	// Write: the attempt is to raise the access, not to connect.
	Write bool `json:"w,omitempty"`
	// ForTask: a screen raises the access to start or continue a task.
	ForTask bool `json:"k,omitempty"`
	// Back is where the browser lands afterwards, inside the console;
	// empty: on Connections.
	Back string `json:"b,omitempty"`
}

// hold is one access of a connection and who lends it: the one that reads,
// or the one that can write.
type hold struct {
	cookie string
	lender lender // nil: not configured
}

func (h *hold) configured() bool { return h.lender != nil && h.lender.Configured() }

type failure struct {
	What string    `json:"what"`
	When time.Time `json:"when"`
}

// link is the connection with one vendor.
type link struct {
	c      *connections
	vendor string // the representative's name: github, gcp
	family string
	read   hold
	// write is the access that can write. It is borrowed on top of the
	// reading one, and only while that one is connected.
	write hold
	// lowerEndsAll: the vendor cannot take back the writing alone, so
	// lowering ends the reading too and the operator connects again.
	lowerEndsAll bool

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
	tasks      *task.Engine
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
	c.github = &link{c: c, vendor: "github", family: "repository", read: hold{cookie: githubCookie},
		write: hold{cookie: githubWriteCookie}, renewed: map[string]renewal{}}
	if v.GitHub != nil {
		c.github.read.lender = v.GitHub
	}
	if v.GitHubWrite != nil {
		c.github.write.lender = v.GitHubWrite
	}
	// Google lends both through the same client, so it takes both back
	// together (docs/facts.md).
	c.gcp = &link{c: c, vendor: "gcp", family: "cloud", read: hold{cookie: gcpCookie},
		write: hold{cookie: gcpWriteCookie}, lowerEndsAll: true, renewed: map[string]renewal{}}
	if v.GCP != nil {
		c.gcp.read.lender = v.GCP
		c.gcp.write.lender = v.GCP.Writer()
	}
	c.links = []*link{c.github, c.gcp}
	c.cloudflare = &vault{c: c, reader: v.Cloudflare, writer: v.CloudflareWrite}
	c.startTasks()
	return c
}

func (c *connections) routes(mux *http.ServeMux) {
	mux.HandleFunc("GET "+ConnectionsPath, c.list)
	mux.HandleFunc("GET "+ConnectionsPath+"/{vendor}/connect", c.with((*link).connect))
	mux.HandleFunc("GET "+ConnectionsPath+"/{vendor}/raise", c.with((*link).raise))
	mux.HandleFunc("POST "+ConnectionsPath+"/{vendor}/lower", c.with((*link).lower))
	mux.HandleFunc("GET "+ConnectionsPath+"/{vendor}/callback", c.with((*link).callback))
	mux.HandleFunc("POST "+ConnectionsPath+"/{vendor}/disconnect", c.with(func(l *link, w http.ResponseWriter, r *http.Request) {
		l.end(w, r)
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET "+TasksPath, c.taskList)
	mux.HandleFunc("POST "+TasksPath, c.taskStart)
	mux.HandleFunc("POST "+WakePath, c.taskWake)
	mux.HandleFunc("POST "+TasksPath+"/plan", c.taskPlan)
	mux.HandleFunc("GET "+TasksPath+"/{id}", c.taskGet)
	mux.HandleFunc("POST "+TasksPath+"/{id}/continue", c.taskContinue)
	mux.HandleFunc("POST "+TasksPath+"/{id}/giveup", c.taskGiveUp)
	mux.HandleFunc("GET "+RepositoriesPath, c.repositories)
	mux.HandleFunc("GET "+RepositoriesPath+"/{owner}/{name}/project", c.projectFile)
	mux.HandleFunc("GET "+RepositoriesPath+"/{owner}/{name}/automation", c.automationRead)
	mux.HandleFunc("GET "+ProjectsPath, c.projects)
	mux.HandleFunc("GET "+ProjectsCheckPath, c.projectsCheck)
	mux.HandleFunc("GET "+DNSPath, c.dns)
	mux.HandleFunc("GET "+DomainsPath, c.domains)
	mux.HandleFunc("GET "+DoorsPath, c.doors)
	mux.HandleFunc("GET "+ComponentLeftPath, c.componentLeft)
	mux.HandleFunc("GET "+ChangesPath, c.changes)
	mux.HandleFunc("GET "+EnvironmentLeftPath, c.environmentLeft)
	mux.HandleFunc("GET "+OpeningPath, c.opening)
	mux.HandleFunc("GET "+GuestsPath, c.guests)
	mux.HandleFunc("POST "+GuestsPath, c.guestAdd)
	mux.HandleFunc("POST "+GuestsPath+"/remove", c.guestRemove)
	mux.HandleFunc("GET "+PlatformReadyPath, c.platformReady)
	mux.HandleFunc("GET "+InitializeReadyPath, c.initializeReady)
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

func (l *link) configured() bool { return l.read.configured() }

// keep hands the access to the browser, sealed, for as long as the session
// lasts.
func (l *link) keep(w http.ResponseWriter, h *hold, b borrowed) {
	sealed, err := l.c.Sealer.Seal(h.cookie, b)
	left := int(time.Unix(b.Session, 0).Sub(l.c.Now()) / time.Second)
	if err != nil || left <= 0 {
		l.c.setCookie(w, h.cookie, "/api", "", -1)
		return
	}
	l.c.setCookie(w, h.cookie, "/api", sealed, left)
}

// kept reads the access the browser keeps. It counts only when it was
// borrowed in the session the request is in.
func (l *link) kept(r *http.Request, h *hold) (borrowed, bool) {
	var b borrowed
	ck, err := r.Cookie(h.cookie)
	if err != nil || l.c.Sealer.Open(h.cookie, ck.Value, &b) != nil {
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
	l.landAt(w, r, "", result)
}

// landAt sends the browser to a screen of the console, with the result in
// the address.
func (l *link) landAt(w http.ResponseWriter, r *http.Request, back, result string) {
	at := afterConnect
	if back != "" {
		at = back + "?"
		if strings.Contains(back, "?") {
			at = back + "&"
		}
	}
	http.Redirect(w, r, at+l.vendor+"="+result, http.StatusSeeOther)
}

// insideConsole tells whether back is a screen of the console and nothing
// else: the browser is never sent anywhere it was asked to from outside.
func insideConsole(back string) bool {
	u, err := url.Parse(back)
	if err != nil || u.Scheme != "" || u.Host != "" || u.Fragment != "" || !strings.HasPrefix(u.Path, "/console/") {
		return false
	}
	for _, part := range strings.Split(u.Path[1:], "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return !strings.ContainsAny(back, "\\\r\n")
}

// connect sends the browser to the vendor.
func (l *link) connect(w http.ResponseWriter, r *http.Request) { l.begin(w, r, &l.read, attempt{}) }

// raise sends the browser to the vendor for the access that can write. It
// is asked on top of a reading that works. With ?for=task it is raised for
// a task, which gives it back when it ends; ?back= is the screen of the
// console the browser returns to.
func (l *link) raise(w http.ResponseWriter, r *http.Request) {
	a := attempt{Write: true, ForTask: r.URL.Query().Get("for") == "task"}
	if back := r.URL.Query().Get("back"); insideConsole(back) {
		a.Back = back
	}
	if _, err := l.use(w, r); err != nil {
		l.landAt(w, r, a.Back, "failed")
		return
	}
	l.begin(w, r, &l.write, a)
}

func (l *link) begin(w http.ResponseWriter, r *http.Request, h *hold, a attempt) {
	if !h.configured() {
		l.landAt(w, r, a.Back, "failed")
		return
	}
	a.Vendor, a.State, a.Verifier = l.vendor, random(), random()
	sealed, err := l.c.Sealer.Seal(connectCookie, a)
	if err != nil {
		l.land(w, r, "failed")
		return
	}
	l.c.setCookie(w, connectCookie, ConnectionsPath, sealed, int(connectMaxAge/time.Second))
	challenge := sha256.Sum256([]byte(a.Verifier))
	http.Redirect(w, r, h.lender.AuthorizeURL(a.State, base64.RawURLEncoding.EncodeToString(challenge[:])), http.StatusSeeOther)
}

// writes is answered by a lender whose vendor lets the operator grant less
// than was asked: it tells whether what was lent can write at all.
type writes interface {
	CanWrite(access family.Access) bool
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
	h, done := &l.read, "connected"
	if a.Write {
		h, done = &l.write, "raised"
	}
	if q.Get("error") != "" || q.Get("code") == "" {
		l.landAt(w, r, a.Back, "cancelled")
		return
	}
	ends, ok := l.c.signIn.SessionEnds(r)
	if !ok || !h.configured() {
		l.landAt(w, r, a.Back, "failed")
		return
	}
	access, err := h.lender.Exchange(r.Context(), q.Get("code"), a.Verifier)
	if err == nil {
		b := borrowed{Access: access, Since: l.c.Now().UTC(), Session: ends.Unix(), ForTask: a.Write && a.ForTask}
		if b.Account, err = h.lender.Account(r.Context(), access.Token); err == nil {
			if a.Write {
				if err = l.mayRaise(r, h, b); err != nil {
					l.giveBack(r, h, b)
					if family.KindOf(err) == family.NeedsWrite {
						// The operator left the writing out at the vendor's page.
						l.landAt(w, r, a.Back, "cancelled")
						return
					}
				}
			}
			if err == nil {
				l.keep(w, h, b)
				l.landAt(w, r, a.Back, done)
				return
			}
		}
	}
	log.Printf("%s connection failed: %v", l.vendor, err)
	l.failed(err)
	l.landAt(w, r, a.Back, "failed")
}

// mayRaise checks an access that came back to be the one that writes: it
// belongs to the account that reads, and it can write.
func (l *link) mayRaise(r *http.Request, h *hold, b borrowed) error {
	reading, ok := l.kept(r, &l.read)
	if !ok || reading.Ended {
		return &family.Error{Kind: family.NotConnected, Detail: "the reading ended while the access was being raised"}
	}
	if reading.Account != b.Account {
		return &family.Error{Kind: family.Refused, Detail: "the access to write was given by another account than the one that reads"}
	}
	if can, ok := h.lender.(writes); ok && !can.CanWrite(b.Access) {
		return &family.Error{Kind: family.NeedsWrite, Detail: "the vendor lent an access that cannot write"}
	}
	return nil
}

// giveBack takes an access back at the vendor.
func (l *link) giveBack(r *http.Request, h *hold, b borrowed) {
	if b.Ended || b.Token == "" || !h.configured() {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	if err := h.lender.Revoke(ctx, b.Token); err != nil {
		log.Printf("%s: the access was erased here and could not be taken back at the vendor: %v", l.vendor, err)
	}
}

// sealedIn reads what a cookie holds, whatever session it is from: what is
// given back is whatever the browser has.
func (l *link) sealedIn(r *http.Request, h *hold) (borrowed, bool) {
	var b borrowed
	ck, err := r.Cookie(h.cookie)
	return b, err == nil && l.c.Sealer.Open(h.cookie, ck.Value, &b) == nil
}

// end gives the access back: it is erased from the browser and taken back
// at the vendor, the one that writes first. Nothing else changes there.
func (l *link) end(w http.ResponseWriter, r *http.Request) {
	raised, wasRaised := l.sealedIn(r, &l.write)
	if wasRaised {
		l.giveBack(r, &l.write, raised)
	}
	// A vendor that takes both back together was already told.
	if b, ok := l.sealedIn(r, &l.read); ok && !(l.lowerEndsAll && wasRaised && !raised.Ended) {
		l.giveBack(r, &l.read, b)
	}
	l.c.setCookie(w, l.write.cookie, "/api", "", -1)
	l.c.setCookie(w, l.read.cookie, "/api", "", -1)
}

// lower gives back the access that can write. Where the vendor takes the
// reading with it, the answer says where the browser connects again.
func (l *link) lower(w http.ResponseWriter, r *http.Request) {
	raised, wasRaised := l.sealedIn(r, &l.write)
	if wasRaised {
		l.giveBack(r, &l.write, raised)
	}
	l.c.setCookie(w, l.write.cookie, "/api", "", -1)
	again := ""
	if l.lowerEndsAll && wasRaised && !raised.Ended {
		l.c.setCookie(w, l.read.cookie, "/api", "", -1)
		again = ConnectionsPath + "/" + l.vendor + "/connect"
	}
	writeJSON(w, http.StatusOK, map[string]string{"reconnect": again})
}

// use returns an access that reads and works, renewing it when it is about
// to end.
func (l *link) use(w http.ResponseWriter, r *http.Request) (family.Access, error) {
	return l.useOf(w, r, &l.read, renewBefore)
}

// useWrite returns the access that can write. When there is none, the
// error says so in common words, for the screen to tell what is missing.
func (l *link) useWrite(w http.ResponseWriter, r *http.Request) (family.Access, error) {
	if _, err := l.use(w, r); err != nil {
		return family.Access{}, err
	}
	return l.writeOf(w, r, renewBefore)
}

func (l *link) writeOf(w http.ResponseWriter, r *http.Request, before time.Duration) (family.Access, error) {
	access, err := l.useOf(w, r, &l.write, before)
	if kind := family.KindOf(err); err != nil && (kind == family.NotConnected || kind == family.Expired) {
		return family.Access{}, &family.Error{Kind: family.NeedsWrite, Detail: "the access is at reading; raise it to write on Connections"}
	}
	return access, err
}

// useOf returns the access of a hold, renewed when it ends within before.
func (l *link) useOf(w http.ResponseWriter, r *http.Request, h *hold, before time.Duration) (family.Access, error) {
	b, ok := l.kept(r, h)
	switch {
	case !h.configured() || !ok:
		return family.Access{}, &family.Error{Kind: family.NotConnected}
	case b.Ended:
		return family.Access{}, &family.Error{Kind: family.Expired}
	case b.TokenEnds.IsZero() || l.c.Now().Before(b.TokenEnds.Add(-before)):
		return b.Access, nil
	}
	access, err := l.renew(r.Context(), h, b.Renewal)
	if err != nil {
		if family.KindOf(err) == family.Expired || family.KindOf(err) == family.Refused {
			err = &family.Error{Kind: family.Expired, Detail: "the access could not be renewed"}
			l.ended(w, h, b)
		}
		if h == &l.read {
			l.failed(err)
		}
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
	l.keep(w, h, b)
	return b.Access, nil
}

// renew exchanges a renewal once, even when several requests arrive with
// it at the same time.
func (l *link) renew(ctx context.Context, h *hold, with string) (family.Access, error) {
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
	access, err := h.lender.Renew(ctx, with)
	if err == nil {
		l.renewed[with] = renewal{access: access, at: now}
	}
	return access, err
}

// ended remembers, in the browser, that the vendor stopped accepting the
// access: the connection shows as expired until the operator connects again.
// An access to write that ended is only forgotten: the level is back at
// reading.
func (l *link) ended(w http.ResponseWriter, h *hold, b borrowed) {
	if h == &l.write {
		l.c.setCookie(w, h.cookie, "/api", "", -1)
		return
	}
	b.Ended, b.Token, b.Renewal = true, "", ""
	l.keep(w, h, b)
}

// refuse answers an error of a family in common words.
func (l *link) refuse(w http.ResponseWriter, r *http.Request, err error) {
	kind := family.KindOf(err)
	status := vendorFailed
	switch kind {
	case family.NotConnected, family.NeedsWrite:
		status = http.StatusConflict
	case family.Expired:
		status = http.StatusConflict
		if b, ok := l.kept(r, &l.read); ok && !b.Ended {
			l.ended(w, &l.read, b)
		}
	case family.Refused:
		status = http.StatusForbidden
	case family.NotFound:
		status = http.StatusNotFound
	case family.TooManyCalls:
		status = http.StatusTooManyRequests
	}
	if kind != family.NotConnected && kind != family.NotFound && kind != family.NeedsWrite {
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

	// Access is the level of a connection that works: read or write.
	Access string `json:"access,omitempty"`
	// Raise is how the level goes up: "vendor" (the console sends the
	// operator there), "store" (the operator does it at the secret store)
	// or "not configured".
	Raise string `json:"raise"`
	// LowerEndsReading: lowering ends the reading too.
	LowerEndsReading bool `json:"lowerEndsReading,omitempty"`
	// Write is the access that can write, while the level is write.
	Write *raised `json:"write,omitempty"`
}

// raised is what is told of the access that can write.
type raised struct {
	// By: who raised it, "operator" on Connections or "task".
	By    string        `json:"by"`
	Since *time.Time    `json:"since,omitempty"`
	Until string        `json:"until,omitempty"`
	Reach *family.Reach `json:"reach,omitempty"`
}

func (l *link) state(w http.ResponseWriter, r *http.Request) connection {
	conn := connection{Family: l.family, Vendor: l.vendor, Status: "not connected", Raise: "not configured",
		LowerEndsReading: l.lowerEndsAll,
		Kept:             "Borrowed for the session, sealed in a cookie of this browser. Nothing is stored at the service."}
	if l.write.configured() {
		conn.Raise = "vendor"
	}
	b, ok := l.kept(r, &l.read)
	switch {
	case !l.configured():
		conn.Status = "not configured"
	case ok:
		conn.Account, conn.Since = b.Account, &b.Since
		conn.Status = "expired"
		if access, err := l.use(w, r); err == nil {
			conn.Status, conn.Until = "connected", "with the session"
			reach, err := l.read.lender.Reach(r.Context(), access)
			switch {
			case err == nil:
				conn.Reach = &reach
				conn.Access = "read"
				l.level(w, r, &conn)
			case family.KindOf(err) == family.Expired:
				conn.Status, conn.Until = "expired", ""
				l.ended(w, &l.read, b)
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

// level tells whether the connection can write now, and what with.
func (l *link) level(w http.ResponseWriter, r *http.Request, conn *connection) {
	b, ok := l.kept(r, &l.write)
	if !ok {
		return
	}
	access, err := l.useOf(w, r, &l.write, renewBefore)
	if err != nil {
		return
	}
	reach, err := l.write.lender.Reach(r.Context(), access)
	switch {
	case err == nil:
		conn.Access = "write"
		by := "operator"
		if b.ForTask {
			by = "task"
		}
		conn.Write = &raised{By: by, Since: &b.Since, Until: "with the session", Reach: &reach}
	case family.KindOf(err) == family.Expired:
		l.ended(w, &l.write, b)
	default:
		l.failed(err)
	}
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
	answer := checked(file, c.Now().UTC())
	writeJSON(w, http.StatusOK, answer)
}

func random() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
