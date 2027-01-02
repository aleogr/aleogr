package githubtest

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

// What follows is the part of the vendor that keeps branches, points of
// history and pull requests.

// Pull is a pull request as the vendor keeps it.
type Pull struct {
	Number            int
	Title, Head, Base string
	Body              string
}

type pending struct {
	base    string // the tree it starts from
	files   map[string]string
	gone    []string
	tree    string
	message string
	parent  string
}

func blob(content string) string {
	h := sha1.New()
	h.Write([]byte("blob " + strconv.Itoa(len(content)) + "\x00" + content))
	return hex.EncodeToString(h.Sum(nil))
}

// files returns the files of a branch; nil when there is no such branch.
func (v *Vendor) files(full, branch string) map[string]string {
	if branch == "main" {
		if v.Empty[full] {
			return nil
		}
		out := map[string]string{}
		for path, content := range v.Written[full] {
			out[path] = content
		}
		if content, has := v.Files[full]; has {
			out[".aleogr/project.json"] = content
		}
		return out
	}
	return v.Branches[full][branch]
}

// headOf tells the newest point of a branch.
func (v *Vendor) headOf(full, branch string) string {
	if h := v.Heads[full][branch]; h != "" {
		return h
	}
	if branch == "main" {
		return "c0ffee"
	}
	return ""
}

// at finds the files of a point of history or of a branch.
func (v *Vendor) at(full, ref string) map[string]string {
	if ref == "" || ref == "main" || ref == v.headOf(full, "main") {
		return v.files(full, "main")
	}
	for branch := range v.Branches[full] {
		if ref == branch || ref == v.headOf(full, branch) {
			return v.files(full, branch)
		}
	}
	return nil
}

func (v *Vendor) setHead(full, branch, commit string) {
	if v.Heads[full] == nil {
		v.Heads[full] = map[string]string{}
	}
	v.Heads[full][branch] = commit
}

// SetBranch puts a branch in a repository, with these files.
func (v *Vendor) SetBranch(full, branch string, files map[string]string) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.branch(full, branch, files)
}

func (v *Vendor) branch(full, branch string, files map[string]string) {
	if v.Branches[full] == nil {
		v.Branches[full] = map[string]map[string]string{}
	}
	v.Branches[full][branch] = files
	v.setHead(full, branch, "head-of-"+branch)
}

// both does the same to this vendor and to the other app of the account.
func (v *Vendor) both(do func(*Vendor)) {
	do(v)
	if m := v.Mirror; m != nil {
		m.mu.Lock()
		do(m)
		m.mu.Unlock()
	}
}

// gitRead answers the readings of branches, trees and pull requests.
func (v *Vendor) gitRead(w http.ResponseWriter, r *http.Request, full, rest string) bool {
	switch {
	case strings.HasPrefix(rest, "commits/heads/"):
		head := v.headOf(full, strings.TrimPrefix(rest, "commits/heads/"))
		if head == "" {
			w.WriteHeader(http.StatusUnprocessableEntity)
			w.Write([]byte(`{"message":"No commit found for SHA"}`))
			return true
		}
		w.Write([]byte(head))
	case strings.HasPrefix(rest, "git/trees/"):
		files := v.at(full, strings.TrimPrefix(rest, "git/trees/"))
		if files == nil {
			w.WriteHeader(http.StatusNotFound)
			return true
		}
		if r.URL.Query().Get("recursive") == "" {
			v.T.Errorf("the tree was not asked whole")
		}
		list := []any{}
		dirs := map[string]bool{}
		paths := make([]string, 0, len(files))
		for path := range files {
			paths = append(paths, path)
		}
		sort.Strings(paths)
		for _, path := range paths {
			for i, c := range path {
				if c == '/' && !dirs[path[:i]] {
					dirs[path[:i]] = true
					list = append(list, map[string]any{"path": path[:i], "type": "tree", "sha": "a-folder"})
				}
			}
			list = append(list, map[string]any{"path": path, "type": "blob", "mode": "100644", "sha": blob(files[path])})
		}
		json.NewEncoder(w).Encode(map[string]any{"sha": "the-tree", "tree": list, "truncated": false})
	case strings.HasPrefix(rest, "git/commits/"):
		json.NewEncoder(w).Encode(map[string]any{"sha": strings.TrimPrefix(rest, "git/commits/"),
			"tree": map[string]any{"sha": "tree-of-" + strings.TrimPrefix(rest, "git/commits/")}})
	case strings.HasPrefix(rest, "git/matching-refs/heads/"):
		prefix := strings.TrimPrefix(rest, "git/matching-refs/heads/")
		list := []any{}
		var names []string
		for branch := range v.Branches[full] {
			if strings.HasPrefix(branch, prefix) {
				names = append(names, branch)
			}
		}
		sort.Strings(names)
		for _, branch := range names {
			list = append(list, map[string]any{"ref": "refs/heads/" + branch})
		}
		json.NewEncoder(w).Encode(list)
	case rest == "pulls":
		if v.Permissions["pull_requests"] == nil {
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`{"message":"Resource not accessible by integration"}`))
			return true
		}
		list := []any{}
		owner, _, _ := strings.Cut(full, "/")
		for _, p := range v.Pulls[full] {
			if head := r.URL.Query().Get("head"); head == "" || head == owner+":"+p.Head {
				list = append(list, map[string]any{"number": p.Number, "html_url": "https://github.example/" + full + "/pull/" + strconv.Itoa(p.Number)})
			}
		}
		json.NewEncoder(w).Encode(list)
	case strings.HasPrefix(rest, "contents/") && r.URL.Query().Get("ref") != "" && v.at(full, r.URL.Query().Get("ref")) != nil &&
		rest != "contents/.aleogr/project.json":
		content, has := v.at(full, r.URL.Query().Get("ref"))[strings.TrimPrefix(rest, "contents/")]
		if !has {
			w.WriteHeader(http.StatusNotFound)
			w.Write([]byte(`{"message":"Not Found"}`))
			return true
		}
		json.NewEncoder(w).Encode(map[string]any{"type": "file", "encoding": "base64", "sha": blob(content),
			"content": base64.StdEncoding.EncodeToString([]byte(content))})
	default:
		return false
	}
	return true
}

