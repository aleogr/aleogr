package github

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"

	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/repository"
)

// What follows reads a repository at a point of its history and offers a
// change to it: a branch, one point of history with the files, and a pull
// request (docs/families.md, "Propose a change").

func repoBase(owner, name string) string {
	return "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name)
}

// mainLine tells the name of the main line of a repository.
func (g *GitHub) mainLine(ctx context.Context, token, owner, name string) (string, error) {
	var repo struct {
		Branch string `json:"default_branch"`
	}
	_, err := g.get(ctx, token, repoBase(owner, name), "", &repo)
	return repo.Branch, err
}

// head tells the newest point of a branch. No such branch, or a repository
// with nothing in it: empty.
func (g *GitHub) head(ctx context.Context, token, owner, name, branch string) (string, error) {
	var commit string
	status, err := g.get(ctx, token, repoBase(owner, name)+"/commits/heads/"+escapePath(branch), "application/vnd.github.sha", &commit)
	if status == http.StatusConflict || status == http.StatusNotFound || status == http.StatusUnprocessableEntity {
		return "", nil
	}
	return commit, err
}

// Tree reads every file of a repository at the newest point of a branch;
// with no branch, of its main line. No such branch, or nothing in the
// repository: nil.
func (g *GitHub) Tree(ctx context.Context, token, owner, name, branch string) (*repository.Tree, error) {
	if !plain(owner) || !plain(name) {
		return nil, &family.Error{Kind: family.NotFound}
	}
	if branch == "" {
		var err error
		if branch, err = g.mainLine(ctx, token, owner, name); err != nil {
			return nil, err
		}
	}
	commit, err := g.head(ctx, token, owner, name, branch)
	if err != nil || commit == "" {
		return nil, err
	}
	return g.treeAt(ctx, token, owner, name, commit)
}

func (g *GitHub) treeAt(ctx context.Context, token, owner, name, commit string) (*repository.Tree, error) {
	var answer struct {
		Tree []struct {
			Path string `json:"path"`
			Type string `json:"type"`
			ID   string `json:"sha"`
		} `json:"tree"`
		Truncated bool `json:"truncated"`
	}
	if _, err := g.get(ctx, token, repoBase(owner, name)+"/git/trees/"+url.PathEscape(commit)+"?recursive=1", "", &answer); err != nil {
		return nil, err
	}
	tree := &repository.Tree{Commit: commit, Files: map[string]string{}, Whole: !answer.Truncated}
	for _, entry := range answer.Tree {
		if entry.Type == "blob" {
			tree.Files[entry.Path] = entry.ID
		}
	}
	return tree, nil
}

// File reads one file at a point of the history. Not there: nil.
func (g *GitHub) File(ctx context.Context, token, owner, name, path, ref string) ([]byte, error) {
	if !plain(owner) || !plain(name) {
		return nil, &family.Error{Kind: family.NotFound}
	}
	var file struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
	}
	status, err := g.get(ctx, token, fileAt(owner, name, path, ref), "", &file)
	if status == http.StatusNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	content, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(file.Content, "\n", ""))
	if file.Encoding != "base64" || err != nil {
		return nil, &family.Error{Kind: family.Refused, Detail: "the vendor did not send the content of " + path}
	}
	return content, nil
}

// Branches names the branches that start with a prefix.
func (g *GitHub) Branches(ctx context.Context, token, owner, name, prefix string) ([]string, error) {
	if !plain(owner) || !plain(name) {
		return nil, &family.Error{Kind: family.NotFound}
	}
	var refs []struct {
		Ref string `json:"ref"`
	}
	status, err := g.get(ctx, token, repoBase(owner, name)+"/git/matching-refs/heads/"+escapePath(prefix)+"?per_page=100", "", &refs)
	if status == http.StatusNotFound || status == http.StatusConflict {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(refs))
	for _, r := range refs {
		out = append(out, strings.TrimPrefix(r.Ref, "refs/heads/"))
	}
	return out, nil
}

// Branch makes a branch from the newest point of the main line. One that
// is already there is left as it is.
func (g *GitHub) Branch(ctx context.Context, token, owner, name, branch string) error {
	if !plain(owner) || !plain(name) || branch == "" {
		return &family.Error{Kind: family.NotFound}
	}
	if has, err := g.head(ctx, token, owner, name, branch); err != nil || has != "" {
		return err
	}
	main, err := g.mainLine(ctx, token, owner, name)
	if err != nil {
		return err
	}
	from, err := g.head(ctx, token, owner, name, main)
	if err != nil {
		return err
	}
	if from == "" {
		return &family.Error{Kind: family.Refused, Detail: "the repository has nothing in it: there is no main line to branch from"}
	}
	_, err = g.call(ctx, token, http.MethodPost, repoBase(owner, name)+"/git/refs", "",
		map[string]any{"ref": "refs/heads/" + branch, "sha": from}, nil)
	return err
}

