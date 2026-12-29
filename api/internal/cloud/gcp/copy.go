package gcp

import (
	"context"
	_ "embed"
	"encoding/json"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/family"
)

// The nightly copy (decision 66, docs/facts.md): a workflow of the vendor
// goes through the databases of the shared instance and asks for one copy
// of each to the backup bucket; a schedule starts it every night.

const (
	hostWorkflows  = "workflows.googleapis.com"
	hostExecutions = "workflowexecutions.googleapis.com"
	copyRole       = "aleogrSharedCopy"
)

//go:embed copy.yaml
var copySource string

// Copy is the nightly copy of the databases of one instance.
type Copy struct {
	Box, Region string
	Name        string // of the account, the workflow and the schedule
	Instance    string
	Bucket      string
	When, Zone  string // five cron fields and a time zone
	Mark        string
	Labels      map[string]string
}

// CopyServices names the services of the vendor the nightly copy needs
// switched on in the box of the platform, beyond the platform's own.
func CopyServices() []string { return []string{hostExecutions, hostWorkflows} }

func (c Copy) source() string {
	return strings.NewReplacer("{{instance}}", c.Instance, "{{bucket}}", c.Bucket, "{{zone}}", c.Zone).Replace(copySource)
}

// EnsureCopy creates the account that copies, with the little it may do,
// lets the instance write to the bucket, and creates the workflow and the
// schedule that starts it. A workflow that is there with another text is
// changed to this one, and a schedule that tells another time, too.
func (g *GCP) EnsureCopy(ctx context.Context, access family.Access, c Copy) (bool, error) {
	project := "projects/" + c.Box
	email := c.Name + "@" + c.Box + ".iam.gserviceaccount.com"
	iam := g.at(hostIAM) + "/v1/" + project
	there, err := g.described(ctx, access.Token, iam+"/serviceAccounts/"+url.PathEscape(email), c.Mark, "the account "+email)
	if err != nil {
		return false, err
	}
	if !there {
		_, err := g.call(ctx, access.Token, http.MethodPost, iam+"/serviceAccounts", map[string]any{"accountId": c.Name,
			"serviceAccount": map[string]any{"displayName": "Copies the databases of the shared instance", "description": c.Mark}}, nil)
		return false, waiting(err)
	}
	role := project + "/roles/" + copyRole
	there, err = g.described(ctx, access.Token, g.at(hostIAM)+"/v1/"+role, c.Mark, "the role "+copyRole)
	if err != nil {
		return false, err
	}
	if !there {
		_, err := g.call(ctx, access.Token, http.MethodPost, iam+"/roles", map[string]any{"roleId": copyRole, "role": map[string]any{
			"title": "Copy the databases of the shared instance", "description": c.Mark, "stage": "GA",
			"includedPermissions": []string{"cloudsql.databases.list", "cloudsql.instances.export", "cloudsql.instances.get"}}}, nil)
		return false, waiting(err)
	}
	// The account may ask for the copies and start the workflow: nothing else.
	box := g.at(hostProjects) + "/v3/" + project
	for _, r := range []string{role, "roles/workflows.invoker"} {
		if err := g.grant(ctx, access.Token, http.MethodPost, box, r, "serviceAccount:"+email); err != nil {
			return false, justMade(err)
		}
	}
	// Who writes a copy is the instance itself, as its own account.
	var instance struct {
		Account string `json:"serviceAccountEmailAddress"`
	}
	if _, err := g.get(ctx, access.Token, g.instance(c.Box, c.Instance), &instance); err != nil {
		return false, err
	}
	if instance.Account == "" {
		return false, nil
	}
	if err := g.letWrite(ctx, access.Token, c.Bucket, "serviceAccount:"+instance.Account); err != nil {
		return false, err
	}

	flows := g.at(hostWorkflows) + "/v1/" + project + "/locations/" + url.PathEscape(c.Region) + "/workflows"
	var flow struct {
		State  string            `json:"state"`
		Source string            `json:"sourceContents"`
		Labels map[string]string `json:"labels"`
	}
	_, err = g.get(ctx, access.Token, flows+"/"+url.PathEscape(c.Name), &flow)
	switch {
	case missing(err):
		_, err = g.call(ctx, access.Token, http.MethodPost, flows+"?workflowId="+url.QueryEscape(c.Name), map[string]any{
			"description": c.Mark, "labels": c.Labels, "serviceAccount": email, "sourceContents": c.source()}, nil)
		return false, settling(justMade(err))
	case err != nil:
		return false, settling(err)
	case !cloud.Managed(flow.Labels):
		return false, madeOutside("the workflow " + c.Name)
	case flow.State != "ACTIVE":
		return false, nil
	case flow.Source != c.source():
		_, err = g.call(ctx, access.Token, http.MethodPatch, flows+"/"+url.PathEscape(c.Name)+"?updateMask=sourceContents",
			map[string]any{"sourceContents": c.source()}, nil)
		return false, waiting(err)
	}

	jobs := g.at(hostScheduler) + "/v1/" + project + "/locations/" + url.PathEscape(c.Region) + "/jobs"
	var said struct {
		About string `json:"description"`
		When  string `json:"schedule"`
		Zone  string `json:"timeZone"`
	}
	_, err = g.get(ctx, access.Token, jobs+"/"+url.PathEscape(c.Name), &said)
	switch {
	case missing(err):
		// The call the vendor makes is always to the vendor itself, whatever
		// stands in for it in a test. An empty body starts the workflow
		// with nothing said to it: "{}" in the vendor's own alphabet.
		start := "https://" + hostExecutions + "/v1/" + project + "/locations/" + c.Region + "/workflows/" + c.Name + "/executions"
		_, err = g.call(ctx, access.Token, http.MethodPost, jobs, map[string]any{
			"name": project + "/locations/" + c.Region + "/jobs/" + c.Name, "description": c.Mark,
			"schedule": c.When, "timeZone": c.Zone,
			"httpTarget": map[string]any{"uri": start, "httpMethod": "POST", "body": "e30=",
				"headers":    map[string]string{"Content-Type": "application/json"},
				"oauthToken": map[string]string{"serviceAccountEmail": email, "scope": startScope}}}, nil)
		return false, justMade(err)
	case err != nil:
		return false, err
	case !strings.HasPrefix(said.About, c.Mark):
		return false, madeOutside("the schedule " + c.Name)
	case said.When != c.When || said.Zone != c.Zone:
		_, err = g.call(ctx, access.Token, http.MethodPatch, jobs+"/"+url.PathEscape(c.Name)+"?updateMask=schedule,timeZone",
			map[string]any{"schedule": c.When, "timeZone": c.Zone}, nil)
		return false, waiting(err)
	}
	return true, nil
}

