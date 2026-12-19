// Package github is the representative of GitHub in the repository family.
// The access is borrowed through a GitHub App, and the vendor itself limits
// what it may do to the permissions of that app: the first app only reads,
// the second one writes (decision 59, docs/facts.md). What writes is in
// write.go.
package github

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/repository"
)

const (
	apiVersion = "2026-03-10"
	perPage    = 100
	maxBody    = 4 << 20
	// How many repositories are asked about at the same time.
	together = 8
)

// Config is how the console presents itself to GitHub. It comes from the
// service configuration, never from the repository.
type Config struct {
	ClientID     string // of the GitHub App
	ClientSecret string
	RedirectURL  string // the public address of the connection's callback

	WebURL string           // empty: https://github.com
	APIURL string           // empty: https://api.github.com
	HTTP   *http.Client     // nil: a client with a short timeout
	Now    func() time.Time // nil: time.Now
}

// GitHub answers the contract of the repository family.
type GitHub struct {
	cfg Config
}

// New returns the representative for cfg.
func New(cfg Config) *GitHub {
	if cfg.WebURL == "" {
		cfg.WebURL = "https://github.com"
	}
	if cfg.APIURL == "" {
		cfg.APIURL = "https://api.github.com"
	}
	if cfg.HTTP == nil {
		cfg.HTTP = &http.Client{Timeout: 15 * time.Second}
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	return &GitHub{cfg: cfg}
}

// Configured tells whether every needed value was given.
func (g *GitHub) Configured() bool {
	return g.cfg.ClientID != "" && g.cfg.ClientSecret != "" && g.cfg.RedirectURL != ""
}

// AuthorizeURL is where the operator authorizes the console. challenge is
// the PKCE challenge of the attempt.
func (g *GitHub) AuthorizeURL(state, challenge string) string {
	return g.cfg.WebURL + "/login/oauth/authorize?" + url.Values{
		"client_id":             {g.cfg.ClientID},
		"redirect_uri":          {g.cfg.RedirectURL},
		"state":                 {state},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
	}.Encode()
}

// Exchange turns the code the vendor sent back into a borrowed access.
func (g *GitHub) Exchange(ctx context.Context, code, verifier string) (family.Access, error) {
	return g.token(ctx, url.Values{"code": {code}, "code_verifier": {verifier}, "redirect_uri": {g.cfg.RedirectURL}})
}

// Renew exchanges a renewal for a new access and a new renewal. A renewal
// works once.
func (g *GitHub) Renew(ctx context.Context, renewal string) (family.Access, error) {
	return g.token(ctx, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {renewal}})
}

