// Package cloudflaretest is a fake of what the door family calls at
// Cloudflare: the zone, the guest lists, the Workers and their addresses.
package cloudflaretest

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// The fictitious places the fake answers for.
const (
	Zone      = "0123456789abcdef0123456789abcdef"
	Account   = "fedcba9876543210fedcba9876543210"
	Domain    = "example.dev"
	Team      = "example-team.cloudflareaccess.com"
	ReadToken = "read-token"
	Token     = "write-token"
)

// Script is a Worker as it was uploaded.
type Script struct {
	Tags      []string
	Bindings  map[string]string
	Module    string
	Subdomain bool // the vendor's own address: on until it is switched off
}

type Vendor struct {
	T      *testing.T
	Server *httptest.Server

	mu       sync.Mutex
	next     int
	Apps     []map[string]any
	Policies []map[string]any
	Tags     []string
	Scripts  map[string]*Script
	Domains  map[string]string // address → the Worker that holds it
	Zones    map[string]string // the other domains of the account → how the vendor says each is
	Users    []map[string]any  // who signed in, with their seats
	Out      []string          // who was signed out
	Calls    []string          // every call that was not a reading
	// OnAttach is called when a Worker is given an address.
	OnAttach func()
	// Refuse answers 403 to the calls whose path has this in it.
	Refuse string
	// RefuseAfterWrite answers 403 to the readings whose path has this in
	// it, once something was written (Calls is not empty).
	RefuseAfterWrite string
}

func New(t *testing.T) *Vendor {
	v := &Vendor{T: t, Scripts: map[string]*Script{}, Domains: map[string]string{}, Zones: map[string]string{}}
	v.Server = httptest.NewServer(http.HandlerFunc(v.serve))
	t.Cleanup(v.Server.Close)
	return v
}

// ZoneOf is the identifier the fake gives another domain of the account.
func ZoneOf(name string) string {
	sum := md5.Sum([]byte(name))
	return hex.EncodeToString(sum[:])
}

// holds tells the domain an address is of.
func (v *Vendor) holds(address string) (id, name string) {
	if address == Domain || strings.HasSuffix(address, "."+Domain) {
		return Zone, Domain
	}
	for zone := range v.Zones {
		if address == zone || strings.HasSuffix(address, "."+zone) {
			return ZoneOf(zone), zone
		}
	}
	return "", ""
}

// at is an address held by a Worker, as the vendor answers it.
func (v *Vendor) at(address, holder string) map[string]any {
	id, name := v.holds(address)
	return map[string]any{"id": "at-" + address, "hostname": address, "service": holder, "zone_id": id, "zone_name": name}
}

func answer(w http.ResponseWriter, result any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]any{"success": true, "errors": []any{}, "result": result})
}

func refuse(w http.ResponseWriter, status int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(map[string]any{"success": false, "errors": []any{map[string]any{"code": 10000, "message": message}}})
}

func (v *Vendor) id() string {
	v.next++
	return "id-" + strconv.Itoa(v.next)
}

