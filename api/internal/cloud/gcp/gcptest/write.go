package gcptest

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// The writing side of the fake. It is off unless CanWrite is set: a test
// that only reads still fails on any call that is not a reading.
//
// What was made is kept in Things, by the path it is read at. Slow is how
// many readings a new thing stays "being made" for.

// one matches the paths that name one thing: read before it is made, they
// answer "not found" (or "refused", for a box), not an empty list.
var one = []*regexp.Regexp{
	regexp.MustCompile(`^/cloudresourcemanager\.googleapis\.com/v3/projects/[^/:]+$`),
	regexp.MustCompile(`^/compute\.googleapis\.com/compute/v1/projects/[^/]+/global/(networks|addresses)/[^/]+$`),
	regexp.MustCompile(`^/compute\.googleapis\.com/compute/v1/projects/[^/]+/regions/[^/]+/subnetworks/[^/]+$`),
	regexp.MustCompile(`^/sqladmin\.googleapis\.com/v1/projects/[^/]+/instances/[^/]+$`),
	regexp.MustCompile(`^/sqladmin\.googleapis\.com/v1/projects/[^/]+/instances/[^/]+/databases/[^/]+$`),
	regexp.MustCompile(`^/iam\.googleapis\.com/v1/projects/[^/]+/(serviceAccounts|roles)/[^/]+$`),
	regexp.MustCompile(`^/iam\.googleapis\.com/v1/projects/[^/]+/locations/global/workloadIdentityPools/[^/:]+(/providers/[^/:]+)?$`),
	regexp.MustCompile(`^/cloudscheduler\.googleapis\.com/v1/projects/[^/]+/locations/[^/]+/jobs/[^/]+$`),
	regexp.MustCompile(`^/storage\.googleapis\.com/storage/v1/b/[^/]+$`),
	regexp.MustCompile(`^/workflows\.googleapis\.com/v1/projects/[^/]+/locations/[^/]+/workflows/[^/]+$`),
	regexp.MustCompile(`^/artifactregistry\.googleapis\.com/v1/projects/[^/]+/locations/[^/]+/repositories/[^/]+$`),
	regexp.MustCompile(`^/run\.googleapis\.com/v2/projects/[^/]+/locations/[^/]+/(services|jobs)/[^/]+$`),
}

func isOne(path string) bool {
	for _, re := range one {
		if re.MatchString(path) {
			return true
		}
	}
	return false
}

// Made tells whether something was made at path.
func (v *Vendor) Made(path string) map[string]any {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.Things[path]
}

// Forget takes away what was made at the paths gone names, as if it had
// never been made.
func (v *Vendor) Forget(gone func(path string) bool) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for at := range v.Things {
		if gone(at) {
			delete(v.Things, at)
		}
	}
}

// Put places a thing as if it had always been there.
func (v *Vendor) Put(path string, thing map[string]any) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.Things[path] = thing
}

// lists names, for the paths that list a kind, the key the vendor puts the
// list under.
var lists = []struct {
	re  *regexp.Regexp
	key string
}{
	{regexp.MustCompile(`^/sqladmin\.googleapis\.com/v1/projects/[^/]+/instances$`), "items"},
	{regexp.MustCompile(`^/sqladmin\.googleapis\.com/v1/projects/[^/]+/instances/[^/]+/users$`), "items"},
	{regexp.MustCompile(`^/sqladmin\.googleapis\.com/v1/projects/[^/]+/instances/[^/]+/databases$`), "items"},
	{regexp.MustCompile(`^/compute\.googleapis\.com/compute/v1/projects/[^/]+/global/networks$`), "items"},
	{regexp.MustCompile(`^/storage\.googleapis\.com/storage/v1/b$`), "items"},
	{regexp.MustCompile(`^/cloudscheduler\.googleapis\.com/v1/projects/[^/]+/locations/[^/]+/jobs$`), "jobs"},
	{regexp.MustCompile(`^/artifactregistry\.googleapis\.com/v1/projects/[^/]+/locations/[^/]+/repositories$`), "repositories"},
	{regexp.MustCompile(`^/run\.googleapis\.com/v2/projects/[^/]+/locations/[^/]+/services$`), "services"},
	{regexp.MustCompile(`^/run\.googleapis\.com/v2/projects/[^/]+/locations/[^/]+/jobs$`), "jobs"},
}