func (g *GitHub) token(ctx context.Context, form url.Values) (family.Access, error) {
	form.Set("client_id", g.cfg.ClientID)
	form.Set("client_secret", g.cfg.ClientSecret)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.cfg.WebURL+"/login/oauth/access_token", strings.NewReader(form.Encode()))
	if err != nil {
		return family.Access{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	now := g.cfg.Now()
	res, err := g.cfg.HTTP.Do(req)
	if err != nil {
		return family.Access{}, unavailable(err)
	}
	defer res.Body.Close()
	var answer struct {
		Token       string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
		Renewal     string `json:"refresh_token"`
		RenewalIn   int64  `json:"refresh_token_expires_in"`
		Error       string `json:"error"`
		Description string `json:"error_description"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, maxBody)).Decode(&answer); err != nil {
		return family.Access{}, &family.Error{Kind: family.Unavailable, Detail: "the token answer could not be read (status " + strconv.Itoa(res.StatusCode) + ")"}
	}
	switch {
	case answer.Error == "bad_refresh_token":
		return family.Access{}, &family.Error{Kind: family.Expired, Detail: answer.Error}
	case answer.Error != "":
		return family.Access{}, &family.Error{Kind: family.Refused, Detail: answer.Error}
	case answer.Token == "":
		return family.Access{}, &family.Error{Kind: family.Unavailable, Detail: "the token answer brought no token"}
	}
	access := family.Access{Token: answer.Token, Renewal: answer.Renewal}
	if answer.ExpiresIn > 0 {
		access.TokenEnds = now.Add(time.Duration(answer.ExpiresIn) * time.Second)
	}
	if answer.RenewalIn > 0 {
		access.RenewalEnds = now.Add(time.Duration(answer.RenewalIn) * time.Second)
	}
	return access, nil
}

// Revoke takes a borrowed access back at the vendor. It changes nothing
// else there: the app stays installed.
func (g *GitHub) Revoke(ctx context.Context, token string) error {
	body, _ := json.Marshal(map[string]string{"access_token": token})
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete,
		g.cfg.APIURL+"/applications/"+url.PathEscape(g.cfg.ClientID)+"/token", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.SetBasicAuth(g.cfg.ClientID, g.cfg.ClientSecret)
	g.headers(req, "application/vnd.github+json")
	res, err := g.cfg.HTTP.Do(req)
	if err != nil {
		return unavailable(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		return &family.Error{Kind: family.Refused, Detail: "the vendor answered " + strconv.Itoa(res.StatusCode) + " to taking the access back"}
	}
	return nil
}

// Account tells whose access it is: the login at the vendor.
func (g *GitHub) Account(ctx context.Context, token string) (string, error) {
	var user struct {
		Login string `json:"login"`
	}
	_, err := g.get(ctx, token, "/user", "", &user)
	return user.Login, err
}

type installation struct {
	ID      int64 `json:"id"`
	Account struct {
		Login string `json:"login"`
		Slug  string `json:"slug"` // an enterprise has no login
	} `json:"account"`
	AppSlug     string            `json:"app_slug"`
	Selection   string            `json:"repository_selection"`
	Permissions map[string]string `json:"permissions"`
}

func (g *GitHub) installations(ctx context.Context, token string) ([]installation, error) {
	var all []installation
	for page := 1; ; page++ {
		var answer struct {
			Total         int            `json:"total_count"`
			Installations []installation `json:"installations"`
		}
		if _, err := g.get(ctx, token, "/user/installations?per_page="+strconv.Itoa(perPage)+"&page="+strconv.Itoa(page), "", &answer); err != nil {
			return nil, err
		}
		all = append(all, answer.Installations...)
		if len(answer.Installations) == 0 || len(all) >= answer.Total {
			return all, nil
		}
	}
}

// Reach tells what the access sees and may do, as the vendor says it now.
func (g *GitHub) Reach(ctx context.Context, access family.Access) (family.Reach, error) {
	token := access.Token
	list, err := g.installations(ctx, token)
	if err != nil {
		return family.Reach{}, err
	}
	reach := family.Reach{Accounts: []string{}, Can: []string{},
		Sees: "Nothing yet: the app is not installed on any account the operator can reach."}
	can := map[string]bool{}
	for _, in := range list {
		name := in.Account.Login
		if name == "" {
			name = in.Account.Slug
		}
		reach.Accounts = append(reach.Accounts, name)
		for what, level := range in.Permissions {
			can[what+": "+level] = true
		}
		reach.Manage = g.cfg.WebURL + "/apps/" + url.PathEscape(in.AppSlug) + "/installations/new"
	}
	for c := range can {
		reach.Can = append(reach.Can, c)
	}
	sort.Strings(reach.Can)
	if len(list) > 0 {
		reach.Sees = "Only the repositories the app is installed on. Any other repository does not show here."
	}
	return reach, nil
}

// Repositories lists every repository the access sees, and whether each has
// a project file.
func (g *GitHub) Repositories(ctx context.Context, token string) ([]repository.Repository, error) {
	list, err := g.installations(ctx, token)
	if err != nil {
		return nil, err
	}
	var all []repository.Repository
	seen := map[string]bool{}
	for _, in := range list {
		got := 0
		for page := 1; ; page++ {
			var answer struct {
				Total        int               `json:"total_count"`
				Repositories []json.RawMessage `json:"repositories"`
			}
			path := "/user/installations/" + strconv.FormatInt(in.ID, 10) + "/repositories?per_page=" + strconv.Itoa(perPage) + "&page=" + strconv.Itoa(page)
			if _, err := g.get(ctx, token, path, "", &answer); err != nil {
				return nil, err
			}
			for _, raw := range answer.Repositories {
				r, err := g.repository(raw)
				if err != nil {
					return nil, err
				}
				if !seen[r.ID] {
					seen[r.ID] = true
					all = append(all, r)
				}
			}
			got += len(answer.Repositories)
			if len(answer.Repositories) == 0 || got >= answer.Total {
				break
			}
		}
	}

	// Managed means: it has a project file. Asked for every repository, a
	// few at a time.
	var (
		wait  sync.WaitGroup
		mu    sync.Mutex
		first error
		slots = make(chan struct{}, together)
	)
	for i := range all {
		wait.Add(1)
		go func(r *repository.Repository) {
			defer wait.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			status, err := g.get(ctx, token, contentsPath(r.Owner, r.Name, ""), "", nil)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				r.Managed = true
			case status == http.StatusNotFound:
			case first == nil:
				first = err
			}
		}(&all[i])
	}
	wait.Wait()
	if first != nil {
		return nil, first
	}
	return all, nil
}

func (g *GitHub) repository(raw json.RawMessage) (repository.Repository, error) {
	var r struct {
		ID    int64  `json:"id"`
		Name  string `json:"name"`
		Owner struct {
			Login string `json:"login"`
			ID    int64  `json:"id"`
		} `json:"owner"`
		Main       string    `json:"default_branch"`
		Private    bool      `json:"private"`
		Visibility string    `json:"visibility"`
		Link       string    `json:"html_url"`
		PushedAt   time.Time `json:"pushed_at"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return repository.Repository{}, &family.Error{Kind: family.Unavailable, Detail: "a repository could not be read: " + err.Error()}
	}
	if r.Visibility == "" {
		r.Visibility = "public"
		if r.Private {
			r.Visibility = "private"
		}
	}
	owner := ""
	if r.Owner.ID != 0 {
		owner = strconv.FormatInt(r.Owner.ID, 10)
	}
	return repository.Repository{
		ID: strconv.FormatInt(r.ID, 10), Link: r.Link, Name: r.Name, Owner: r.Owner.Login, OwnerID: owner, MainLine: r.Main,
		Visibility: r.Visibility, LastChange: r.PushedAt, ReadAt: g.cfg.Now().UTC(), Properties: raw,
	}, nil
}

func contentsPath(owner, name, ref string) string {
	return fileAt(owner, name, repository.ProjectFilePath, ref)
}

// fileAt is the address of one file of a repository, at a point of its
// history or, with no ref, at the newest of its main line.
func fileAt(owner, name, path, ref string) string {
	p := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name) + "/contents/" + escapePath(path)
	if ref != "" {
		p += "?ref=" + url.QueryEscape(ref)
	}
	return p
}

