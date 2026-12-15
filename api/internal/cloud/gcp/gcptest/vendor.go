// Package gcptest is Google Cloud made of nothing, for tests: the pages
// where the operator authorizes, the token exchange and the services the
// console reads. Any call that is not a reading fails the test.
package gcptest

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const (
	ClientID     = "the-client"
	ClientSecret = "the-client-secret"
	prefix       = "https://www.googleapis.com/auth/"
)

// Asked is what the console is expected to ask for.
var Asked = []string{"cloud-platform.read-only", "run.readonly", "sqlservice.admin", "cloud-scheduler"}

// Vendor is the fake. Its fields may be changed between calls.
type Vendor struct {
	T   *testing.T
	Srv *httptest.Server

	mu       sync.Mutex
	next     int
	Codes    map[string]string // code -> PKCE challenge
	Tokens   map[string]bool   // access tokens that work
	Renewals map[string]bool   // renewals that work
	Revoked  []string

	Deny      bool     // the operator says no
	Grant     []string // what the operator grants; nil: everything asked
	LastScope string   // what was asked at the authorize page
	Fail      int      // when not zero, every reading answers this status

	// Wildcard lists the paths, up to "/locations/", that accept "-" for
	// every region. Any other answers 400 to it, as Cloud Run does.
	Wildcard map[string]bool
	// Regions is what each service says when asked which regions exist.
	Regions []string
	// Data holds the answers of the readings, by path and query, for
	// example "/run.googleapis.com/v2/projects/p/locations/r/services".
	// A path without an answer is an empty list.
	Data map[string]any
	// Off lists path prefixes whose service is turned off.
	Off map[string]bool
	// Denied lists path prefixes the account may not read.
	Denied map[string]bool
	// Exchanges counts the codes brought for exchange, good or not.
	Exchanges int
	// Calls counts the readings, by path.
	Calls map[string]int
}

func New(t *testing.T) *Vendor {
	v := &Vendor{T: t, Codes: map[string]string{}, Tokens: map[string]bool{}, Renewals: map[string]bool{},
		Wildcard: map[string]bool{}, Regions: []string{"us-central1", "southamerica-east1"},
		Data: map[string]any{}, Off: map[string]bool{}, Denied: map[string]bool{}, Calls: map[string]int{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /accounts.google.com/o/oauth2/v2/auth", v.authorize)
	mux.HandleFunc("POST /oauth2.googleapis.com/token", v.token)
	mux.HandleFunc("POST /oauth2.googleapis.com/revoke", v.revoke)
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

func (v *Vendor) authorize(w http.ResponseWriter, r *http.Request) {
	v.mu.Lock()
	defer v.mu.Unlock()
	q := r.URL.Query()
	v.LastScope = q.Get("scope")
	back := url.Values{"state": {q.Get("state")}}
	if q.Get("client_id") != ClientID || q.Get("code_challenge_method") != "S256" || q.Get("response_type") != "code" ||
		q.Get("access_type") != "offline" || q.Get("prompt") != "consent" {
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

func (v *Vendor) granted() string {
	grant := v.Grant
	if grant == nil {
		grant = Asked
	}
	full := make([]string, len(grant))
	for i, s := range grant {
		full[i] = prefix + s
	}
	return strings.Join(full, " ")
}

// Lend makes an access token that works.
func (v *Vendor) Lend() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.next++
	tok := "ya29." + strconv.Itoa(v.next)
	v.Tokens[tok] = true
	return tok
}

func (v *Vendor) token(w http.ResponseWriter, r *http.Request) {
	v.mu.Lock()
	defer v.mu.Unlock()
	_ = r.ParseForm()
	w.Header().Set("Content-Type", "application/json")
	answer := map[string]any{"error": "invalid_grant"}
	status := http.StatusBadRequest
	v.next++
	tok := "ya29." + strconv.Itoa(v.next)
	switch {
	case r.Form.Get("client_id") != ClientID || r.Form.Get("client_secret") != ClientSecret:
		answer, status = map[string]any{"error": "invalid_client"}, http.StatusUnauthorized
	case r.Form.Get("grant_type") == "refresh_token":
		// The renewal keeps working: no new one is given.
		if v.Renewals[r.Form.Get("refresh_token")] {
			v.Tokens[tok] = true
			answer, status = map[string]any{"access_token": tok, "expires_in": 3599, "scope": v.granted(), "token_type": "Bearer"}, http.StatusOK
		}
	case r.Form.Get("grant_type") == "authorization_code":
		v.Exchanges++
		code := r.Form.Get("code")
		if challenge, ok := v.Codes[code]; ok && challenge == Challenge(r.Form.Get("code_verifier")) {
			delete(v.Codes, code)
			ren := "1//" + strconv.Itoa(v.next)
			v.Tokens[tok], v.Renewals[ren] = true, true
			answer, status = map[string]any{"access_token": tok, "expires_in": 3599, "refresh_token": ren,
				"scope": v.granted(), "token_type": "Bearer"}, http.StatusOK
		}
	}
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(answer)
}

// revoke takes back an access and, with it, every renewal.
func (v *Vendor) revoke(w http.ResponseWriter, r *http.Request) {
	v.mu.Lock()
	defer v.mu.Unlock()
	_ = r.ParseForm()
	tok := r.Form.Get("token")
	if !v.Tokens[tok] {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	delete(v.Tokens, tok)
	v.Renewals = map[string]bool{}
	v.Revoked = append(v.Revoked, tok)
	w.WriteHeader(http.StatusOK)
}

func refuse(w http.ResponseWriter, status int, message, reason string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	e := map[string]any{"code": status, "message": message}
	if reason != "" {
		e["details"] = []any{map[string]any{"@type": "type.googleapis.com/google.rpc.ErrorInfo", "reason": reason}}
	}
	json.NewEncoder(w).Encode(map[string]any{"error": e})
}

func (v *Vendor) api(w http.ResponseWriter, r *http.Request) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if r.Method != http.MethodGet {
		v.T.Errorf("the console may only read: it called %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	path := r.URL.Path
	v.Calls[path]++
	if !v.Tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")] {
		refuse(w, http.StatusUnauthorized, "Request had invalid authentication credentials.", "ACCESS_TOKEN_EXPIRED")
		return
	}
	if v.Fail != 0 {
		refuse(w, v.Fail, "the vendor is not well", "")
		return
	}
	for off := range v.Off {
		if strings.HasPrefix(path, off) {
			refuse(w, http.StatusForbidden, "The API has not been used in the project before or it is disabled.", "SERVICE_DISABLED")
			return
		}
	}
	for denied := range v.Denied {
		if strings.HasPrefix(path, denied) {
			refuse(w, http.StatusForbidden, "Permission denied on '"+denied+"' (or it may not exist).", "")
			return
		}
	}
	if i := strings.Index(path, "/locations/-/"); i >= 0 && !v.Wildcard[path[:i+len("/locations/")]] {
		refuse(w, http.StatusBadRequest, `Location must be a valid region, and cannot be the "-" wildcard.`, "")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	key := path
	if page := r.URL.Query().Get("pageToken"); page != "" {
		key += "?pageToken=" + page
	}
	if answer, ok := v.Data[key]; ok {
		json.NewEncoder(w).Encode(answer)
		return
	}
	if strings.HasSuffix(path, "/locations") {
		var all []any
		for _, region := range v.Regions {
			all = append(all, map[string]any{"locationId": region, "name": path + "/" + region})
		}
		json.NewEncoder(w).Encode(map[string]any{"locations": all})
		return
	}
	w.Write([]byte("{}"))
}