// listed answers a list out of what was made. It says whether it answered.
func (v *Vendor) listed(w http.ResponseWriter, path, box string) bool {
	if _, set := v.Data[path]; set {
		return false
	}
	if strings.HasSuffix(path, "/users") && strings.HasPrefix(path, "/sqladmin.") {
		// Turned on a moment ago: said to be on, and not answering yet.
		settings, _ := v.Things[strings.TrimSuffix(path, "/users")]["settings"].(map[string]any)
		if waking := settings["activationPolicy"] == "ALWAYS" && v.Busy["waking"] > 0; waking || settings["activationPolicy"] == "NEVER" {
			if waking {
				v.Busy["waking"]--
			}
			refuse(w, http.StatusBadRequest, "Invalid request: Invalid request since instance is not running.", "")
			return true
		}
	}
	var found []any
	add := func(prefix string) {
		for at, thing := range v.Things {
			if strings.HasPrefix(at, prefix) && !strings.Contains(at[len(prefix):], "/") && !strings.Contains(at[len(prefix):], ":") {
				found = append(found, thing)
			}
		}
	}
	if path == "/cloudresourcemanager.googleapis.com/v3/projects:search" {
		if add("/cloudresourcemanager.googleapis.com/v3/projects/"); len(found) == 0 {
			return false
		}
		for i, one := range found {
			box := one.(map[string]any)
			at := "/cloudresourcemanager.googleapis.com/v3/projects/" + fmt.Sprint(box["projectId"])
			if v.late[at] > 0 {
				v.late[at]--
				before := maps.Clone(box)
				before["state"] = "ACTIVE"
				found[i] = before
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"projects": found})
		return true
	}
	// The folders right under a place, and the boxes right inside one.
	for _, kind := range []string{"folders", "projects"} {
		all := "/cloudresourcemanager.googleapis.com/v3/" + kind
		if parent, ok := strings.CutPrefix(path, all+"?parent="); ok {
			for at, thing := range v.Things {
				if strings.HasPrefix(at, all+"/") && !strings.Contains(at[len(all)+1:], "/") && thing["parent"] == parent {
					found = append(found, thing)
				}
			}
			json.NewEncoder(w).Encode(map[string]any{kind: found})
			return true
		}
	}
	// Buckets hang from the vendor, and are listed by the box they are of.
	if all := "/storage.googleapis.com/storage/v1/b"; path == all {
		for at, thing := range v.Things {
			name, is := strings.CutPrefix(at, all+"/")
			if of := v.bucketOf[name]; is && !strings.ContainsAny(name, "/:") && (of == "" || of == box) {
				found = append(found, thing)
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"items": found})
		return true
	}
	for _, l := range lists {
		if l.re.MatchString(path) && !strings.Contains(path, "/locations/-/") {
			add(path + "/")
			json.NewEncoder(w).Encode(map[string]any{l.key: found})
			return true
		}
	}
	return false
}

// remove answers a call that takes something away. A program goes on being
// shown for Slow readings, with when it was removed; a user that owns
// something in a database stays, and the operation says why.
func (v *Vendor) remove(w http.ResponseWriter, r *http.Request, path string) {
	at := path
	if strings.HasSuffix(path, "/users") {
		at += "/" + r.URL.Query().Get("name")
	}
	thing, there := v.Things[at]
	switch {
	case !there:
		refuse(w, http.StatusNotFound, "not found", "")
	case strings.HasPrefix(path, "/run."):
		thing["deleteTime"], v.leaving[at] = "2026-12-31T00:00:00Z", v.Slow
		if v.Slow == 0 {
			delete(v.Things, at)
		}
		json.NewEncoder(w).Encode(map[string]any{"name": "operations/9", "done": false})
	case strings.HasSuffix(path, "/users"):
		done := map[string]any{"name": "op-user", "status": "DONE"}
		if v.Owns[r.URL.Query().Get("name")] {
			done["error"] = map[string]any{"errors": []any{map[string]any{"code": "UNKNOWN", "message": "some objects depend on it"}}}
		} else {
			delete(v.Things, at)
		}
		v.Things[path[:strings.Index(path, "/instances/")]+"/operations/op-user"] = done
		json.NewEncoder(w).Encode(map[string]any{"name": "op-user", "status": "PENDING"})
	case strings.Contains(path, "/databases/") && strings.HasPrefix(path, "/sqladmin."):
		// The vendor takes the call, and the operation says when it did not go.
		done := map[string]any{"name": "op-database", "status": "DONE"}
		if v.Busy["database"] > 0 {
			v.Busy["database"]--
			done["error"] = map[string]any{"errors": []any{map[string]any{"code": "ERROR", "message": "database is being accessed by other users"}}}
		} else {
			delete(v.Things, at)
		}
		v.Things[path[:strings.Index(path, "/instances/")]+"/operations/op-database"] = done
		json.NewEncoder(w).Encode(map[string]any{"name": "op-database", "status": "PENDING"})
	case strings.HasPrefix(path, "/cloudresourcemanager."):
		// A box or a folder is marked, and goes on being shown for 30 days. A
		// folder goes only when nothing active is in it.
		for _, inside := range v.Things {
			if inside["parent"] == thing["name"] && inside["state"] == "ACTIVE" {
				refuse(w, http.StatusBadRequest, "the folder is not empty", "FAILED_PRECONDITION")
				return
			}
		}
		thing["state"], v.late[at] = "DELETE_REQUESTED", v.Late
		json.NewEncoder(w).Encode(map[string]any{"name": "operations/10", "done": false})
	case strings.HasPrefix(path, "/cloudscheduler."), strings.Contains(path, "/serviceAccounts/"):
		delete(v.Things, at)
		w.Write([]byte("{}"))
	default:
		v.T.Errorf("the fake does not know how to remove %s", path)
		w.WriteHeader(http.StatusNotImplemented)
	}
}