// ProjectFile reads the project file of a repository from the newest point
// of its main line. No file: nil.
func (g *GitHub) ProjectFile(ctx context.Context, token, owner, name string) (*repository.ProjectFile, error) {
	if !plain(owner) || !plain(name) {
		return nil, &family.Error{Kind: family.NotFound}
	}
	base := "/repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name)
	var repo struct {
		Branch string `json:"default_branch"`
	}
	if _, err := g.get(ctx, token, base, "", &repo); err != nil {
		return nil, err
	}
	var commit string
	status, err := g.get(ctx, token, base+"/commits/heads/"+escapePath(repo.Branch), "application/vnd.github.sha", &commit)
	if status == http.StatusConflict || status == http.StatusNotFound {
		return nil, nil // a repository with nothing in it yet
	}
	if err != nil {
		return nil, err
	}
	var file struct {
		Content  string `json:"content"`
		Encoding string `json:"encoding"`
		Link     string `json:"html_url"`
	}
	status, err = g.get(ctx, token, contentsPath(owner, name, commit), "", &file)
	if status == http.StatusNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	content, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(file.Content, "\n", ""))
	if file.Encoding != "base64" || err != nil {
		return nil, &family.Error{Kind: family.Refused, Detail: "the vendor did not send the content of the project file (it sends files up to 1 MB)"}
	}
	link := g.cfg.WebURL + "/" + url.PathEscape(owner) + "/" + url.PathEscape(name) + "/blob/" + url.PathEscape(commit) + "/" + repository.ProjectFilePath
	return &repository.ProjectFile{Content: content, Commit: commit, Link: link, ReadAt: g.cfg.Now().UTC()}, nil
}

