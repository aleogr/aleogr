package gcp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/family"
)

// What one component leaves behind (docs/families.md, "Cloud family,
// removing and changing"). Each call removes only what carries the marks it
// was asked with, answers ready only when the vendor no longer shows it,
// and takes what is already gone as done.

// RemoveProgram removes a service or a job, with all its versions. A run
// in progress of a job is ended by the vendor.
func (g *GCP) RemoveProgram(ctx context.Context, access family.Access, p Program, job bool) (bool, error) {
	kind, what := "services", "the service "
	if job {
		kind, what = "jobs", "the job "
	}
	at := g.at(hostRun) + "/v2/projects/" + url.PathEscape(p.Box) + "/locations/" + url.PathEscape(p.Region) + "/" + kind + "/" + url.PathEscape(p.Name)
	var said struct {
		Labels  map[string]string `json:"labels"`
		Deleted string            `json:"deleteTime"`
	}
	_, err := g.get(ctx, access.Token, at, &said)
	switch {
	case missing(err):
		return true, nil
	case err != nil:
		return false, err
	}
	for key, value := range p.Labels {
		if said.Labels[key] != value {
			return false, madeOutside(what + p.Name)
		}
	}
	if !cloud.Managed(said.Labels) {
		return false, madeOutside(what + p.Name)
	}
	if said.Deleted != "" {
		return false, nil
	}
	return false, g.gone(ctx, access, at)
}

// RemoveSchedule removes the schedule that starts a job.
func (g *GCP) RemoveSchedule(ctx context.Context, access family.Access, p Program) (bool, error) {
	at := g.at(hostScheduler) + "/v1/projects/" + url.PathEscape(p.Box) + "/locations/" + url.PathEscape(p.Region) + "/jobs/" + url.PathEscape(p.Name)
	there, err := g.described(ctx, access.Token, at, cloud.Mark(p.Labels), "the schedule "+p.Name)
	if err != nil || !there {
		return err == nil, err
	}
	return false, g.gone(ctx, access, at)
}

// RemoveIdentity removes the account a program runs as, and with it what
// others were let do with it. One made later with the same name is another
// account, and gets nothing of what this one had.
func (g *GCP) RemoveIdentity(ctx context.Context, access family.Access, p Program) (bool, error) {
	email := p.Name + "@" + p.Box + ".iam.gserviceaccount.com"
	at := g.at(hostIAM) + "/v1/projects/" + url.PathEscape(p.Box) + "/serviceAccounts/" + url.PathEscape(email)
	there, err := g.described(ctx, access.Token, at, cloud.Mark(p.Labels), "the account "+email)
	if err != nil || !there {
		return err == nil, err
	}
	return false, g.gone(ctx, access, at)
}

// gone asks the vendor to remove what is at an address. It is over only
// when it is read as gone, by who calls.
func (g *GCP) gone(ctx context.Context, access family.Access, at string) error {
	_, err := g.call(ctx, access.Token, http.MethodDelete, at, nil, nil)
	if missing(err) {
		return nil
	}
	return waiting(err)
}

// LeaveDatabase takes back what EnsureDatabaseUser gave: the account may no
// longer sign in to the instance, and its user there is removed. The vendor
// does not remove a user that owns something in a database: that one stays,
// and nobody signs in with it. It stays also when the instance is off,
// which is not turned on for this. asked is the operation a call before
// this one began, as it was answered then.
func (g *GCP) LeaveDatabase(ctx context.Context, access family.Access, box, instance, account, asked string) (ready bool, operation string, err error) {
	if err := g.ungrant(ctx, access.Token, http.MethodPost, g.at(hostProjects)+"/v3/projects/"+url.PathEscape(box),
		"roles/cloudsql.instanceUser", "serviceAccount:"+account); err != nil {
		return false, asked, waiting(err)
	}
	if asked != "" {
		var said struct {
			Status string `json:"status"`
		}
		_, err := g.get(ctx, access.Token, g.at(hostSQL)+"/v1/projects/"+url.PathEscape(box)+"/operations/"+url.PathEscape(asked), &said)
		// Over, whichever way: gone, or kept by what it owns.
		return err == nil && said.Status == "DONE", asked, err
	}
	_, stopped, state, err := g.InstanceAddress(ctx, access, box, instance)
	switch {
	case missing(err), err == nil && stopped:
		return true, "", nil
	case err != nil || state != "RUNNABLE":
		return false, "", err
	}
	user := databaseUser(account)
	var list struct {
		Items []struct {
			Name string `json:"name"`
			Type string `json:"type"`
		} `json:"items"`
	}
	all := g.instance(box, instance) + "/users"
	if _, err := g.get(ctx, access.Token, all, &list); err != nil {
		return false, "", err
	}
	there := false
	for _, u := range list.Items {
		if u.Name == user && u.Type != "CLOUD_IAM_SERVICE_ACCOUNT" {
			return false, "", madeOutside("the database user " + user)
		}
		there = there || u.Name == user
	}
	if !there {
		return true, "", nil
	}
	var began struct {
		Name string `json:"name"`
	}
	_, err = g.call(ctx, access.Token, http.MethodDelete, all+"?name="+url.QueryEscape(user), nil, &began)
	switch {
	case missing(err):
		return true, "", nil
	case err != nil:
		return false, "", waiting(err)
	case began.Name == "":
		return false, "", &family.Error{Kind: family.Unavailable, Detail: "the vendor did not say how to follow the removal of the database user " + user}
	}
	return false, began.Name, nil
}