func (v *Vendor) serve(w http.ResponseWriter, r *http.Request) {
	v.mu.Lock()
	defer v.mu.Unlock()
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	path := r.URL.Path
	if r.Method != http.MethodGet {
		v.Calls = append(v.Calls, r.Method+" "+path)
	}
	if v.Refuse != "" && strings.Contains(path, v.Refuse) {
		refuse(w, http.StatusForbidden, "Authentication error")
		return
	}
	if v.RefuseAfterWrite != "" && r.Method == http.MethodGet && len(v.Calls) > 0 && strings.Contains(path, v.RefuseAfterWrite) {
		refuse(w, http.StatusForbidden, "Authentication error")
		return
	}
	if path == "/zones/"+Zone {
		if token != ReadToken || r.Method != http.MethodGet {
			refuse(w, http.StatusForbidden, "Authentication error")
			return
		}
		answer(w, map[string]any{"id": Zone, "name": Domain, "account": map[string]any{"id": Account}})
		return
	}
	if path == "/zones" && r.Method == http.MethodGet {
		if token != ReadToken {
			refuse(w, http.StatusForbidden, "Authentication error")
			return
		}
		list := []any{}
		for name, status := range v.Zones {
			if name == r.URL.Query().Get("name") {
				list = append(list, map[string]any{"id": ZoneOf(name), "name": name, "status": status, "account": map[string]any{"id": Account}})
			}
		}
		answer(w, list)
		return
	}
	rest, ok := strings.CutPrefix(path, "/accounts/"+Account)
	if !ok || token != Token {
		refuse(w, http.StatusForbidden, "Authentication error")
		return
	}
	if rest == "/access/seats" && r.Method == http.MethodPatch {
		var seats []struct {
			UID     string `json:"seat_uid"`
			Access  *bool  `json:"access_seat"`
			Gateway *bool  `json:"gateway_seat"`
		}
		if json.NewDecoder(r.Body).Decode(&seats) != nil {
			refuse(w, http.StatusBadRequest, "not a list of seats")
			return
		}
		for _, s := range seats {
			for _, u := range v.Users {
				if u["seat_uid"] == s.UID && s.Access != nil && s.Gateway != nil {
					u["access_seat"], u["gateway_seat"] = *s.Access, *s.Gateway
				}
			}
		}
		answer(w, []any{})
		return
	}
	var body map[string]any
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &body); err != nil {
			refuse(w, http.StatusBadRequest, "not json")
			return
		}
	}
	switch {
	case rest == "/access/organizations" && r.Method == http.MethodGet:
		answer(w, map[string]any{"auth_domain": Team, "name": "example"})
	case rest == "/access/tags" && r.Method == http.MethodGet:
		tags := []any{}
		for _, t := range v.Tags {
			tags = append(tags, map[string]any{"name": t})
		}
		answer(w, tags)
	case rest == "/access/tags" && r.Method == http.MethodPost:
		name, _ := body["name"].(string)
		v.Tags = append(v.Tags, name)
		answer(w, map[string]any{"name": name})
	case rest == "/access/apps" && r.Method == http.MethodGet:
		if r.URL.Query().Get("page") != "1" {
			answer(w, []any{})
			return
		}
		answer(w, v.Apps)
	case rest == "/access/apps" && r.Method == http.MethodPost:
		for _, t := range tagsOf(body) {
			if !contains(v.Tags, t) {
				refuse(w, http.StatusBadRequest, "tag does not exist")
				return
			}
		}
		body["id"], body["aud"] = v.id(), "aud-"+strconv.Itoa(v.next)
		v.Apps = append(v.Apps, body)
		answer(w, body)
	case strings.HasPrefix(rest, "/access/apps/") && r.Method == http.MethodPut:
		for i, a := range v.Apps {
			if a["id"] == strings.TrimPrefix(rest, "/access/apps/") {
				body["id"], body["aud"] = a["id"], a["aud"]
				v.Apps[i] = body
				answer(w, body)
				return
			}
		}
		refuse(w, http.StatusNotFound, "no such application")
	case strings.HasPrefix(rest, "/access/apps/") && r.Method == http.MethodDelete:
		for i, a := range v.Apps {
			if id := strings.TrimPrefix(rest, "/access/apps/"); a["id"] == id {
				v.Apps = append(v.Apps[:i:i], v.Apps[i+1:]...)
				answer(w, map[string]any{"id": id})
				return
			}
		}
		refuse(w, http.StatusNotFound, "no such application")
	case rest == "/access/policies" && r.Method == http.MethodGet:
		if page := r.URL.Query().Get("page"); page != "" && page != "1" {
			answer(w, []any{})
			return
		}
		answer(w, v.Policies)
	case rest == "/access/users" && r.Method == http.MethodGet:
		if r.URL.Query().Get("page") != "1" {
			answer(w, []any{})
			return
		}
		answer(w, v.Users)
	case rest == "/access/organizations/revoke_user" && r.Method == http.MethodPost:
		email, _ := body["email"].(string)
		for _, u := range v.Users {
			if u["email"] == email {
				v.Out = append(v.Out, email)
				answer(w, true)
				return
			}
		}
		refuse(w, http.StatusNotFound, "no such user")
	case strings.HasPrefix(rest, "/access/policies/") && r.Method == http.MethodDelete:
		id := strings.TrimPrefix(rest, "/access/policies/")
		for _, a := range v.Apps {
			on, _ := a["policies"].([]any)
			for _, p := range on {
				if p.(map[string]any)["id"] == id {
					refuse(w, http.StatusConflict, "the policy is in use")
					return
				}
			}
		}
		for i, p := range v.Policies {
			if p["id"] == id {
				v.Policies = append(v.Policies[:i:i], v.Policies[i+1:]...)
				answer(w, map[string]any{"id": id})
				return
			}
		}
		refuse(w, http.StatusNotFound, "no such policy")
	case rest == "/access/policies" && r.Method == http.MethodPost:
		body["id"] = v.id()
		v.Policies = append(v.Policies, body)
		answer(w, body)
	case strings.HasPrefix(rest, "/access/policies/") && r.Method == http.MethodPut:
		for i, p := range v.Policies {
			if p["id"] == strings.TrimPrefix(rest, "/access/policies/") {
				if include, _ := body["include"].([]any); len(include) == 0 {
					refuse(w, http.StatusBadRequest, "a policy with nobody")
					return
				}
				body["id"] = p["id"]
				v.Policies[i] = body
				answer(w, body)
				return
			}
		}
		refuse(w, http.StatusNotFound, "no such policy")
	case rest == "/workers/scripts" && r.Method == http.MethodGet:
		list := []any{}
		for name, s := range v.Scripts {
			list = append(list, map[string]any{"id": name, "tags": s.Tags})
		}
		answer(w, list)
	case strings.HasPrefix(rest, "/workers/scripts/") && strings.HasSuffix(rest, "/settings") && r.Method == http.MethodGet:
		s := v.Scripts[strings.TrimSuffix(strings.TrimPrefix(rest, "/workers/scripts/"), "/settings")]
		if s == nil {
			refuse(w, http.StatusNotFound, "no such script")
			return
		}
		bindings := []any{}
		for name, text := range s.Bindings {
			bindings = append(bindings, map[string]any{"type": "plain_text", "name": name, "text": text})
		}
		answer(w, map[string]any{"bindings": bindings, "tags": s.Tags})
	case strings.HasSuffix(rest, "/subdomain") && r.Method == http.MethodPost:
		s := v.Scripts[strings.TrimSuffix(strings.TrimPrefix(rest, "/workers/scripts/"), "/subdomain")]
		if s == nil {
			refuse(w, http.StatusNotFound, "no such script")
			return
		}
		s.Subdomain, _ = body["enabled"].(bool)
		answer(w, body)
	case strings.HasPrefix(rest, "/workers/scripts/") && r.Method == http.MethodPut:
		v.upload(w, r, strings.TrimPrefix(rest, "/workers/scripts/"))
	case strings.HasPrefix(rest, "/workers/scripts/") && r.Method == http.MethodDelete:
		name := strings.TrimPrefix(rest, "/workers/scripts/")
		if v.Scripts[name] == nil {
			refuse(w, http.StatusNotFound, "no such script")
			return
		}
		delete(v.Scripts, name)
		// "This call has no response body on a successful delete."
		w.WriteHeader(http.StatusOK)
	case rest == "/workers/domains" && r.Method == http.MethodGet:
		list, asked := []any{}, r.URL.Query()
		for address, holder := range v.Domains {
			zone, _ := v.holds(address)
			if (asked.Has("service") && asked.Get("service") != holder) || (asked.Has("hostname") && asked.Get("hostname") != address) ||
				(asked.Has("zone_id") && asked.Get("zone_id") != zone) {
				continue
			}
			list = append(list, v.at(address, holder))
		}
		answer(w, list)
	case strings.HasPrefix(rest, "/workers/domains/at-") && r.Method == http.MethodDelete:
		address := strings.TrimPrefix(rest, "/workers/domains/at-")
		if _, held := v.Domains[address]; !held {
			refuse(w, http.StatusNotFound, "no such domain")
			return
		}
		delete(v.Domains, address)
		// The vendor answers with nothing at all (seen on 31 December 2026).
		w.WriteHeader(http.StatusNoContent)
	case rest == "/workers/domains" && r.Method == http.MethodPut:
		address, _ := body["hostname"].(string)
		service, _ := body["service"].(string)
		if holder, held := v.Domains[address]; held && holder != service {
			refuse(w, http.StatusConflict, "hostname already has a Worker")
			return
		}
		if zone, _ := v.holds(address); zone == "" || body["zone_id"] != zone || v.Scripts[service] == nil {
			refuse(w, http.StatusBadRequest, "not a zone and a script of this account")
			return
		}
		v.Domains[address] = service
		if v.OnAttach != nil {
			v.OnAttach()
		}
		answer(w, body)
	default:
		v.T.Errorf("the fake does not know %s %s", r.Method, path)
		w.WriteHeader(http.StatusNotImplemented)
	}
}