// letWrite lets member create objects in the bucket, and nothing else
// there. The service of buckets spells the two calls its own way: the
// rules are read and written whole, at the same address.
func (g *GCP) letWrite(ctx context.Context, token, bucket, member string) error {
	const role = "roles/storage.objectCreator"
	at := g.at(hostStorage) + "/storage/v1/b/" + url.PathEscape(bucket) + "/iam"
	var policy map[string]any
	if _, err := g.get(ctx, token, at, &policy); err != nil {
		return err
	}
	if policy == nil {
		policy = map[string]any{}
	}
	bindings, _ := policy["bindings"].([]any)
	for _, b := range bindings {
		line, _ := b.(map[string]any)
		if line["role"] != role || line["condition"] != nil {
			continue
		}
		members, _ := line["members"].([]any)
		for _, m := range members {
			if m == member {
				return nil
			}
		}
	}
	policy["bindings"] = append(bindings, map[string]any{"role": role, "members": []any{member}})
	_, err := g.call(ctx, token, http.MethodPut, at, policy, nil)
	return err
}

// copies adds, to the backup bucket of the platform, the newest copy of
// each database that is in it: the copies sit at <database>/<when>.sql.gz.
// The bucket is asked, and not the workflow, because the access that reads
// is refused how a run of a workflow ended (seen live, docs/facts.md).
func (g *GCP) copies(read func(context.Context, string, string) ([]cloud.Resource, []string, error)) func(context.Context, string, string) ([]cloud.Resource, []string, error) {
	return func(ctx context.Context, token, box string) ([]cloud.Resource, []string, error) {
		all, regions, err := read(ctx, token, box)
		for i, r := range all {
			if !cloud.Managed(r.Labels) || !strings.HasSuffix(r.Name, "-backups") {
				continue
			}
			raws, _, failed := g.list(ctx, token, g.at(hostStorage)+"/storage/v1/b/"+url.PathEscape(r.Name)+"/o", "items",
				"fields", "items(name,timeCreated,size),nextPageToken")
			if failed != nil {
				if family.KindOf(failed) == family.Expired {
					return nil, nil, failed
				}
				all[i].Fields["copiesUnread"] = string(family.KindOf(failed))
				continue
			}
			newest := map[string]map[string]any{}
			for _, raw := range raws {
				var o struct {
					Name string `json:"name"`
					At   string `json:"timeCreated"`
					Size string `json:"size"`
				}
				if json.Unmarshal(raw, &o) != nil {
					continue
				}
				database, _, in := strings.Cut(o.Name, "/")
				// The vendor writes the time the same way each time, so the
				// later one is also the greater one.
				if !in || database == "" || (newest[database] != nil && newest[database]["at"].(string) >= o.At) {
					continue
				}
				newest[database] = map[string]any{"database": database, "at": o.At, "size": o.Size}
			}
			found := []any{}
			for _, c := range newest {
				found = append(found, c)
			}
			sort.Slice(found, func(a, b int) bool {
				return found[a].(map[string]any)["database"].(string) < found[b].(map[string]any)["database"].(string)
			})
			all[i].Fields["copies"] = found
		}
		return all, regions, err
	}
}
