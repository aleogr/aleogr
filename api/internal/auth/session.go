package auth

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

const (
	sessionCookie = "aleogr_session"

	// SessionLength is how long a sign-in lasts.
	SessionLength = 12 * time.Hour

	// The browser keeps the cookie longer than the session lasts, so that
	// the service can tell "the session ended" from "never signed in".
	cookieLength = 30 * 24 * time.Hour
)

// SessionState is what a request carries about being signed in.
type SessionState int

const (
	SignedOut    SessionState = iota // no session, or one that cannot be trusted
	SignedIn                         // a valid session of the allowed identity
	SessionEnded                     // a true session whose time is over
)

type session struct {
	Subject string `json:"sub"`
	Expires int64  `json:"exp"`
}

// startSession signs the browser in. The session lives in a cookie signed
// by the service: nothing is stored, so it survives a restart of the service
// as long as the key is the same.
func (a *Auth) startSession(w http.ResponseWriter, who Identity) {
	raw, _ := json.Marshal(session{Subject: who.Subject, Expires: a.cfg.Now().Add(SessionLength).Unix()})
	body := base64.RawURLEncoding.EncodeToString(raw)
	a.setSession(w, body+"."+a.sign(body), int(cookieLength/time.Second))
}

// EndSession signs the browser out.
func (a *Auth) EndSession(w http.ResponseWriter) {
	a.setSession(w, "", -1)
}

func (a *Auth) setSession(w http.ResponseWriter, value string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   strings.HasPrefix(a.cfg.RedirectURL, "https://"),
		SameSite: http.SameSiteLaxMode,
	})
}

// Session tells whether the request is signed in.
func (a *Auth) Session(r *http.Request) SessionState {
	state, _ := a.read(r)
	return state
}

// SessionEnds tells when the session of a signed-in request ends. What is
// borrowed from a vendor is tied to it, so that it ends with the session.
func (a *Auth) SessionEnds(r *http.Request) (time.Time, bool) {
	state, s := a.read(r)
	return time.Unix(s.Expires, 0), state == SignedIn
}

func (a *Auth) read(r *http.Request) (SessionState, session) {
	var s session
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return SignedOut, s
	}
	body, mark, ok := strings.Cut(c.Value, ".")
	if !ok || !hmac.Equal([]byte(mark), []byte(a.sign(body))) {
		return SignedOut, s
	}
	raw, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil || json.Unmarshal(raw, &s) != nil {
		return SignedOut, s
	}
	// The identity must still be the allowed one: changing the
	// configuration ends the sessions of the previous identity.
	if !a.allowed(Identity{Subject: s.Subject}) {
		return SignedOut, s
	}
	if !a.cfg.Now().Before(time.Unix(s.Expires, 0)) {
		return SessionEnded, s
	}
	return SignedIn, s
}

func (a *Auth) sign(body string) string {
	m := hmac.New(sha256.New, a.cfg.SessionKey)
	m.Write([]byte(body))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// ReturnPath tells where inside the console a sign-in may lead back to. Only
// the console's own pages are accepted; anything else leads to its entrance.
func ReturnPath(next string) string {
	if next != "/console" && !strings.HasPrefix(next, "/console/") {
		return pathAfterSignIn
	}
	if strings.ContainsAny(next, "\\\r\n") || strings.Contains(next, "//") || strings.Contains(next, "..") {
		return pathAfterSignIn
	}
	return next
}