// ungrant takes one line off who may do what on one thing: read, take off,
// write back. What else is there stays; a line that is not there is not
// written.
func (g *GCP) ungrant(ctx context.Context, token, read, on, role, member string) error {
	return g.ungrantAt(ctx, token, read, on+":getIamPolicy", on+":setIamPolicy", role, member)
}

// ungrantAt is ungrant for the services of the vendor that spell the two
// calls their own way.
func (g *GCP) ungrantAt(ctx context.Context, token, read, get, set, role, member string) error {
	var policy map[string]any
	if _, err := g.call(ctx, token, read, get, nil, &policy); err != nil {
		return err
	}
	bindings, _ := policy["bindings"].([]any)
	kept, changed := []any{}, false
	for _, b := range bindings {
		line, _ := b.(map[string]any)
		members, _ := line["members"].([]any)
		if line["role"] != role || line["condition"] != nil {
			kept = append(kept, b)
			continue
		}
		stay := []any{}
		for _, m := range members {
			if m == member {
				changed = true
				continue
			}
			stay = append(stay, m)
		}
		if len(stay) > 0 {
			line["members"] = stay
			kept = append(kept, line)
		}
	}
	if !changed {
		return nil
	}
	policy["bindings"] = kept
	_, err := g.call(ctx, token, http.MethodPost, set, map[string]any{"policy": policy}, nil)
	return err
}

// RemoveBox marks a box for removal, with everything in it. The vendor
// keeps it for 30 days, in which it can be brought back there. labels say
// whose it is: a box that does not carry every one of them is not touched.
// It is ready when the vendor says the box is marked.
func (g *GCP) RemoveBox(ctx context.Context, access family.Access, box string, labels map[string]string) (bool, error) {
	if !plain(box) || !cloud.Managed(labels) || labels[cloud.LabelProject] == "" || labels[cloud.LabelEnvironment] == "" {
		return false, &family.Error{Kind: family.Refused, Detail: "not a box and whose it is"}
	}
	at := g.at(hostProjects) + "/v3/projects/" + url.PathEscape(box)
	var said struct {
		State  string            `json:"state"`
		Labels map[string]string `json:"labels"`
	}
	_, err := g.get(ctx, access.Token, at, &said)
	switch {
	case missing(err):
		return true, nil
	case err != nil:
		return false, err
	}
	for key, value := range labels {
		if said.Labels[key] != value {
			return false, madeOutside("the box " + box)
		}
	}
	switch said.State {
	case "DELETE_REQUESTED":
		return true, nil
	case "ACTIVE":
		return false, g.gone(ctx, access, at)
	}
	return false, &family.Error{Kind: family.Unavailable, Detail: "the vendor says the box " + box + " is " + said.State}
}

// RemoveFolder removes the folder of a project once nothing active is in
// it. kept: it stays, because it is not the folder of the project, or
// something else is inside. The vendor keeps no mark on a folder: it is
// known by its name, by sitting right under the organization and by having
// held the box that was removed, which who calls knows.
func (g *GCP) RemoveFolder(ctx context.Context, access family.Access, folder, project string) (kept bool, err error) {
	id, is := strings.CutPrefix(folder, "folders/")
	if !is || !plain(id) {
		return true, nil
	}
	at := g.at(hostProjects) + "/v3/folders/" + url.PathEscape(id)
	var said struct {
		Display string `json:"displayName"`
		Parent  string `json:"parent"`
		State   string `json:"state"`
	}
	_, err = g.get(ctx, access.Token, at, &said)
	switch {
	case missing(err):
		return false, nil
	case err != nil:
		return false, err
	case said.Display != project || !strings.HasPrefix(said.Parent, "organizations/"):
		return true, nil
	case said.State != "ACTIVE":
		return false, nil
	}
	for _, kind := range []string{"projects", "folders"} {
		inside, _, err := g.list(ctx, access.Token, g.at(hostProjects)+"/v3/"+kind, kind, "parent", folder)
		if err != nil {
			return false, err
		}
		for _, raw := range inside {
			var one struct {
				State string `json:"state"`
			}
			if json.Unmarshal(raw, &one) != nil || one.State != "DELETE_REQUESTED" {
				return true, nil
			}
		}
	}
	return false, g.gone(ctx, access, at)
}
