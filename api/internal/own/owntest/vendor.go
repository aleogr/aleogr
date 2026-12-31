// Package owntest is the cloud the service runs in, for tests: it answers
// who the service is, keeps documents as the notebook's vendor does, and
// takes calls as the queue's vendor does.
package owntest

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	Project = "example-console"
	Token   = "own-access"
	Queue   = "projects/example-console/locations/us-central1/queues/tasks"
)

// Queued is one call the queue holds.
type Queued struct {
	URL      string
	Body     []byte
	Schedule string
}

type doc struct {
	fields  json.RawMessage
	version int
}

// Vendor is the fake cloud.
type Vendor struct {
	Srv *httptest.Server

	mu     sync.Mutex
	docs   map[string]doc
	Calls  []Queued
	Tokens int  // how many times an access was asked
	Down   bool // the notebook and the queue answer 503
}

func New(t *testing.T) *Vendor {
	v := &Vendor{docs: map[string]doc{}}
	v.Srv = httptest.NewServer(http.HandlerFunc(v.serve))
	t.Cleanup(v.Srv.Close)
	return v
}

// Erase empties the notebook, as the operator would at the vendor.
func (v *Vendor) Erase() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.docs = map[string]doc{}
}

// Take returns the calls the queue holds and empties it.
func (v *Vendor) Take() []Queued {
	v.mu.Lock()
	defer v.mu.Unlock()
	calls := v.Calls
	v.Calls = nil
	return calls
}

// Raw returns everything the notebook holds, as text.
func (v *Vendor) Raw() string {
	v.mu.Lock()
	defer v.mu.Unlock()
	var all []string
	for _, d := range v.docs {
		all = append(all, string(d.fields))
	}
	return strings.Join(all, "\n")
}

func fail(w http.ResponseWriter, code int, status string) {
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{"code": code, "status": status, "message": "said by the fake vendor"}})
}

func stamp(n int) string {
	return time.Date(2026, 1, 1, 0, 0, 0, n*1000, time.UTC).Format(time.RFC3339Nano)
}