// readThing answers the reading of one thing. It says whether it answered.
func (v *Vendor) readThing(w http.ResponseWriter, path, box string) bool {
	if left, going := v.leaving[path]; going {
		if left == 0 {
			delete(v.Things, path)
			delete(v.leaving, path)
		} else {
			v.leaving[path]--
		}
	}
	if v.listed(w, path, box) {
		return true
	}
	thing, there := v.Things[path]
	if at, ok := strings.CutSuffix(path, ":getIamPolicy"); ok {
		policy, there := v.Things[at+":policy"]
		if !there {
			policy = map[string]any{"etag": "e0"}
		}
		json.NewEncoder(w).Encode(policy)
		return true
	}
	// The services of networks spell the two calls with a slash.
	if at, ok := strings.CutSuffix(path, "/getIamPolicy"); ok {
		policy, there := v.Things[at+":policy"]
		if !there {
			policy = map[string]any{"etag": "e0"}
		}
		json.NewEncoder(w).Encode(policy)
		return true
	}
	if strings.HasSuffix(path, "/getXpnResources") && !there {
		json.NewEncoder(w).Encode(map[string]any{"kind": "compute#projectsGetXpnResources"})
		return true
	}
	if strings.HasSuffix(path, "/billingInfo") && !there {
		json.NewEncoder(w).Encode(map[string]any{})
		return true
	}
	if m := regexp.MustCompile(`^/serviceusage\.googleapis\.com/v1/projects/([^/]+)/services/([^/:]+)$`).FindStringSubmatch(path); m != nil {
		state := "DISABLED"
		if v.Enabled[m[1]+" "+m[2]] {
			state = "ENABLED"
		}
		json.NewEncoder(w).Encode(map[string]any{"state": state})
		return true
	}
	if m := regexp.MustCompile(`^/compute\.googleapis\.com/compute/v1/projects/([^/]+)$`).FindStringSubmatch(path); m != nil {
		status := "UNSPECIFIED_XPN_PROJECT_STATUS"
		if v.Hosts[m[1]] {
			status = "HOST"
		}
		json.NewEncoder(w).Encode(map[string]any{"name": m[1], "xpnProjectStatus": status})
		return true
	}
	if !isOne(path) {
		if there {
			json.NewEncoder(w).Encode(thing)
		}
		return there
	}
	if !there || v.pending[path] > 0 {
		if there && strings.Contains(path, "/instances/") {
			v.pending[path]--
			being := map[string]any{}
			for k, val := range thing {
				being[k] = val
			}
			being["state"] = "PENDING_CREATE"
			json.NewEncoder(w).Encode(being)
			return true
		}
		if there {
			v.pending[path]--
		}
		status := http.StatusNotFound
		if strings.HasPrefix(path, "/cloudresourcemanager.") {
			status = http.StatusForbidden
		}
		refuse(w, status, "not found, or not yours", "")
		return true
	}
	json.NewEncoder(w).Encode(thing)
	return true
}

