package gcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/aleogr/aleogr/api/internal/family"
)

// What an environment leaves in the box of the shared platform
// (docs/families.md, "Cloud family, removing and changing"): its database,
// the users of it and the line of the shared network.

// Left is how a removal the vendor does in its own time stands. Operation
// is the one to follow in the next call. Why is what the vendor said when
// the thing was still in use: it is asked again in the next call.
type Left struct {
	Ready     bool
	Operation string
	Why       string
}

// operation reads how something the vendor does in its own time ended.
// Empty why: it went well.
func (g *GCP) operation(ctx context.Context, access family.Access, at string) (over bool, why string, err error) {
	var said struct {
		Status string `json:"status"`
		Error  struct {
			Errors []struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"errors"`
		} `json:"error"`
	}
	if _, err := g.get(ctx, access.Token, at, &said); err != nil {
		return false, "", err
	}
	if said.Status != "DONE" {
		return false, "", nil
	}
	if len(said.Error.Errors) == 0 {
		return true, "", nil
	}
	first := said.Error.Errors[0]
	if why = first.Message; why == "" {
		why = first.Code
	}
	if why == "" {
		why = "it did not say why"
	}
	return true, why, nil
}

// inUse tells what the vendor said when it refused right away because the
// thing is still used.
func inUse(err error) (string, bool) {
	var said *family.Error
	if !errors.As(err, &said) {
		return "", false
	}
	low := strings.ToLower(said.Detail)
	for _, word := range []string{"in use", "inuse", "being used", "being accessed"} {
		if strings.Contains(low, word) {
			return said.Detail, true
		}
	}
	return "", false
}

// began asks for something the vendor does in its own time, and answers
// the name to follow it by. Empty, with no error: not now, asked again.
func (g *GCP) began(ctx context.Context, access family.Access, method, at string, body any, what string) (string, error) {
	var said struct {
		Name string `json:"name"`
	}
	if _, err := g.call(ctx, access.Token, method, at, body, &said); err != nil {
		return "", waiting(err)
	}
	if said.Name == "" {
		return "", &family.Error{Kind: family.Unavailable, Detail: "the vendor did not say how to follow " + what}
	}
	return said.Name, nil
}

func (g *GCP) sqlOperation(box, name string) string {
	return g.at(hostSQL) + "/v1/projects/" + url.PathEscape(box) + "/operations/" + url.PathEscape(name)
}

// CopyOf is a copy of one database to make now.
type CopyOf struct {
	Box, Instance, Database string
	Bucket, Object          string // where it goes; each copy has its own name
}

// Copied is how a copy stands. None: there is no such database to copy.
type Copied struct {
	Ready, None bool
	Operation   string // the one to follow in the next call
	Size        int64  // in bytes, once it is ready
}

// CopyNow copies one database, of an instance that is on, to the bucket.
// It is ready only when the vendor says it ended well and the file is in
// the bucket with something in it. asked is the operation a call before
// this one began.
func (g *GCP) CopyNow(ctx context.Context, access family.Access, c CopyOf, asked string) (Copied, error) {
	if asked == "" {
		_, err := g.get(ctx, access.Token, g.instance(c.Box, c.Instance)+"/databases/"+url.PathEscape(c.Database), nil)
		if missing(err) {
			return Copied{Ready: true, None: true}, nil
		}
		if err != nil {
			return Copied{}, err
		}
		operation, err := g.began(ctx, access, http.MethodPost, g.instance(c.Box, c.Instance)+"/export", map[string]any{
			"exportContext": map[string]any{"fileType": "SQL", "databases": []string{c.Database}, "uri": "gs://" + c.Bucket + "/" + c.Object}},
			"the copy of the database "+c.Database)
		return Copied{Operation: operation}, err
	}
	over, why, err := g.operation(ctx, access, g.sqlOperation(c.Box, asked))
	switch {
	case err != nil || !over:
		return Copied{Operation: asked}, err
	case why != "":
		return Copied{}, &family.Error{Kind: family.Unavailable, Detail: "the copy of the database " + c.Database + " failed, and the database was not erased: " + why}
	}
	raws, _, err := g.list(ctx, access.Token, g.at(hostStorage)+"/storage/v1/b/"+url.PathEscape(c.Bucket)+"/o", "items",
		"prefix", c.Object, "fields", "items(name,size),nextPageToken")
	if err != nil {
		return Copied{Operation: asked}, err
	}
	for _, raw := range raws {
		var one struct {
			Name string `json:"name"`
			Size string `json:"size"`
		}
		if json.Unmarshal(raw, &one) != nil || one.Name != c.Object {
			continue
		}
		if size, err := strconv.ParseInt(one.Size, 10, 64); err == nil && size > 0 {
			return Copied{Ready: true, Size: size}, nil
		}
	}
	return Copied{}, &family.Error{Kind: family.Unavailable, Detail: "the vendor says the copy of the database " + c.Database + " ended, and it is not in the bucket; the database was not erased"}
}

// RemoveDatabase removes a database, with what is in it, from an instance
// that is on. Who calls made the copy first (decision 74). The vendor
// keeps no mark on a database: it is known by its name.
func (g *GCP) RemoveDatabase(ctx context.Context, access family.Access, box, instance, name, asked string) (Left, error) {
	// Ours always have the project, the environment and the end of the box.
	if strings.Count(name, "_") < 2 {
		return Left{}, madeOutside("the database " + name)
	}
	if asked != "" {
		over, why, err := g.operation(ctx, access, g.sqlOperation(box, asked))
		if err != nil || !over {
			return Left{Operation: asked}, err
		}
		return Left{Why: why}, nil
	}
	at := g.instance(box, instance) + "/databases/" + url.PathEscape(name)
	if _, err := g.get(ctx, access.Token, at, nil); err != nil {
		if missing(err) {
			return Left{Ready: true}, nil
		}
		return Left{}, err
	}
	operation, err := g.began(ctx, access, http.MethodDelete, at, nil, "the removal of the database "+name)
	if why, used := inUse(err); used {
		return Left{Why: why}, nil
	}
	return Left{Operation: operation}, err
}

// DatabaseAccounts names, sorted, the accounts of one box that sign in to
// an instance, or that may: LeaveDatabase takes each one out.
func (g *GCP) DatabaseAccounts(ctx context.Context, access family.Access, box, instance, of string) ([]string, error) {
	end, found := "@"+of+".iam", []string{}
	var list struct {
		Items []struct {
			Name string `json:"name"`
			Type string `json:"type"`
		} `json:"items"`
	}
	if _, err := g.get(ctx, access.Token, g.instance(box, instance)+"/users", &list); err != nil {
		return nil, err
	}
	for _, u := range list.Items {
		if u.Type == "CLOUD_IAM_SERVICE_ACCOUNT" && strings.HasSuffix(u.Name, end) {
			found = append(found, u.Name+".gserviceaccount.com")
		}
	}
	var policy struct {
		Bindings []struct {
			Role    string   `json:"role"`
			Members []string `json:"members"`
		} `json:"bindings"`
	}
	if _, err := g.call(ctx, access.Token, http.MethodPost, g.at(hostProjects)+"/v3/projects/"+url.PathEscape(box)+":getIamPolicy", nil, &policy); err != nil {
		return nil, err
	}
	for _, b := range policy.Bindings {
		for _, m := range b.Members {
			account, is := strings.CutPrefix(m, "serviceAccount:")
			if is && b.Role == "roles/cloudsql.instanceUser" && strings.HasSuffix(account, end+".gserviceaccount.com") {
				found = append(found, account)
			}
		}
	}
	slices.Sort(found)
	return slices.Compact(found), nil
}

// LeaveNetwork undoes EnsureAttached: the box no longer uses the networks
// of the box that shares them, and what runs its programs may no longer
// plug them in. The box comes off first: taking the permission back while
// the vendor still holds addresses for the programs delays their release
// (docs/facts.md).
func (g *GCP) LeaveNetwork(ctx context.Context, access family.Access, a Attached, asked string) (Left, error) {
	if asked != "" {
		over, why, err := g.operation(ctx, access, g.compute(a.Host)+"/global/operations/"+url.PathEscape(asked))
		if err != nil || !over {
			return Left{Operation: asked}, err
		}
		return Left{Why: why}, nil
	}
	there, err := g.IsAttached(ctx, access, a.Host, a.Box)
	if err != nil {
		return Left{}, err
	}
	if there {
		operation, err := g.began(ctx, access, http.MethodPost, g.compute(a.Host)+"/disableXpnResource",
			map[string]any{"xpnResource": map[string]string{"id": a.Box, "type": "PROJECT"}}, "the way out of the shared network")
		if why, used := inUse(err); used {
			return Left{Why: why}, nil
		}
		return Left{Operation: operation}, err
	}
	place := g.compute(a.Host) + "/regions/" + url.PathEscape(a.Region) + "/subnetworks/" + url.PathEscape(a.Network)
	if err := g.ungrantAt(ctx, access.Token, http.MethodGet, place+"/getIamPolicy", place+"/setIamPolicy", "roles/compute.networkUser", runs(a.Number)); err != nil {
		return Left{}, waiting(err)
	}
	return Left{Ready: true}, nil
}

// RemoveReader undoes EnsureReader: what runs the programs of a box, by
// its number, no longer reads the registry of another.
func (g *GCP) RemoveReader(ctx context.Context, access family.Access, i Image, number string) error {
	return g.ungrant(ctx, access.Token, http.MethodGet, g.repository(i), "roles/artifactregistry.reader", runs(number))
}

// runs is the vendor's own agent that runs the programs of a box, as the
// vendor writes it where it says who may do what.
func runs(number string) string {
	return "serviceAccount:service-" + number + "@serverless-robot-prod.iam.gserviceaccount.com"
}