func (v *Vendor) serve(w http.ResponseWriter, r *http.Request) {
	v.mu.Lock()
	defer v.mu.Unlock()
	p := r.URL.Path
	if strings.HasPrefix(p, "/computeMetadata/v1/") {
		if r.Header.Get("Metadata-Flavor") != "Google" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		switch strings.TrimPrefix(p, "/computeMetadata/v1/") {
		case "project/project-id":
			_, _ = io.WriteString(w, Project)
		case "instance/service-accounts/default/token":
			v.Tokens++
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": Token, "expires_in": 3600})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+Token {
		fail(w, http.StatusUnauthorized, "UNAUTHENTICATED")
		return
	}
	if v.Down {
		fail(w, http.StatusServiceUnavailable, "UNAVAILABLE")
		return
	}
	body, _ := io.ReadAll(r.Body)
	const docs = "/v1/projects/" + Project + "/databases/(default)/documents"
	switch {
	case p == "/v2/"+Queue+"/tasks" && r.Method == http.MethodPost:
		var in struct {
			Task struct {
				HTTPRequest struct {
					URL    string `json:"url"`
					Method string `json:"httpMethod"`
					Body   string `json:"body"`
				} `json:"httpRequest"`
				ScheduleTime string `json:"scheduleTime"`
			} `json:"task"`
		}
		raw, err := base64.StdEncoding.DecodeString("")
		if json.Unmarshal(body, &in) == nil {
			raw, err = base64.StdEncoding.DecodeString(in.Task.HTTPRequest.Body)
		}
		if err != nil || in.Task.HTTPRequest.URL == "" || in.Task.HTTPRequest.Method != "POST" {
			fail(w, http.StatusBadRequest, "INVALID_ARGUMENT")
			return
		}
		v.Calls = append(v.Calls, Queued{URL: in.Task.HTTPRequest.URL, Body: raw, Schedule: in.Task.ScheduleTime})
		_, _ = io.WriteString(w, `{"name":"`+Queue+`/tasks/1"}`)
	case p == docs+"/tasks" && r.Method == http.MethodPost:
		id := r.URL.Query().Get("documentId")
		var in struct {
			Fields json.RawMessage `json:"fields"`
		}
		if json.Unmarshal(body, &in) != nil || id == "" {
			fail(w, http.StatusBadRequest, "INVALID_ARGUMENT")
			return
		}
		if _, ok := v.docs[id]; ok {
			fail(w, http.StatusConflict, "ALREADY_EXISTS")
			return
		}
		v.docs[id] = doc{fields: in.Fields, version: 1}
		v.write(w, id)
	case strings.HasPrefix(p, docs+"/tasks/"):
		id := strings.TrimPrefix(p, docs+"/tasks/")
		d, ok := v.docs[id]
		switch r.Method {
		case http.MethodGet:
			if !ok {
				fail(w, http.StatusNotFound, "NOT_FOUND")
				return
			}
			v.write(w, id)
		case http.MethodPatch:
			if at := r.URL.Query().Get("currentDocument.updateTime"); at != "" && (!ok || at != stamp(d.version)) {
				fail(w, http.StatusBadRequest, "FAILED_PRECONDITION")
				return
			}
			var in struct {
				Fields json.RawMessage `json:"fields"`
			}
			if json.Unmarshal(body, &in) != nil {
				fail(w, http.StatusBadRequest, "INVALID_ARGUMENT")
				return
			}
			v.docs[id] = doc{fields: in.Fields, version: d.version + 1}
			v.write(w, id)
		default:
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	case p == docs+":runQuery" && r.Method == http.MethodPost:
		var in struct {
			Query struct {
				Limit int `json:"limit"`
				Where struct {
					Field struct {
						Field struct {
							Path string `json:"fieldPath"`
						} `json:"field"`
						Op    string `json:"op"`
						Value struct {
							Array struct {
								Values []struct {
									String string `json:"stringValue"`
								} `json:"values"`
							} `json:"arrayValue"`
						} `json:"value"`
					} `json:"fieldFilter"`
				} `json:"where"`
			} `json:"structuredQuery"`
		}
		_ = json.Unmarshal(body, &in)
		ids := []string{}
		filter := in.Query.Where.Field
		for id, d := range v.docs {
			if filter.Op == "IN" {
				var has map[string]struct {
					String string `json:"stringValue"`
				}
				_ = json.Unmarshal(d.fields, &has)
				in := false
				for _, value := range filter.Value.Array.Values {
					in = in || has[filter.Field.Path].String == value.String
				}
				if !in {
					continue
				}
			}
			ids = append(ids, id)
		}
		// Identifiers start with the time, so sorting them backwards is
		// sorting by "started", newest first.
		sort.Sort(sort.Reverse(sort.StringSlice(ids)))
		if in.Query.Limit > 0 && len(ids) > in.Query.Limit {
			ids = ids[:in.Query.Limit]
		}
		rows := []string{}
		for _, id := range ids {
			rows = append(rows, `{"document":`+v.document(id)+`}`)
		}
		if len(rows) == 0 {
			rows = append(rows, `{"readTime":"`+stamp(0)+`"}`)
		}
		_, _ = io.WriteString(w, "["+strings.Join(rows, ",")+"]")
	default:
		fail(w, http.StatusNotFound, "NOT_FOUND")
	}
}

func (v *Vendor) document(id string) string {
	d := v.docs[id]
	return `{"name":"projects/` + Project + `/databases/(default)/documents/tasks/` + id + `","fields":` + string(d.fields) +
		`,"updateTime":` + strconv.Quote(stamp(d.version)) + `}`
}

func (v *Vendor) write(w http.ResponseWriter, id string) { _, _ = io.WriteString(w, v.document(id)) }