// write answers a call that changes something.
func (v *Vendor) write(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	var body map[string]any
	raw, _ := io.ReadAll(r.Body)
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &body); err != nil {
			refuse(w, http.StatusBadRequest, "not JSON", "")
			return
		}
	}
	v.Writes = append(v.Writes, r.Method+" "+path)
	if status, there := v.Refuse[r.Method+" "+path]; there {
		refuse(w, status, "the vendor says no", "")
		return
	}
	make := func(at string, thing map[string]any) {
		if _, there := v.Things[at]; there {
			refuse(w, http.StatusConflict, "already exists", "")
			return
		}
		v.Things[at], v.pending[at] = thing, v.Slow
		json.NewEncoder(w).Encode(map[string]any{"name": "operations/1", "done": false})
	}
	name := func(key string) string { s, _ := body[key].(string); return s }
	switch {
	case r.Method == http.MethodDelete:
		v.remove(w, r, path)
	case strings.HasSuffix(path, ":testIamPermissions"):
		granted := []string{}
		asked, _ := toStrings(body["permissions"])
		for _, p := range asked {
			if (v.NoShare && strings.HasPrefix(p, "compute.")) || (v.NoFolders && strings.Contains(p, ".folders.")) {
				continue
			}
			granted = append(granted, p)
		}
		json.NewEncoder(w).Encode(map[string]any{"permissions": granted})
	case path == "/cloudresourcemanager.googleapis.com/v3/projects":
		v.next++
		body["name"], body["state"] = "projects/"+strconv.Itoa(700000+v.next), "ACTIVE"
		make(path+"/"+name("projectId"), body)
	case path == "/cloudresourcemanager.googleapis.com/v3/folders":
		v.next++
		id := strconv.Itoa(800000 + v.next)
		body["name"], body["state"] = "folders/"+id, "ACTIVE"
		make(path+"/"+id, body)
	case strings.HasSuffix(path, "/repositories") && strings.HasPrefix(path, "/artifactregistry."),
		(strings.HasSuffix(path, "/services") || strings.HasSuffix(path, "/jobs")) && strings.HasPrefix(path, "/run."):
		id := r.URL.Query().Get("repositoryId") + r.URL.Query().Get("serviceId") + r.URL.Query().Get("jobId")
		body["name"] = strings.SplitN(path, "/", 4)[3] + "/" + id
		body["terminalCondition"] = map[string]any{"state": "CONDITION_SUCCEEDED"}
		if strings.HasPrefix(path, "/run.") && strings.HasSuffix(path, "/services") {
			body["uri"] = "https://" + id + "-700000.example.run.app"
		}
		make(path+"/"+id, body)
	case strings.HasSuffix(path, "/workloadIdentityPools"), strings.HasSuffix(path, "/providers") && strings.Contains(path, "/workloadIdentityPools/"):
		id := r.URL.Query().Get("workloadIdentityPoolId") + r.URL.Query().Get("workloadIdentityPoolProviderId")
		// The vendor names a pool by the number of the box, not by its name.
		body["name"] = "projects/700000/" + strings.SplitN(path, "/", 6)[5] + "/" + id
		body["state"] = "ACTIVE"
		make(path+"/"+id, body)
	case strings.HasSuffix(path, "/billingInfo") && r.Method == http.MethodPut:
		body["billingEnabled"] = true
		v.Things[path] = body
		json.NewEncoder(w).Encode(body)
	case strings.HasSuffix(path, "/services:batchEnable"):
		box := strings.Split(path, "/")[4]
		ids, _ := toStrings(body["serviceIds"])
		for _, id := range ids {
			v.Enabled[box+" "+id] = true
		}
		json.NewEncoder(w).Encode(map[string]any{"name": "operations/2"})
	case strings.HasSuffix(path, "/enableXpnHost"):
		if v.NoShare {
			refuse(w, http.StatusForbidden, "Required 'compute.organizations.enableXpnHost' permission", "")
			return
		}
		v.Hosts[strings.Split(path, "/")[5]] = true
		json.NewEncoder(w).Encode(map[string]any{"name": "operation-3"})
	case strings.HasSuffix(path, "/enableXpnResource"):
		if v.NoShare {
			refuse(w, http.StatusForbidden, "Required 'compute.organizations.enableXpnResource' permission", "")
			return
		}
		at := strings.TrimSuffix(path, "/enableXpnResource") + "/getXpnResources"
		using, _ := v.Things[at]["resources"].([]any)
		v.Things[at] = map[string]any{"resources": append(using, body["xpnResource"])}
		json.NewEncoder(w).Encode(map[string]any{"name": "operation-6"})
	case strings.HasSuffix(path, "/disableXpnResource"):
		asked, _ := body["xpnResource"].(map[string]any)
		box, _ := asked["id"].(string)
		at := strings.TrimSuffix(path, "/disableXpnResource")
		done := map[string]any{"name": "operation-11", "status": "DONE"}
		if v.Busy["network"] > 0 {
			v.Busy["network"]--
			done["error"] = map[string]any{"errors": []any{map[string]any{"code": "RESOURCE_IN_USE_BY_ANOTHER_RESOURCE", "message": "the network is in use by " + box}}}
		} else {
			left := []any{}
			using, _ := v.Things[at+"/getXpnResources"]["resources"].([]any)
			for _, one := range using {
				if one.(map[string]any)["id"] != box {
					left = append(left, one)
				}
			}
			v.Things[at+"/getXpnResources"] = map[string]any{"resources": left}
		}
		v.Things[at+"/global/operations/operation-11"] = done
		json.NewEncoder(w).Encode(map[string]any{"name": "operation-11", "status": "RUNNING"})
	case strings.HasSuffix(path, "/export") && strings.HasPrefix(path, "/sqladmin."):
		instance := strings.TrimSuffix(path, "/export")
		settings, _ := v.Things[instance]["settings"].(map[string]any)
		said, _ := body["exportContext"].(map[string]any)
		databases, _ := toStrings(said["databases"])
		uri, _ := said["uri"].(string)
		bucket, object, _ := strings.Cut(strings.TrimPrefix(uri, "gs://"), "/")
		if settings["activationPolicy"] != "ALWAYS" || said["fileType"] != "SQL" || len(databases) != 1 || v.Things[instance+"/databases/"+databases[0]] == nil || object == "" {
			refuse(w, http.StatusBadRequest, "not a copy of one database of an instance that is on", "")
			return
		}
		v.next++
		op := "op-export-" + strconv.Itoa(v.next)
		done := map[string]any{"name": op, "status": "DONE"}
		if v.Busy["copy"] > 0 {
			v.Busy["copy"]--
			done["error"] = map[string]any{"errors": []any{map[string]any{"code": "ERROR", "message": "the bucket said no"}}}
		} else {
			at := "/storage.googleapis.com/storage/v1/b/" + bucket + "/o"
			items, _ := v.Things[at]["items"].([]any)
			v.Things[at] = map[string]any{"items": append(items, map[string]any{"name": object, "size": "2048", "timeCreated": "2026-01-01T00:00:00Z"})}
		}
		v.Things[instance[:strings.Index(instance, "/instances/")]+"/operations/"+op] = done
		json.NewEncoder(w).Encode(map[string]any{"name": op, "status": "PENDING"})
	case strings.HasSuffix(path, "/setIamPolicy"):
		policy, _ := body["policy"].(map[string]any)
		v.Things[strings.TrimSuffix(path, "/setIamPolicy")+":policy"] = policy
		json.NewEncoder(w).Encode(policy)
	case (strings.HasSuffix(path, "/databases") || strings.HasSuffix(path, "/users")) && strings.HasPrefix(path, "/sqladmin."):
		// Made only in an instance that is on.
		instance := v.Things[path[:strings.LastIndex(path, "/")]]
		settings, _ := instance["settings"].(map[string]any)
		if instance == nil || settings["activationPolicy"] == "NEVER" {
			refuse(w, http.StatusBadRequest, "the instance is not running", "")
			return
		}
		make(path+"/"+name("name"), body)
	case strings.HasPrefix(path, "/run.") && r.Method == http.MethodPatch:
		thing, there := v.Things[path]
		if !there {
			refuse(w, http.StatusNotFound, "no such program", "")
			return
		}
		for k, val := range body {
			thing[k] = val
		}
		json.NewEncoder(w).Encode(map[string]any{"name": "operations/7", "done": false})
	case strings.HasSuffix(path, "/global/networks"), strings.HasSuffix(path, "/subnetworks"), strings.HasSuffix(path, "/global/addresses"),
		strings.HasSuffix(path, "/jobs") && strings.HasPrefix(path, "/cloudscheduler."):
		short := name("name")
		if i := strings.LastIndex(short, "/"); i >= 0 {
			short = short[i+1:]
		}
		make(path+"/"+short, body)
	case strings.HasSuffix(path, "/connections") && strings.HasPrefix(path, "/servicenetworking."):
		v.Things[path+"?network="+name("network")] = map[string]any{"connections": []any{body}}
		json.NewEncoder(w).Encode(map[string]any{"name": "operations/4"})
	case strings.HasSuffix(path, "/instances") && r.Method == http.MethodPost:
		body["state"] = "RUNNABLE"
		body["ipAddresses"] = []any{map[string]any{"type": "PRIVATE", "ipAddress": "10.9.0.3"}}
		body["serviceAccountEmailAddress"] = "p700000-abcdef@gcp-sa-cloud-sql.iam.gserviceaccount.com"
		make(path+"/"+name("name"), body)
	case strings.Contains(path, "/providers/") && r.Method == http.MethodPatch:
		// Only what the mask names is changed.
		thing, there := v.Things[path]
		oidc, _ := thing["oidc"].(map[string]any)
		asked, _ := body["oidc"].(map[string]any)
		if !there || r.URL.Query().Get("updateMask") != "oidc.allowedAudiences" || asked["allowedAudiences"] == nil {
			refuse(w, http.StatusBadRequest, "not a provider and a mask of it", "")
			return
		}
		oidc["allowedAudiences"] = asked["allowedAudiences"]
		json.NewEncoder(w).Encode(map[string]any{"name": "operations/8", "done": false})
	case strings.HasPrefix(path, "/cloudscheduler.") && r.Method == http.MethodPatch:
		thing, there := v.Things[path]
		if !there {
			refuse(w, http.StatusNotFound, "no such schedule", "")
			return
		}
		for k, val := range body {
			thing[k] = val
		}
		json.NewEncoder(w).Encode(thing)
	case strings.Contains(path, "/instances/") && r.Method == http.MethodPatch:
		thing, there := v.Things[path]
		if !there {
			refuse(w, http.StatusNotFound, "no such instance", "")
			return
		}
		settings, _ := thing["settings"].(map[string]any)
		asked, _ := body["settings"].(map[string]any)
		for k, val := range asked {
			settings[k] = val
		}
		json.NewEncoder(w).Encode(map[string]any{"name": "operation-5"})
	case strings.HasSuffix(path, "/serviceAccounts"):
		account, _ := body["serviceAccount"].(map[string]any)
		box := strings.Split(path, "/")[4]
		make(path+"/"+name("accountId")+"@"+box+".iam.gserviceaccount.com", account)
	case strings.HasSuffix(path, "/roles"):
		role, _ := body["role"].(map[string]any)
		make(path+"/"+name("roleId"), role)
	case strings.HasSuffix(path, ":getIamPolicy"):
		policy, there := v.Things[strings.TrimSuffix(path, ":getIamPolicy")+":policy"]
		if !there {
			policy = map[string]any{"etag": "e0", "bindings": []any{}}
		}
		json.NewEncoder(w).Encode(policy)
	case strings.HasSuffix(path, ":setIamPolicy"):
		policy, _ := body["policy"].(map[string]any)
		v.Things[strings.TrimSuffix(path, ":setIamPolicy")+":policy"] = policy
		json.NewEncoder(w).Encode(policy)
	case strings.HasSuffix(path, "/workflows") && strings.HasPrefix(path, "/workflows."):
		body["state"] = "ACTIVE"
		make(path+"/"+r.URL.Query().Get("workflowId"), body)
	case strings.HasPrefix(path, "/workflows.") && r.Method == http.MethodPatch:
		thing, there := v.Things[path]
		if !there {
			refuse(w, http.StatusNotFound, "no such workflow", "")
			return
		}
		for k, val := range body {
			thing[k] = val
		}
		json.NewEncoder(w).Encode(map[string]any{"name": "operations/8", "done": false})
	case strings.HasPrefix(path, "/storage.") && strings.HasSuffix(path, "/iam") && r.Method == http.MethodPut:
		v.Things[path] = body
		json.NewEncoder(w).Encode(body)
	case path == "/storage.googleapis.com/storage/v1/b":
		if name("name") != "" {
			v.bucketOf[name("name")] = r.URL.Query().Get("project")
		}
		make(path+"/"+name("name"), body)
	case strings.HasSuffix(path, "/budgets"):
		if r.Header.Get("X-Goog-User-Project") == "" {
			refuse(w, http.StatusForbidden, "this API requires a quota project", "")
			return
		}
		list, _ := v.Things[path]["budgets"].([]any)
		v.Things[path] = map[string]any{"budgets": append(list, body)}
		json.NewEncoder(w).Encode(body)
	default:
		v.T.Errorf("the fake does not know %s %s", r.Method, path)
		w.WriteHeader(http.StatusNotImplemented)
	}
}

func toStrings(v any) ([]string, bool) {
	list, ok := v.([]any)
	out := []string{}
	for _, item := range list {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out, ok
}
