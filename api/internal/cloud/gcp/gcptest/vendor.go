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
	"time"
)

const (
	ClientID     = "the-client"
	ClientSecret = "the-client-secret"
	prefix       = "https://www.googleapis.com/auth/"
)

// Asked is what the console is expected to ask for.
var Asked = []string{"cloud-platform.read-only", "compute.readonly", "run.readonly", "sqlservice.admin", "cloud-scheduler"}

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
	scopeOf  map[string]string // code or renewal -> what was asked with it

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

	// Usage is what is in the billing export. NoTable: the export has not
	// made the table yet.
	Usage   []Usage
	NoTable bool
	// CostsRefuse, when set, is the reason every question about costs is
	// refused with, as BigQuery does (status 400, or 403 for accessDenied).
	CostsRefuse string
	// CostsSlow: the vendor answers that the question is not finished.
	CostsSlow bool
	// Questions holds every question asked of the export, as it came.
	Questions []map[string]any

	// The writing side (write.go). CanWrite: calls that change something
	// are answered instead of failing the test.
	CanWrite bool
	Things   map[string]map[string]any // what was made, by the path it is read at
	pending  map[string]int
	leaving  map[string]int    // removed, and still shown for so many readings
	bucketOf map[string]string // the box each bucket made here is of
	// Busy is how many times what is asked ends in the vendor saying that
	// the thing is in use ("database", "network") or that it failed ("copy").
	// "waking": an instance that was turned on does not answer yet.
	Busy map[string]int
	Owns map[string]bool // the users of a database that own something there
	// Late is for how many searches a box marked for removal is still found
	// as it was: the vendor's search is behind what was done.
	Late      int
	late      map[string]int
	Slow      int             // how many readings a new thing is "being made" for
	Writes    []string        // every call that changed something: "POST /path"
	Refuse    map[string]int  // "POST /path", "GET /path" -> the status it is refused with
	Enabled   map[string]bool // "box service" -> switched on
	Hosts     map[string]bool // boxes whose networks may be shared
	NoShare   bool            // the account may not share a network
	NoFolders bool            // the account may not create a folder
}

// BillingProject and BillingTable are where the fake's export is.
const (
	BillingProject = "example-console-ab12"
	BillingTable   = BillingProject + ".billing_export.gcp_billing_export_v1_000000_AAAAAA_111111"
)

// Usage is one line of the billing export: what a box spent in one hour.
// Amounts are in millionths.
type Usage struct {
	Box      string // empty: not tied to a box
	Currency string
	Cost     int64
	Credit   int64 // zero or negative
	Start    time.Time
}

func New(t *testing.T) *Vendor {
	v := &Vendor{T: t, Codes: map[string]string{}, Tokens: map[string]bool{}, Renewals: map[string]bool{}, scopeOf: map[string]string{},
		Wildcard: map[string]bool{}, Regions: []string{"us-central1", "southamerica-east1"},
		Data: map[string]any{}, Off: map[string]bool{}, Denied: map[string]bool{}, Calls: map[string]int{},
		Things: map[string]map[string]any{}, pending: map[string]int{}, leaving: map[string]int{}, late: map[string]int{}, bucketOf: map[string]string{}, Owns: map[string]bool{}, Busy: map[string]int{}, Refuse: map[string]int{}, Enabled: map[string]bool{}, Hosts: map[string]bool{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /accounts.google.com/o/oauth2/v2/auth", v.authorize)
	mux.HandleFunc("POST /oauth2.googleapis.com/token", v.token)
	mux.HandleFunc("POST /oauth2.googleapis.com/revoke", v.revoke)
	mux.HandleFunc("POST /bigquery.googleapis.com/bigquery/v2/projects/{project}/queries", v.query)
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
		v.scopeOf[code] = q.Get("scope")
		back.Set("code", code)
	}
	http.Redirect(w, r, q.Get("redirect_uri")+"?"+back.Encode(), http.StatusFound)
}

// granted is what the token answer says was lent: what the operator
// granted or, when the test says nothing, what was asked.
func (v *Vendor) granted(asked string) string {
	grant := v.Grant
	if grant == nil {
		if asked != "" {
			return asked
		}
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
			answer, status = map[string]any{"access_token": tok, "expires_in": 3599, "scope": v.granted(v.scopeOf[r.Form.Get("refresh_token")]), "token_type": "Bearer"}, http.StatusOK
		}
	case r.Form.Get("grant_type") == "authorization_code":
		v.Exchanges++
		code := r.Form.Get("code")
		if challenge, ok := v.Codes[code]; ok && challenge == Challenge(r.Form.Get("code_verifier")) {
			delete(v.Codes, code)
			ren := "1//" + strconv.Itoa(v.next)
			v.Tokens[tok], v.Renewals[ren] = true, true
			v.scopeOf[ren] = v.scopeOf[code]
			answer, status = map[string]any{"access_token": tok, "expires_in": 3599, "refresh_token": ren,
				"scope": v.granted(v.scopeOf[code]), "token_type": "Bearer"}, http.StatusOK
		}
	}
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(answer)
}

