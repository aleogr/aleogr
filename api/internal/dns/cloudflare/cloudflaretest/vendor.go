// Package cloudflaretest is a Cloudflare of make-believe for the tests.
package cloudflaretest

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const (
	Token = "cf-token-kept-in-the-vault"
	// WriteToken is a second token, the one the operator made to write.
	WriteToken = "cf-token-that-writes"
	ZoneID     = "0123456789abcdef0123456789abcdef"
	Domain     = "loja.com.br"
)

type Vendor struct {
	T   *testing.T
	Srv *httptest.Server

	mu      sync.Mutex
	next    int
	Records []map[string]any
	Status  string // what the vendor says of the token; empty: active
	Expires string // when the token ends, if it does
	Revoked bool   // the token was taken back at the vendor
	// WriteRevoked: the second token was taken back at the vendor.
	WriteRevoked bool
	Denied       bool // the token lacks the permission to read records
	// Zones are the other domains the token reaches, by name, and what the
	// vendor says of each ("active", "pending"). NoZones: it may not list.
	Zones map[string]string
	// Others are the records of those domains, by the name of the domain.
	Others  map[string][]map[string]any
	NoZones bool
	Fail    int // when not zero, every call answers this status
	Calls   int
}

func New(t *testing.T) *Vendor {
	v := &Vendor{T: t}
	v.Srv = httptest.NewServer(http.HandlerFunc(v.serve))
	t.Cleanup(v.Srv.Close)
	return v
}

// Record adds a record of the domain.
func (v *Vendor) Record(kind, name, content, comment string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	r := v.record(kind, name, content)
	if comment != "" {
		r["comment"] = comment
	}
	v.Records = append(v.Records, r)
}

// RecordOf adds a record of another domain the token reaches.
func (v *Vendor) RecordOf(domain, kind, name, content string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.Others == nil {
		v.Others = map[string][]map[string]any{}
	}
	v.Others[domain] = append(v.Others[domain], v.record(kind, name, content))
}

// zoneOf is the identifier the fake gives another domain.
func zoneOf(name string) string {
	sum := md5.Sum([]byte(name))
	return hex.EncodeToString(sum[:])
}

func (v *Vendor) record(kind, name, content string) map[string]any {
	v.next++
	return map[string]any{"id": "rec" + strconv.Itoa(v.next), "type": kind, "name": name, "content": content,
		"ttl": 1, "proxied": kind == "A" || kind == "CNAME", "proxiable": true, "comment": nil, "tags": []any{},
		"created_on": "2026-11-01T10:00:00Z", "modified_on": "2026-11-02T10:00:00Z", "meta": map[string]any{}}
}

func (v *Vendor) serve(w http.ResponseWriter, r *http.Request) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.Calls++
	if r.Method != http.MethodGet {
		v.T.Errorf("the console asked the vendor to change something: %s %s", r.Method, r.URL.Path)
		answer(w, http.StatusMethodNotAllowed, nil, nil, 405, "no")
		return
	}
	switch {
	case v.Fail != 0:
		answer(w, v.Fail, nil, nil, 0, "the vendor is not well")
	case v.Revoked && r.Header.Get("Authorization") == "Bearer "+Token,
		v.WriteRevoked && r.Header.Get("Authorization") == "Bearer "+WriteToken,
		r.Header.Get("Authorization") != "Bearer "+Token && r.Header.Get("Authorization") != "Bearer "+WriteToken:
		// What the vendor answered to a made-up token on 15 Dec 2026: each
		// route has its own status and code.
		switch {
		case r.URL.Path == "/user/tokens/verify":
			answer(w, http.StatusUnauthorized, nil, nil, 1000, "Invalid API Token")
		case strings.HasSuffix(r.URL.Path, "/dns_records"):
			answer(w, http.StatusUnauthorized, nil, nil, 10000, "Authentication error")
		default:
			answer(w, http.StatusForbidden, nil, nil, 9109, "Invalid access token")
		}
	case r.URL.Path == "/user/tokens/verify":
		status := v.Status
		if status == "" {
			status = "active"
		}
		result := map[string]any{"id": "tok1", "status": status}
		if v.Expires != "" {
			result["expires_on"] = v.Expires
		}
		answer(w, http.StatusOK, result, nil, 0, "")
	case strings.HasSuffix(r.URL.Path, "/dns_records"):
		records, known := v.Records, r.URL.Path == "/zones/"+ZoneID+"/dns_records"
		for name := range v.Zones {
			if r.URL.Path == "/zones/"+zoneOf(name)+"/dns_records" {
				records, known = v.Others[name], true
			}
		}
		if !known {
			answer(w, http.StatusNotFound, nil, nil, 7003, "Could not route to the zone, perhaps your object identifier is invalid?")
			return
		}
		if v.Denied {
			answer(w, http.StatusForbidden, nil, nil, 10000, "Authentication error")
			return
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		per, _ := strconv.Atoi(r.URL.Query().Get("per_page"))
		if page < 1 || per < 1 {
			v.T.Errorf("the page was not asked for: %s", r.URL.RawQuery)
			page, per = 1, 100
		}
		from, to := min((page-1)*per, len(records)), min(page*per, len(records))
		answer(w, http.StatusOK, records[from:to], map[string]any{"page": page, "per_page": per, "count": to - from,
			"total_count": len(records), "total_pages": (len(records) + per - 1) / per}, 0, "")
	case r.URL.Path == "/zones/"+ZoneID:
		answer(w, http.StatusOK, map[string]any{"id": ZoneID, "name": Domain, "status": "active"}, nil, 0, "")
	case r.URL.Path == "/zones":
		if v.NoZones {
			answer(w, http.StatusForbidden, nil, nil, 10000, "Authentication error")
			return
		}
		all := []map[string]any{}
		if asked := r.URL.Query().Get("name"); asked == "" || asked == Domain {
			all = append(all, map[string]any{"id": ZoneID, "name": Domain, "status": "active", "paused": false})
		}
		for name, status := range v.Zones {
			if asked := r.URL.Query().Get("name"); asked != "" && asked != name {
				continue
			}
			all = append(all, map[string]any{"id": zoneOf(name), "name": name, "status": status, "paused": false})
		}
		answer(w, http.StatusOK, all, map[string]any{"page": 1, "total_pages": 1}, 0, "")
	case strings.HasPrefix(r.URL.Path, "/zones/"):
		answer(w, http.StatusNotFound, nil, nil, 7003, "Could not route to the zone, perhaps your object identifier is invalid?")
	default:
		v.T.Errorf("a call the console should not make: %s", r.URL.Path)
		answer(w, http.StatusNotFound, nil, nil, 7000, "No route for that URI")
	}
}

func answer(w http.ResponseWriter, status int, result, info any, code int, message string) {
	body := map[string]any{"success": status == http.StatusOK, "errors": []any{}, "messages": []any{}, "result": result}
	if info != nil {
		body["result_info"] = info
	}
	if status != http.StatusOK {
		body["errors"] = []any{map[string]any{"code": code, "message": message}}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}
