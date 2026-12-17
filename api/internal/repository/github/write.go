package github

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/repository"
)

// What follows writes. It is called only by a step of a task, with the
// access of the app that can write (docs/families.md, "The writing part").

// Repository reads one repository. Not there, or not seen by the access:
// nil.
func (g *GitHub) Repository(ctx context.Context, token, owner, name string) (*repository.Repository, error) {
	if !plain(owner) || !plain(name) {
		return nil, &family.Error{Kind: family.NotFound}
	}
	var raw json.RawMessage
	status, err := g.get(ctx, token, "/repos/"+url.PathEscape(owner)+"/"+url.PathEscape(name), "", &raw)
	if status == http.StatusNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	r, err := g.repository(raw)
	if err != nil {
		return nil, err
	}
	// The vendor follows a repository that was renamed: that one is another.
	if !strings.EqualFold(r.Owner, owner) || !strings.EqualFold(r.Name, name) {
		return nil, nil
	}
	return &r, nil
}

// Create makes a repository with nothing in it, in the account the access
// is of. It answers what the vendor said it made; the caller reads it
// again. Topics are left out: the vendor asks for "Administration" to set
// them, which the app does not have.
func (g *GitHub) Create(ctx context.Context, token string, n repository.New) (repository.Repository, error) {
	if !plain(n.Owner) || !plain(n.Name) {
		return repository.Repository{}, &family.Error{Kind: family.Refused, Detail: "not a name of a repository"}
	}
	account, err := g.Account(ctx, token)
	if err != nil {
		return repository.Repository{}, err
	}
	if !strings.EqualFold(account, n.Owner) {
		return repository.Repository{}, &family.Error{Kind: family.Refused,
			Detail: "the console creates a repository only in the account that lent the access (" + account + "), not in " + n.Owner}
	}
	body := map[string]any{
		"name": n.Name, "description": n.Description, "private": n.Private, "auto_init": false,
		"has_issues": n.Issues, "has_wiki": n.Wiki, "has_projects": n.Projects,
		"allow_squash_merge": n.Merge == "squash", "allow_merge_commit": n.Merge == "mergeCommit",
		"allow_rebase_merge": n.Merge == "rebase", "delete_branch_on_merge": n.DeleteBranchOnMerge,
	}
	var raw json.RawMessage
	if _, err := g.call(ctx, token, http.MethodPost, "/user/repos", "", body, &raw); err != nil {
		return repository.Repository{}, err
	}
	return g.repository(raw)
}

// WriteFirst writes the first files of a repository to its main line, one
// point of history per file, in the order given. The first file is the one
// that makes the repository the console's: on a repository that already
// has history, the call goes on only when that file is there as asked.
// A file already there as asked is left; one there with something else
// stops the call with "made outside", and nothing more is written.
func (g *GitHub) WriteFirst(ctx context.Context, token, owner, name string, files []repository.File) (repository.Written, error) {
	var done repository.Written
	if !plain(owner) || !plain(name) || len(files) == 0 {
		return done, &family.Error{Kind: family.NotFound}
	}
	base := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name)
	var repo struct {
		Branch string `json:"default_branch"`
	}
	if _, err := g.get(ctx, token, base, "", &repo); err != nil {
		return done, err
	}
	head := func() (string, bool, error) {
		var commit string
		status, err := g.get(ctx, token, base+"/commits/heads/"+escapePath(repo.Branch), "application/vnd.github.sha", &commit)
		if status == http.StatusConflict || status == http.StatusNotFound {
			return "", false, nil
		}
		return commit, err == nil, err
	}
	_, history, err := head()
	if err != nil {
		return done, err
	}
	for i, f := range files {
		if history {
			var there struct {
				Content  string `json:"content"`
				Encoding string `json:"encoding"`
			}
			status, err := g.get(ctx, token, fileAt(owner, name, f.Path, ""), "", &there)
			switch {
			case status == http.StatusNotFound && i == 0:
				return done, &family.Error{Kind: family.MadeOutside,
					Detail: "the repository already has history and no " + f.Path + "; the first files are written only to a repository with nothing in it"}
			case status == http.StatusNotFound:
			case err != nil:
				return done, err
			default:
				content, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(there.Content, "\n", ""))
				if there.Encoding != "base64" || err != nil || !bytes.Equal(content, f.Content) {
					return done, &family.Error{Kind: family.MadeOutside, Detail: f.Path + " is already there with something else in it"}
				}
				continue
			}
		}
		body := map[string]any{"message": f.Message, "content": base64.StdEncoding.EncodeToString(f.Content)}
		if _, err := g.call(ctx, token, http.MethodPut, fileAt(owner, name, f.Path, ""), "", body, nil); err != nil {
			return done, err
		}
		done.Paths = append(done.Paths, f.Path)
		history = true
	}
	commit, _, err := head()
	done.Commit = commit
	return done, err
}