// Commit writes files to a branch as one point of history; with no branch,
// to the main line. A file already there with that content is left out,
// and with nothing to write no point is made: the call is safe to repeat.
func (g *GitHub) Commit(ctx context.Context, token, owner, name, branch, message string, files []repository.File) (repository.Written, error) {
	var done repository.Written
	if !plain(owner) || !plain(name) {
		return done, &family.Error{Kind: family.NotFound}
	}
	if branch == "" {
		var err error
		if branch, err = g.mainLine(ctx, token, owner, name); err != nil {
			return done, err
		}
	}
	parent, err := g.head(ctx, token, owner, name, branch)
	if err != nil {
		return done, err
	}
	if parent == "" {
		return done, &family.Error{Kind: family.NotFound, Detail: "there is no branch " + branch}
	}
	done.Commit = parent
	there, err := g.treeAt(ctx, token, owner, name, parent)
	if err != nil {
		return done, err
	}
	var entries []map[string]any
	for _, f := range files {
		if f.Gone {
			if _, has := there.Files[f.Path]; has {
				entries = append(entries, map[string]any{"path": f.Path, "mode": "100644", "type": "blob", "sha": nil})
				done.Paths = append(done.Paths, f.Path)
			}
			continue
		}
		if there.Files[f.Path] == repository.BlobID(f.Content) {
			continue
		}
		entries = append(entries, map[string]any{"path": f.Path, "mode": "100644", "type": "blob", "content": string(f.Content)})
		done.Paths = append(done.Paths, f.Path)
	}
	if len(entries) == 0 {
		return done, nil
	}
	base := repoBase(owner, name)
	var at struct {
		Tree struct {
			ID string `json:"sha"`
		} `json:"tree"`
	}
	if _, err := g.get(ctx, token, base+"/git/commits/"+url.PathEscape(parent), "", &at); err != nil {
		return repository.Written{Commit: parent}, err
	}
	var made struct {
		ID string `json:"sha"`
	}
	if _, err := g.call(ctx, token, http.MethodPost, base+"/git/trees", "", map[string]any{"base_tree": at.Tree.ID, "tree": entries}, &made); err != nil {
		return repository.Written{Commit: parent}, err
	}
	tree := made.ID
	if _, err := g.call(ctx, token, http.MethodPost, base+"/git/commits", "",
		map[string]any{"message": message, "tree": tree, "parents": []string{parent}}, &made); err != nil {
		return repository.Written{Commit: parent}, err
	}
	// Not forced: a branch that moved meanwhile refuses, and nothing of
	// anyone is written over.
	if _, err := g.call(ctx, token, http.MethodPatch, base+"/git/refs/heads/"+escapePath(branch), "",
		map[string]any{"sha": made.ID, "force": false}, nil); err != nil {
		return repository.Written{Commit: parent}, err
	}
	done.Commit = made.ID
	return done, nil
}

// Propose opens a pull request from a branch to the main line. One already
// open from that branch is answered as it is.
func (g *GitHub) Propose(ctx context.Context, token, owner, name string, p repository.Proposal) (repository.Proposed, error) {
	var none repository.Proposed
	if !plain(owner) || !plain(name) || p.Branch == "" {
		return none, &family.Error{Kind: family.NotFound}
	}
	base := repoBase(owner, name)
	type pull struct {
		Number int    `json:"number"`
		Link   string `json:"html_url"`
	}
	var open []pull
	if _, err := g.get(ctx, token, base+"/pulls?state=open&head="+url.QueryEscape(owner+":"+p.Branch), "", &open); err != nil {
		return none, err
	}
	if len(open) > 0 {
		return repository.Proposed{Number: open[0].Number, Link: open[0].Link}, nil
	}
	main, err := g.mainLine(ctx, token, owner, name)
	if err != nil {
		return none, err
	}
	var made pull
	if _, err := g.call(ctx, token, http.MethodPost, base+"/pulls", "",
		map[string]any{"title": p.Title, "head": p.Branch, "base": main, "body": p.Text}, &made); err != nil {
		return none, err
	}
	return repository.Proposed{Number: made.Number, Link: made.Link}, nil
}