// plain tells whether s is one name, and not a piece of an address.
func plain(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.ContainsAny(s, "/\\?#%")
}

func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

func (g *GitHub) headers(req *http.Request, accept string) {
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", apiVersion)
	req.Header.Set("User-Agent", "aleogr-console")
}

// get reads one address of the API into v. It returns the vendor's status
// beside the error in common words.
func (g *GitHub) get(ctx context.Context, token, path, accept string, v any) (int, error) {
	return g.call(ctx, token, http.MethodGet, path, accept, nil, v)
}

// call asks one address of the API, sending body as JSON when there is
// one, and reads the answer into v.
func (g *GitHub) call(ctx context.Context, token, method, path, accept string, body any, v any) (int, error) {
	var sent io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		sent = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, g.cfg.APIURL+path, sent)
	if err != nil {
		return 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	raw := accept != ""
	if !raw {
		accept = "application/vnd.github+json"
	}
	g.headers(req, accept)
	req.Header.Set("Authorization", "Bearer "+token)
	res, err := g.cfg.HTTP.Do(req)
	if err != nil {
		return 0, unavailable(err)
	}
	defer res.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(res.Body, maxBody))
	if err != nil {
		return res.StatusCode, unavailable(err)
	}
	if res.StatusCode == http.StatusOK || res.StatusCode == http.StatusCreated {
		switch {
		case v == nil:
		case raw:
			*(v.(*string)) = strings.TrimSpace(string(answer))
		default:
			if err := json.Unmarshal(answer, v); err != nil {
				return res.StatusCode, &family.Error{Kind: family.Unavailable, Detail: "the answer could not be read: " + err.Error()}
			}
		}
		return res.StatusCode, nil
	}
	var said struct {
		Message string `json:"message"`
		Errors  []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	_ = json.Unmarshal(answer, &said)
	detail := fmt.Sprintf("the vendor answered %d", res.StatusCode)
	if said.Message != "" {
		detail += ": " + said.Message
	}
	for _, e := range said.Errors {
		if e.Message != "" {
			detail += "; " + e.Message
		}
	}
	kind := family.Unavailable
	switch {
	case res.StatusCode == http.StatusUnauthorized:
		kind = family.Expired
	case res.StatusCode == http.StatusTooManyRequests,
		res.StatusCode == http.StatusForbidden && (res.Header.Get("X-RateLimit-Remaining") == "0" || res.Header.Get("Retry-After") != ""):
		kind = family.TooManyCalls
	case res.StatusCode == http.StatusForbidden, res.StatusCode == http.StatusUnprocessableEntity:
		kind = family.Refused
	case res.StatusCode == http.StatusNotFound:
		kind = family.NotFound
	}
	return res.StatusCode, &family.Error{Kind: kind, Detail: detail}
}

// unavailable hides the address of a failed call: only that it failed.
func unavailable(err error) error {
	var u *url.Error
	if errors.As(err, &u) {
		err = u.Err
	}
	return &family.Error{Kind: family.Unavailable, Detail: err.Error()}
}