// gitChange answers the calls that make a branch, a point of history and
// a pull request.
func (v *Vendor) gitChange(w http.ResponseWriter, r *http.Request, parts []string, body map[string]any) bool {
	if len(parts) < 4 || parts[0] != "repos" {
		return false
	}
	full, rest := parts[1]+"/"+parts[2], strings.Join(parts[3:], "/")
	if !v.known(full) {
		w.WriteHeader(http.StatusNotFound)
		return true
	}
	text := func(key string) string { s, _ := body[key].(string); return s }
	v.next++
	id := strconv.Itoa(v.next)
	switch {
	case r.Method == http.MethodPost && rest == "git/refs":
		branch := strings.TrimPrefix(text("ref"), "refs/heads/")
		if text("sha") != v.headOf(full, "main") || branch == text("ref") {
			w.WriteHeader(http.StatusUnprocessableEntity)
			w.Write([]byte(`{"message":"Object does not exist"}`))
			return true
		}
		if v.headOf(full, branch) != "" {
			w.WriteHeader(http.StatusUnprocessableEntity)
			w.Write([]byte(`{"message":"Reference already exists"}`))
			return true
		}
		v.both(func(x *Vendor) { x.branch(full, branch, x.files(full, "main")) })
		w.WriteHeader(http.StatusCreated)
		w.Write([]byte(`{}`))
	case r.Method == http.MethodPost && rest == "git/trees":
		p := &pending{base: text("base_tree"), files: map[string]string{}}
		entries, _ := body["tree"].([]any)
		for _, e := range entries {
			entry, _ := e.(map[string]any)
			path, _ := entry["path"].(string)
			content, ok := entry["content"].(string)
			if sha, said := entry["sha"]; said && sha == nil && path != "" && !ok {
				// Nothing in its place: the file is taken out.
				p.gone = append(p.gone, path)
				continue
			}
			if path == "" || !ok || entry["mode"] != "100644" || entry["type"] != "blob" {
				w.WriteHeader(http.StatusUnprocessableEntity)
				return true
			}
			p.files[path] = content
		}
		v.pending["tree-"+id] = p
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]any{"sha": "tree-" + id})
	case r.Method == http.MethodPost && rest == "git/commits":
		p := v.pending[text("tree")]
		parents, _ := body["parents"].([]any)
		if p == nil || len(parents) != 1 || text("message") == "" || p.base != "tree-of-"+parents[0].(string) {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return true
		}
		p.message, p.parent = text("message"), parents[0].(string)
		v.pending["commit-"+id] = p
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]any{"sha": "commit-" + id})
	case r.Method == http.MethodPatch && strings.HasPrefix(rest, "git/refs/heads/"):
		branch := strings.TrimPrefix(rest, "git/refs/heads/")
		p := v.pending[text("sha")]
		if p == nil || p.parent != v.headOf(full, branch) || body["force"] != false {
			w.WriteHeader(http.StatusUnprocessableEntity)
			w.Write([]byte(`{"message":"Update is not a fast forward"}`))
			return true
		}
		if v.NoWorkflows {
			for path := range p.files {
				if strings.HasPrefix(path, ".github/workflows/") {
					w.WriteHeader(http.StatusForbidden)
					return true
				}
			}
		}
		commit := text("sha")
		v.both(func(x *Vendor) {
			if branch == "main" {
				paths := make([]string, 0, len(p.files))
				for path := range p.files {
					paths = append(paths, path)
				}
				sort.Strings(paths)
				for _, path := range paths {
					x.put(full, path, p.files[path], p.message)
				}
				x.Commits[full] = x.Commits[full][:len(x.Commits[full])-len(paths)+1]
				for _, path := range p.gone {
					delete(x.Written[full], path)
				}
			} else {
				files := map[string]string{}
				for path, content := range x.Branches[full][branch] {
					files[path] = content
				}
				for path, content := range p.files {
					files[path] = content
				}
				for _, path := range p.gone {
					delete(files, path)
				}
				x.Branches[full][branch] = files
			}
			x.setHead(full, branch, commit)
		})
		w.Write([]byte(`{}`))
	case r.Method == http.MethodPost && rest == "pulls":
		if v.headOf(full, text("head")) == "" || text("base") != "main" || text("title") == "" {
			w.WriteHeader(http.StatusUnprocessableEntity)
			return true
		}
		for _, p := range v.Pulls[full] {
			if p.Head == text("head") {
				w.WriteHeader(http.StatusUnprocessableEntity)
				w.Write([]byte(`{"message":"Validation Failed","errors":[{"message":"A pull request already exists"}]}`))
				return true
			}
		}
		pull := Pull{Number: len(v.Pulls[full]) + 12, Title: text("title"), Head: text("head"), Base: text("base"), Body: text("body")}
		v.Pulls[full] = append(v.Pulls[full], pull)
		w.WriteHeader(http.StatusCreated)
		json.NewEncoder(w).Encode(map[string]any{"number": pull.Number, "html_url": "https://github.example/" + full + "/pull/" + strconv.Itoa(pull.Number)})
	default:
		return false
	}
	return true
}