// revoke takes back an access and, with it, every other access and every
// renewal the operator gave this client (docs/facts.md).
func (v *Vendor) revoke(w http.ResponseWriter, r *http.Request) {
	v.mu.Lock()
	defer v.mu.Unlock()
	_ = r.ParseForm()
	tok := r.Form.Get("token")
	if !v.Tokens[tok] {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	v.Tokens = map[string]bool{}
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
	if r.Method != http.MethodGet && !v.CanWrite {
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
	if strings.Contains(path, "/projects/") && !strings.HasPrefix(path, "/cloudresourcemanager.") {
		inside, _, _ := strings.Cut(path[strings.Index(path, "/projects/")+len("/projects/"):], "/")
		if v.Things["/cloudresourcemanager.googleapis.com/v3/projects/"+inside]["state"] == "DELETE_REQUESTED" {
			refuse(w, http.StatusForbidden, "This API method requires billing to be enabled.", "BILLING_DISABLED")
			return
		}
	}
	if i := strings.Index(path, "/locations/-/"); i >= 0 && !v.Wildcard[path[:i+len("/locations/")]] {
		refuse(w, http.StatusBadRequest, `Location must be a valid region, and cannot be the "-" wildcard.`, "")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if r.Method != http.MethodGet {
		v.write(w, r)
		return
	}
	if status, there := v.Refuse["GET "+path]; there {
		refuse(w, status, "this reading is refused", "")
		return
	}
	if v.CanWrite {
		at := path
		if n := r.URL.Query().Get("network"); n != "" {
			at += "?network=" + n
		}
		if p := r.URL.Query().Get("parent"); p != "" && strings.HasPrefix(path, "/cloudresourcemanager.") {
			at += "?parent=" + p
		}
		if v.readThing(w, at, r.URL.Query().Get("project")) {
			return
		}
	}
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

// query answers the one question the console may ask of the billing
// export. Anything that is not that reading fails the test.
func (v *Vendor) query(w http.ResponseWriter, r *http.Request) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.Calls[r.URL.Path]++
	if !v.Tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")] {
		refuse(w, http.StatusUnauthorized, "Request had invalid authentication credentials.", "ACCESS_TOKEN_EXPIRED")
		return
	}
	var asked map[string]any
	if err := json.NewDecoder(r.Body).Decode(&asked); err != nil {
		v.T.Errorf("the question about costs is not JSON: %v", err)
	}
	v.Questions = append(v.Questions, asked)
	sql, _ := asked["query"].(string)
	low := strings.ToLower(sql)
	if !strings.HasPrefix(low, "select ") || strings.Contains(sql, ";") {
		v.T.Errorf("the console may only read the export: %s", sql)
	}
	bare := strings.ReplaceAll(low, "`"+strings.ToLower(BillingTable)+"`", "")
	for _, word := range []string{"insert", "update", "delete", "merge", "create", "drop", "alter", "truncate", "export", "call "} {
		if strings.Contains(bare, word) {
			v.T.Errorf("the question about costs has %q in it: %s", word, sql)
		}
	}
	if legacy, ok := asked["useLegacySql"].(bool); !ok || legacy {
		v.T.Errorf("the question must say it is standard SQL")
	}
	ceiling, _ := asked["maximumBytesBilled"].(string)
	if n, err := strconv.ParseInt(ceiling, 10, 64); err != nil || n <= 0 || n > 100<<20 {
		v.T.Errorf("the question has no ceiling of bytes, or too high a one: %q", ceiling)
	}
	bounds := map[string]time.Time{}
	params, _ := asked["queryParameters"].([]any)
	for _, p := range params {
		m, _ := p.(map[string]any)
		name, _ := m["name"].(string)
		value, _ := m["parameterValue"].(map[string]any)
		text, _ := value["value"].(string)
		at, err := time.Parse("2006-01-02 15:04:05-07:00", text)
		if err != nil {
			v.T.Errorf("the bound %q is not a time: %q", name, text)
		}
		bounds[name] = at
	}
	if len(bounds) != 2 || bounds["from"].IsZero() || bounds["to"].IsZero() {
		v.T.Errorf("the question does not say its period: %v", params)
	}
	fail := func(status int, reason string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": status,
			"message": "about " + BillingTable + ": " + reason, "errors": []any{map[string]any{"reason": reason}}}})
	}
	switch {
	case v.Fail != 0:
		refuse(w, v.Fail, "the vendor is not well", "")
		return
	case r.PathValue("project") != BillingProject || !strings.Contains(sql, "`"+BillingTable+"`"):
		fail(http.StatusNotFound, "notFound")
		return
	case v.NoTable:
		fail(http.StatusNotFound, "notFound")
		return
	case v.CostsRefuse == "accessDenied":
		fail(http.StatusForbidden, v.CostsRefuse)
		return
	case v.CostsRefuse != "":
		fail(http.StatusBadRequest, v.CostsRefuse)
		return
	case v.CostsSlow:
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"jobComplete": false})
		return
	}
	type key struct{ box, currency string }
	type sum struct {
		cost, credit int64
		until        time.Time
	}
	sums := map[key]*sum{}
	var order []key
	for _, u := range v.Usage {
		if u.Start.Before(bounds["from"]) || !u.Start.Before(bounds["to"]) {
			continue
		}
		k := key{u.Box, u.Currency}
		if sums[k] == nil {
			sums[k] = &sum{}
			order = append(order, k)
		}
		sums[k].cost += u.Cost
		sums[k].credit += u.Credit
		if end := u.Start.Add(time.Hour); end.After(sums[k].until) {
			sums[k].until = end
		}
	}
	var last time.Time
	for _, u := range v.Usage {
		if end := u.Start.Add(time.Hour); end.After(last) {
			last = end
		}
	}
	rows := []any{}
	for _, k := range order {
		var box any = k.box
		if k.box == "" {
			box = nil
		}
		rows = append(rows, map[string]any{"f": []any{map[string]any{"v": box}, map[string]any{"v": k.currency},
			map[string]any{"v": strconv.FormatInt(sums[k].cost, 10)}, map[string]any{"v": strconv.FormatInt(sums[k].credit, 10)},
			map[string]any{"v": sums[k].until.UTC().Format(time.RFC3339)}}})
	}
	if strings.Contains(sql, "UNION ALL") {
		// The line of the whole export: up to when it goes, in any period.
		var until any
		if !last.IsZero() {
			until = last.UTC().Format(time.RFC3339)
		}
		rows = append(rows, map[string]any{"f": []any{map[string]any{"v": nil}, map[string]any{"v": ""},
			map[string]any{"v": "0"}, map[string]any{"v": "0"}, map[string]any{"v": until}}})
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"kind": "bigquery#queryResponse", "jobComplete": true, "rows": rows,
		"totalRows": strconv.Itoa(len(rows)), "totalBytesProcessed": "1024"})
}
