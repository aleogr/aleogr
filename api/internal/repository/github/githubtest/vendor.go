// Package githubtest is a GitHub for tests: it answers like the vendor's
// documentation says, and fails the test when it is asked to change anything
// without Writes set.
package githubtest

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"hash/crc32"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// Vendor is a GitHub that answers like the documentation says.
type Vendor struct {
	T   *testing.T
	Srv *httptest.Server

	mu       sync.Mutex
	Codes    map[string]string // code -> PKCE challenge of the attempt
	Tokens   map[string]bool
	Renewals map[string]bool
	next     int
	Installs []Install
	Files    map[string]string // "owner/name" -> project file
	Empty    map[string]bool   // repositories without any commit
	Fail     func(w http.ResponseWriter, r *http.Request) bool
	Calls    []string
	Revoked  []string
	Deny     bool // the operator refuses at the vendor's page
	// Login is whose access the vendor lends; empty: "operator".
	Login string
	// Permissions is what the app may do where it is installed; nil: it reads.
	Permissions map[string]any
	LastToken   url.Values

	// Writes: this is the app that can write. Without it, a call that
	// changes anything fails the test.
	Writes bool
	// Mirror is the other app, of the same account: what is created or
	// written here shows there too.
	Mirror *Vendor
	// HidesNew: the app does not reach a repository it has just created.
	HidesNew bool
	Created  map[string]map[string]any    // "owner/name" -> what it was created with
	Written  map[string]map[string]string // "owner/name" -> path -> content
	Commits  map[string][]string          // "owner/name" -> the sentence of each point of history

	Branches map[string]map[string]map[string]string // "owner/name" -> branch -> path -> content
	Heads    map[string]map[string]string            // "owner/name" -> branch -> its newest point
	Pulls    map[string][]Pull
	pending  map[string]*pending
	// NoWorkflows: the app may not write under .github/workflows.
	NoWorkflows bool
}

type Install struct {
	ID        int
	Account   string
	Selection string
	Repos     []string // "owner/name"
}

const (
	ClientID     = "the-app"
	ClientSecret = "the-app-secret"
)