func (v *Vendor) upload(w http.ResponseWriter, r *http.Request, name string) {
	_, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || params["boundary"] == "" {
		refuse(w, http.StatusBadRequest, "not a form")
		return
	}
	s := &Script{Bindings: map[string]string{}, Subdomain: true}
	var metadata struct {
		Main     string   `json:"main_module"`
		Tags     []string `json:"tags"`
		Bindings []struct {
			Type, Name, Text string
		} `json:"bindings"`
	}
	form := multipart.NewReader(r.Body, params["boundary"])
	for {
		part, err := form.NextPart()
		if err != nil {
			break
		}
		raw, _ := io.ReadAll(part)
		switch {
		case part.FormName() == "metadata":
			if json.Unmarshal(raw, &metadata) != nil {
				refuse(w, http.StatusBadRequest, "metadata is not json")
				return
			}
		case part.Header.Get("Content-Type") == "application/javascript+module":
			if part.FormName() == metadata.Main || metadata.Main == "" {
				s.Module = string(raw)
			}
		}
	}
	if metadata.Main == "" || s.Module == "" {
		refuse(w, http.StatusBadRequest, "no main module")
		return
	}
	s.Tags = metadata.Tags
	for _, b := range metadata.Bindings {
		if b.Type == "plain_text" {
			s.Bindings[b.Name] = b.Text
		}
	}
	if old := v.Scripts[name]; old != nil {
		s.Subdomain = old.Subdomain
	}
	v.Scripts[name] = s
	answer(w, map[string]any{"id": name})
}

func tagsOf(body map[string]any) []string {
	list, _ := body["tags"].([]any)
	var out []string
	for _, t := range list {
		if s, ok := t.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, l := range list {
		if l == s {
			return true
		}
	}
	return false
}

// Wrote tells how many calls that were not readings there were.
func (v *Vendor) Wrote() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return len(v.Calls)
}

// See runs look with the fake held still.
func (v *Vendor) See(look func()) {
	v.mu.Lock()
	defer v.mu.Unlock()
	look()
}
