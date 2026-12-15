// Package server is the one service behind the console: it answers the API
// under /api/ and serves the built screen for every other path.
package server

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/aleogr/aleogr/api/internal/auth"
)

// New returns the handler of the service. web holds the built screen
// (index.html and its assets); it may be nil, and then only the API answers.
// signIn holds the sign-in handlers.
func New(web fs.FS, signIn *auth.Auth) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", health)
	mux.HandleFunc("GET "+auth.LoginPath, signIn.Login)
	mux.HandleFunc("GET "+auth.CallbackPath, signIn.Callback)
	mux.HandleFunc("/api/", apiNotFound)
	if web != nil {
		mux.Handle("/", screen(web))
	}
	return mux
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