func New(t *testing.T) *Vendor {
	v := &Vendor{T: t, Codes: map[string]string{}, Tokens: map[string]bool{}, Renewals: map[string]bool{},
		Files: map[string]string{}, Empty: map[string]bool{},
		Created: map[string]map[string]any{}, Written: map[string]map[string]string{}, Commits: map[string][]string{},
		Branches: map[string]map[string]map[string]string{}, Heads: map[string]map[string]string{},
		Pulls: map[string][]Pull{}, pending: map[string]*pending{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /login/oauth/authorize", v.authorize)
	mux.HandleFunc("POST /login/oauth/access_token", v.token)
	mux.HandleFunc("DELETE /applications/{client}/token", v.revoke)
	mux.HandleFunc("/", v.api)
	v.Srv = httptest.NewServer(mux)
	t.Cleanup(v.Srv.Close)
	return v
}

// Challenge is the PKCE challenge of a verifier.
func Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// authorize is the vendor's page where the operator says yes: it sends the
// browser back with a code. With Deny set, the operator says no.
func (v *Vendor) authorize(w http.ResponseWriter, r *http.Request) {
	v.mu.Lock()
	defer v.mu.Unlock()
	q := r.URL.Query()
	back := url.Values{"state": {q.Get("state")}}
	if q.Get("client_id") != ClientID || q.Get("code_challenge_method") != "S256" {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	if v.Deny {
		back.Set("error", "access_denied")
	} else {
		v.next++
		code := "code-" + strconv.Itoa(v.next)
		v.Codes[code] = q.Get("code_challenge")
		back.Set("code", code)
	}
	http.Redirect(w, r, q.Get("redirect_uri")+"?"+back.Encode(), http.StatusFound)
}

// Lend makes an access token that works.
func (v *Vendor) Lend() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.next++
	tok := "ghu_" + strconv.Itoa(v.next)
	v.Tokens[tok] = true
	return tok
}

func (v *Vendor) pair() map[string]any {
	v.next++
	tok, ren := "ghu_"+strconv.Itoa(v.next), "ghr_"+strconv.Itoa(v.next)
	v.Tokens[tok], v.Renewals[ren] = true, true
	return map[string]any{"access_token": tok, "expires_in": 28800, "refresh_token": ren,
		"refresh_token_expires_in": 15897600, "scope": "", "token_type": "bearer"}
}

func (v *Vendor) token(w http.ResponseWriter, r *http.Request) {
	v.mu.Lock()
	defer v.mu.Unlock()
	_ = r.ParseForm()
	v.LastToken = r.Form
	answer := map[string]any{"error": "bad_verification_code"}
	switch {
	case r.Header.Get("Accept") != "application/json":
		w.Write([]byte("error=wrong_accept"))
		return
	case r.Form.Get("client_id") != ClientID || r.Form.Get("client_secret") != ClientSecret:
		answer = map[string]any{"error": "incorrect_client_credentials"}
	case r.Form.Get("grant_type") == "refresh_token":
		if ren := r.Form.Get("refresh_token"); v.Renewals[ren] {
			delete(v.Renewals, ren)
			answer = v.pair()
		} else {
			answer = map[string]any{"error": "bad_refresh_token"}
		}
	default:
		code := r.Form.Get("code")
		if challenge, ok := v.Codes[code]; ok && challenge == Challenge(r.Form.Get("code_verifier")) {
			delete(v.Codes, code)
			answer = v.pair()
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(answer)
}

func (v *Vendor) revoke(w http.ResponseWriter, r *http.Request) {
	v.mu.Lock()
	defer v.mu.Unlock()
	user, pass, ok := r.BasicAuth()
	var body struct {
		Token string `json:"access_token"`
	}
	json.NewDecoder(r.Body).Decode(&body)
	if !ok || user != ClientID || pass != ClientSecret || r.PathValue("client") != ClientID || !v.Tokens[body.Token] {
		w.WriteHeader(http.StatusUnprocessableEntity)
		return
	}
	delete(v.Tokens, body.Token)
	v.Revoked = append(v.Revoked, body.Token)
	w.WriteHeader(http.StatusNoContent)
}

func (v *Vendor) repo(full string) map[string]any {
	owner, name, _ := strings.Cut(full, "/")
	repo := map[string]any{
		"id": crc32.ChecksumIEEE([]byte(full)), "name": name, "full_name": full, "owner": map[string]any{"login": owner, "id": 7},
		"private": true, "visibility": "private", "html_url": "https://github.example/" + full,
		"pushed_at": "2026-12-01T10:00:00Z", "default_branch": "main", "archived": false,
	}
	for k, val := range v.Created[full] {
		repo[k] = val
	}
	if private, ok := repo["private"].(bool); ok && !private {
		repo["visibility"] = "public"
	}
	return repo
}

// add puts a new repository where the app sees it.
func (v *Vendor) add(full string, with map[string]any, seen bool) {
	v.Created[full], v.Empty[full] = with, true
	if seen && len(v.Installs) > 0 {
		v.Installs[0].Repos = append(v.Installs[0].Repos, full)
	}
}

// put writes one file.
func (v *Vendor) put(full, path, content, message string) {
	if v.Written[full] == nil {
		v.Written[full] = map[string]string{}
	}
	v.Written[full][path] = content
	v.Commits[full] = append(v.Commits[full], message)
	delete(v.Empty, full)
	if path == ".aleogr/project.json" {
		v.Files[full] = content
	}
}

// change answers a call that writes: creating a repository and writing a
// file. It tells whether the call was one of those.
func (v *Vendor) change(w http.ResponseWriter, r *http.Request, parts []string) bool {
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	switch {
	case r.Method == http.MethodPost && r.URL.Path == "/user/repos":
		login := v.Login
		if login == "" {
			login = "operator"
		}
		name, _ := body["name"].(string)
		full := login + "/" + name
		if _, has := v.Created[full]; has || v.known(full) || name == "" {
			w.WriteHeader(http.StatusUnprocessableEntity)
			w.Write([]byte(`{"message":"Repository creation failed.","errors":[{"message":"name already exists on this account"}]}`))
			return true
		}
		delete(body, "name")
		v.add(full, body, !v.HidesNew)
		if m := v.Mirror; m != nil {
			m.mu.Lock()
			m.add(full, body, true)
			m.mu.Unlock()
		}
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(v.repo(full))
	case r.Method == http.MethodPut && len(parts) > 4 && parts[0] == "repos" && parts[3] == "contents":
		full, path := parts[1]+"/"+parts[2], strings.Join(parts[4:], "/")
		content, err := base64.StdEncoding.DecodeString(body["content"].(string))
		message, _ := body["message"].(string)
		switch {
		case !v.known(full):
			w.WriteHeader(http.StatusNotFound)
			return true
		case err != nil || message == "":
			w.WriteHeader(http.StatusUnprocessableEntity)
			return true
		}
		if _, has := v.Written[full][path]; has {
			// A file that is there is changed only with its identifier.
			w.WriteHeader(http.StatusUnprocessableEntity)
			w.Write([]byte(`{"message":"Invalid request.\n\n\"sha\" wasn't supplied."}`))
			return true
		}
		v.put(full, path, string(content), message)
		if m := v.Mirror; m != nil {
			m.mu.Lock()
			m.put(full, path, string(content), message)
			m.mu.Unlock()
		}
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]any{"content": map[string]any{"path": path}, "commit": map[string]any{"sha": "c0ffee"}})
	default:
		return v.gitChange(w, r, parts, body)
	}
	return true
}

func (v *Vendor) known(full string) bool {
	for _, in := range v.Installs {
		for _, f := range in.Repos {
			if f == full {
				return true
			}
		}
	}
	return false
}

func (v *Vendor) api(w http.ResponseWriter, r *http.Request) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.Calls = append(v.Calls, r.Method+" "+r.URL.RequestURI())
	if r.Method != http.MethodGet && !v.Writes {
		v.T.Errorf("the representative only reads, and yet it sent %s %s", r.Method, r.URL.Path)
	}
	if v.Fail != nil && v.Fail(w, r) {
		return
	}
	if !v.Tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")] {
		w.WriteHeader(http.StatusUnauthorized)
		w.Write([]byte(`{"message":"Bad credentials"}`))
		return
	}
	if r.Header.Get("X-GitHub-Api-Version") == "" {
		v.T.Errorf("no API version on %s", r.URL.Path)
	}
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	per, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
	if page == 0 {
		page = 1
	}
	if per == 0 {
		per = 30
	}
	slice := func(n int) (int, int) { return min((page-1)*per, n), min(page*per, n) }
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodGet {
		if !v.change(w, r, parts) {
			w.WriteHeader(http.StatusNotFound)
		}
		return
	}
	switch {
	case r.URL.Path == "/user":
		login := v.Login
		if login == "" {
			login = "operator"
		}
		json.NewEncoder(w).Encode(map[string]any{"login": login, "id": 7})
	case r.URL.Path == "/user/installations":
		list := []any{}
		permissions := v.Permissions
		if permissions == nil {
			permissions = map[string]any{"contents": "read", "metadata": "read"}
		}
		from, to := slice(len(v.Installs))
		for _, in := range v.Installs[from:to] {
			list = append(list, map[string]any{"id": in.ID, "account": map[string]any{"login": in.Account},
				"app_slug": "the-console-app", "repository_selection": in.Selection,
				"permissions": permissions,
				"html_url":    "https://github.example/settings/installations/" + strconv.Itoa(in.ID)})
		}
		json.NewEncoder(w).Encode(map[string]any{"total_count": len(v.Installs), "installations": list})
	case len(parts) == 4 && parts[1] == "installations" && parts[3] == "repositories":
		for _, in := range v.Installs {
			if strconv.Itoa(in.ID) == parts[2] {
				list := []any{}
				from, to := slice(len(in.Repos))
				for _, full := range in.Repos[from:to] {
					list = append(list, v.repo(full))
				}
				json.NewEncoder(w).Encode(map[string]any{"total_count": len(in.Repos), "repositories": list})
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
	case len(parts) >= 3 && parts[0] == "repos":
		full := parts[1] + "/" + parts[2]
		known := v.known(full)
		rest := strings.Join(parts[3:], "/")
		content, has := v.Files[full]
		switch {
		case !known:
			w.WriteHeader(http.StatusNotFound)
		case rest == "":
			json.NewEncoder(w).Encode(v.repo(full))
		case rest == "commits/heads/main" && v.headOf(full, "main") != "c0ffee":
			w.Write([]byte(v.headOf(full, "main")))
		case rest == "commits/heads/main":
			if v.Empty[full] {
				w.WriteHeader(http.StatusConflict)
				w.Write([]byte(`{"message":"Git Repository is Empty."}`))
				return
			}
			if r.Header.Get("Accept") != "application/vnd.github.sha" {
				v.T.Errorf("the commit was asked whole")
			}
			w.Write([]byte("c0ffee"))
		case rest == "contents/.aleogr/project.json" && has && !v.Empty[full]:
			if ref := r.URL.Query().Get("ref"); ref != "" && ref != v.headOf(full, "main") {
				v.T.Errorf("read from %q", ref)
			}
			json.NewEncoder(w).Encode(map[string]any{"type": "file", "encoding": "base64", "sha": "b10b",
				"content":  base64.StdEncoding.EncodeToString([]byte(content))[:4] + "\n" + base64.StdEncoding.EncodeToString([]byte(content))[4:],
				"html_url": "https://github.example/" + full + "/blob/main/.aleogr/project.json"})
		case v.gitRead(w, r, full, rest):
		case strings.HasPrefix(rest, "contents/") && !v.Empty[full]:
			content, has := v.Written[full][strings.TrimPrefix(rest, "contents/")]
			if !has {
				w.WriteHeader(http.StatusNotFound)
				w.Write([]byte(`{"message":"Not Found"}`))
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"type": "file", "encoding": "base64", "sha": "b10b",
				"content": base64.StdEncoding.EncodeToString([]byte(content))})
		default:
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"message":"Not Found"}`))
		}
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}
