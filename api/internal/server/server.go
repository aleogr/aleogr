// Package server is the one service behind the console: it answers the API
// under /api/ and serves the built screen for every other path.
package server

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/url"
	"path"
	"strings"

	"github.com/aleogr/aleogr/api/internal/auth"
)

// New returns the handler of the service. web holds the built screen
// (index.html and its assets); it may be nil, and then only the API answers.
// signIn holds the sign-in handlers; vendors, the connections.
func New(web fs.FS, signIn *auth.Auth, vendors Vendors) http.Handler {
	mux := http.NewServeMux()
	conns := newConnections(vendors, signIn)
	conns.routes(mux)
	mux.HandleFunc("GET /api/health", health)
	mux.HandleFunc("GET "+auth.LoginPath, signIn.Login)
	mux.HandleFunc("GET "+auth.CallbackPath, signIn.Callback)
	mux.HandleFunc("POST "+LogoutPath, func(w http.ResponseWriter, r *http.Request) {
		conns.end(w, r) // what was borrowed ends with the session
		signIn.EndSession(w)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET "+SessionPath, func(w http.ResponseWriter, r *http.Request) {
		// Who is signed in has no name here: the sign-in asks the doorkeeper
		// for the account's number and nothing else.
		answer := map[string]any{"signedIn": true, "doorkeeper": "google"}
		if ends, ok := signIn.SessionEnds(r); ok {
			answer["since"], answer["until"] = ends.Add(-auth.SessionLength).UTC(), ends.UTC()
		}
		writeJSON(w, http.StatusOK, answer)
	})
	mux.HandleFunc("/api/", apiNotFound)
	if web != nil {
		mux.Handle("/", screen(web))
	}
	return guard(signIn, mux)
}

const (
	// SessionPath answers whether the browser is signed in.
	SessionPath = "/api/session"
	// LogoutPath ends the session.
	LogoutPath = "/api/auth/logout"
)

// open tells whether a path answers without a session: the presentation,
// its files, the health check and the sign-in itself.
func open(p string) bool {
	if p == "/console" || strings.HasPrefix(p, "/console/") {
		return false
	}
	if strings.HasPrefix(p, "/api/") {
		// The queue has no session: its call is accepted by what it
		// carries, sealed with the service's key (decision 60).
		return p == "/api/health" || p == WakePath || strings.HasPrefix(p, "/api/auth/")
	}
	return true
}

// guard lets a request through only when its path is open or it carries a
// valid session. The API refuses with 401; a console page sends the browser
// to the presentation, which says why and remembers where to come back to.
func guard(signIn *auth.Auth, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := path.Clean(r.URL.Path)
		if open(p) {
			next.ServeHTTP(w, r)
			return
		}
		state := signIn.Session(r)
		if state == auth.SignedIn {
			w.Header().Set("Cache-Control", "no-store")
			next.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(p, "/api/") {
			reason := "not signed in"
			if state == auth.SessionEnded {
				reason = "session ended"
			}
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": reason})
			return
		}
		q := url.Values{"next": {p}}
		if state == auth.SessionEnded {
			q.Set("signin", "ended")
		}
		http.Redirect(w, r, "/?"+q.Encode(), http.StatusSeeOther)
	})
}

func health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func apiNotFound(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// screen serves the files of the built screen. A path that is not a file is
// a route of the single-page application, so it gets index.html.
func screen(web fs.FS) http.Handler {
	files := http.FileServerFS(web)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name == "" {
			name = "index.html"
		}
		if info, err := fs.Stat(web, name); err != nil || info.IsDir() {
			r = r.Clone(r.Context())
			r.URL.Path = "/"
		}
		files.ServeHTTP(w, r)
	})
}
