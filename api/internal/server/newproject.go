package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/aleogr/aleogr/api/internal/automation"
	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
	"github.com/aleogr/aleogr/api/internal/task"
)

// newProjectKind is the task of the wizard (docs/layout.md, "New project"):
// it creates the repository and writes its first files, the project file
// and a README. Nothing is put in the cloud: that is "Initialize", on each
// environment, afterwards.
const newProjectKind = "new project"

// ProjectsCheckPath tells whether the names of a new project are free.
const ProjectsCheckPath = ProjectsPath + "/check"

// newProjectInput is what the wizard sends.
type newProjectInput struct {
	// File is the project file as it will be written, whole.
	File json.RawMessage `json:"file"`
	// Public: the operator said yes, a second time, to a repository that
	// anyone can see.
	Public bool `json:"public"`
}

// asked is what the task reads from the project file.
type asked struct {
	Environments []json.RawMessage `json:"environments"`

	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	Repo        struct {
		Provider    string   `json:"provider"`
		Owner       string   `json:"owner"`
		Name        string   `json:"name"`
		Visibility  string   `json:"visibility"`
		Description string   `json:"description"`
		Topics      []string `json:"topics"`
		Settings    struct {
			Merge               string `json:"merge"`
			DeleteBranchOnMerge bool   `json:"deleteBranchOnMerge"`
			Issues              bool   `json:"issues"`
			Wiki                bool   `json:"wiki"`
			Projects            bool   `json:"projects"`
		} `json:"settings"`
	} `json:"repo"`
}

// What GitHub accepts in the name of a repository or of an account.
var (
	repositoryName = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
	accountName    = regexp.MustCompile(`^[A-Za-z0-9](-?[A-Za-z0-9])*$`)
)

// laidOut reads and checks what the wizard sent: the project file follows
// the design, and the console can create what it describes. It returns the
// file as it is written, byte by byte.
func laidOut(raw json.RawMessage) (asked, []byte, error) {
	var in newProjectInput
	var a asked
	if err := json.Unmarshal(raw, &in); err != nil || len(in.File) == 0 {
		return a, nil, errors.New("a new project takes its project file")
	}
	if problems := project.Check(in.File); len(problems) > 0 {
		said := make([]string, 0, 3)
		for i, p := range problems {
			if i == 3 {
				said = append(said, "and more")
				break
			}
			if p.Where != "" {
				said = append(said, p.Where+": "+p.What)
			} else {
				said = append(said, p.What)
			}
		}
		return a, nil, errors.New("the project file is not valid: " + strings.Join(said, "; "))
	}
	if err := json.Unmarshal(in.File, &a); err != nil {
		return a, nil, errors.New("the project file cannot be read")
	}
	switch {
	case len(a.Environments) == 0:
		// The file accepts none, for the project that is being removed.
		return a, nil, errors.New("a new project has at least one environment")
	case !accountName.MatchString(a.Repo.Owner):
		return a, nil, errors.New("repo.owner is not the name of an account at GitHub")
	case !repositoryName.MatchString(a.Repo.Name) || a.Repo.Name == "." || a.Repo.Name == "..":
		return a, nil, errors.New("repo.name is not a name GitHub accepts: letters, digits, hyphen, underscore and dot")
	case len(a.Repo.Topics) > 0:
		return a, nil, errors.New("repo.topics cannot be set yet: GitHub asks for a permission the console does not have")
	case a.Repo.Visibility == "public" && !in.Public:
		return a, nil, errors.New("the repository is public: anyone can see it. That needs its own yes")
	}
	var file bytes.Buffer
	if err := json.Indent(&file, in.File, "", "  "); err != nil {
		return a, nil, errors.New("the project file cannot be read")
	}
	file.WriteByte('\n')
	return a, file.Bytes(), nil
}

// readme is the first README of a project.
func readme(a asked) []byte {
	text := "# " + a.DisplayName + "\n"
	if d := strings.TrimSpace(a.Repo.Description); d != "" {
		text += "\n" + d + "\n"
	}
	return []byte(text)
}

// taken tells who already has the short name of a project, among the
// projects the access sees, leaving one repository out: "owner/name", or
// empty when the name is free.
func (c *connections) taken(ctx context.Context, token, name, exceptOwner, exceptName string) (string, error) {
	list, err := c.GitHub.Repositories(ctx, token)
	if err != nil {
		return "", err
	}
	for _, repo := range list {
		if !repo.Managed || (strings.EqualFold(repo.Owner, exceptOwner) && strings.EqualFold(repo.Name, exceptName)) {
			continue
		}
		file, err := c.GitHub.ProjectFile(ctx, token, repo.Owner, repo.Name)
		if err != nil {
			return "", err
		}
		var has struct {
			Name string `json:"name"`
		}
		if file != nil && json.Unmarshal(file.Content, &has) == nil && has.Name == name {
			return repo.Owner + "/" + repo.Name, nil
		}
	}
	return "", nil
}

func (c *connections) newProject() task.Kind {
	reads, writes := task.Need{Vendor: "github"}, task.Need{Vendor: "github", Write: true}
	return task.Kind{Needs: []task.Need{reads, writes}, Plan: func(raw json.RawMessage) (task.Plan, error) {
		a, file, err := laidOut(raw)
		if err != nil {
			return task.Plan{}, err
		}
		if _, err := automation.Lay(file, nil, nil, "", nil); err != nil {
			return task.Plan{}, err
		}
		full := a.Repo.Owner + "/" + a.Repo.Name
		tokens := func(run *task.Run) (string, string, error) {
			if c.GitHub == nil || c.GitHubWrite == nil {
				return "", "", &family.Error{Kind: family.NotConnected, Detail: "the console was not given the app that writes"}
			}
			r, err := run.Access(reads)
			if err != nil {
				return "", "", err
			}
			w, err := run.Access(writes)
			return r.Token, w.Token, err
		}
		plan := task.Plan{Name: "New project", Project: a.Name}
		where := "GitHub · " + full
		plan.Before = []task.Line{
			{What: "Create the repository, " + a.Repo.Visibility + " and with nothing in it", Where: where},
			{What: "Write the project file, " + repository.ProjectFilePath, Where: where + ", main line"},
			{What: "Write a README.md with the name and the description", Where: where + ", main line"},
			{What: "Write the tests, the development container and the first files of each component", Where: where + ", main line"},
		}
		plan.Steps = []task.StepDef{
			{Name: "Check that the names are free", Vendor: "github", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
				read, write, err := tokens(run)
				if err != nil {
					return task.Result{}, err
				}
				account, err := c.GitHubWrite.Account(ctx, write)
				if err != nil {
					return task.Result{}, err
				}
				if !strings.EqualFold(account, a.Repo.Owner) {
					return task.Result{}, &family.Error{Kind: family.Refused,
						Detail: "the console creates a repository only in the account that lent the access (" + account + "), not in " + a.Repo.Owner}
				}
				other, err := c.taken(ctx, read, a.Name, a.Repo.Owner, a.Repo.Name)
				if err != nil {
					return task.Result{}, err
				}
				if other != "" {
					return task.Result{}, &family.Error{Kind: family.Refused,
						Detail: "\"" + a.Name + "\" is already the name of the project in " + other + "; nothing was created"}
				}
				return task.Result{}, nil
			}},
			{Name: "Create the repository " + full, Vendor: "github", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
				_, write, err := tokens(run)
				if err != nil {
					return task.Result{}, err
				}
				there, err := c.GitHubWrite.Repository(ctx, write, a.Repo.Owner, a.Repo.Name)
				if err != nil {
					return task.Result{}, err
				}
				if there != nil {
					// Safe to repeat: it goes on from a repository this
					// task created, or from one that already holds this
					// very project file.
					if run.Note("repository") == there.ID {
						return task.Result{}, nil
					}
					has, err := c.GitHubWrite.ProjectFile(ctx, write, a.Repo.Owner, a.Repo.Name)
					if err != nil {
						return task.Result{}, err
					}
					if has != nil && bytes.Equal(has.Content, file) {
						return task.Result{}, nil
					}
					return task.Result{}, &family.Error{Kind: family.MadeOutside,
						Detail: "the repository " + full + " already exists and was not created by this task"}
				}
				made, err := c.GitHubWrite.Create(ctx, write, repository.New{
					Owner: a.Repo.Owner, Name: a.Repo.Name, Description: a.Repo.Description,
					Private: a.Repo.Visibility != "public", Merge: a.Repo.Settings.Merge,
					DeleteBranchOnMerge: a.Repo.Settings.DeleteBranchOnMerge, Issues: a.Repo.Settings.Issues,
					Wiki: a.Repo.Settings.Wiki, Projects: a.Repo.Settings.Projects,
				})
				if err != nil {
					return task.Result{}, err
				}
				// Remembered before it is read again: if the reading
				// fails, Continue knows the repository is this task's.
				run.SetNote("repository", made.ID)
				result := task.Result{Made: []task.Item{{Name: full, Kind: "repository"}}}
				again, err := c.GitHubWrite.Repository(ctx, write, a.Repo.Owner, a.Repo.Name)
				if err != nil {
					return result, err
				}
				if again == nil {
					return result, &family.Error{Kind: family.Refused,
						Detail: "the repository " + full + " was created and the app that writes does not reach it. " +
							"At GitHub, give the app access to it (or to all repositories), then continue"}
				}
				return result, nil
			}},
			{Name: "Write the project file and the README", Vendor: "github", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
				_, write, err := tokens(run)
				if err != nil {
					return task.Result{}, err
				}
				done, err := c.GitHubWrite.WriteFirst(ctx, write, a.Repo.Owner, a.Repo.Name, []repository.File{
					{Path: repository.ProjectFilePath, Content: file, Message: "Add the project file"},
					{Path: "README.md", Content: readme(a), Message: "Add the README"},
				})
				var result task.Result
				for _, path := range done.Paths {
					result.Made = append(result.Made, task.Item{Name: path, Kind: "file"})
				}
				return result, err
			}},
			{Name: "Write the tests, the development container and the first files", Vendor: "github", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
				_, write, err := tokens(run)
				if err != nil {
					return task.Result{}, err
				}
				tree, err := c.GitHubWrite.Tree(ctx, write, a.Repo.Owner, a.Repo.Name, "")
				if err != nil {
					return task.Result{}, err
				}
				if tree == nil || !tree.Whole {
					return task.Result{}, errors.New("the files of " + full + " could not be listed")
				}
				laid, err := automation.Lay(file, tree.Files, nil, "", nil)
				if err != nil {
					return task.Result{}, err
				}
				// Only what is not there: a file of a repository that
				// already had history is never written over on the main
				// line. Tests that are behind go by a pull request.
				var files []repository.File
				for _, f := range laid.Write {
					if _, there := tree.Files[f.Path]; !there {
						files = append(files, repository.File{Path: f.Path, Content: f.Content})
					}
				}
				done, err := c.GitHubWrite.Commit(ctx, write, a.Repo.Owner, a.Repo.Name, "", "Add the automation and the first files", files)
				var result task.Result
				for _, path := range done.Paths {
					result.Made = append(result.Made, task.Item{Name: path, Kind: "file"})
				}
				return result, err
			}},
			{Name: "Read the project back, as the Overview will", Vendor: "github", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
				read, _, err := tokens(run)
				if err != nil {
					return task.Result{}, err
				}
				has, err := c.GitHub.ProjectFile(ctx, read, a.Repo.Owner, a.Repo.Name)
				switch {
				case family.KindOf(err) == family.NotFound || (err == nil && has == nil):
					return task.Result{}, &family.Error{Kind: family.NotFound,
						Detail: "the project was written and the app that reads does not see " + full + ". " +
							"At GitHub, give that app access to it (or to all repositories), then continue"}
				case err != nil:
					return task.Result{}, err
				case !bytes.Equal(has.Content, file):
					return task.Result{}, errors.New("the project file read back is not the one that was written")
				case len(project.Check(has.Content)) > 0:
					return task.Result{}, errors.New("the project file read back does not follow the design")
				}
				return task.Result{Made: []task.Item{{Name: a.DisplayName, Kind: "project", Link: "/console/projects/" + a.Name}}}, nil
			}},
		}
		return plan, nil
	}}
}

// free is the answer about one name.
type free struct {
	Free bool   `json:"free"`
	Why  string `json:"why,omitempty"`
}

// projectsCheck tells, for the wizard, whether the short name of a project
// and the name of its repository are free. It only reads.
func (c *connections) projectsCheck(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	name, owner, repo := q.Get("name"), q.Get("owner"), q.Get("repository")
	access, err := c.github.use(w, r)
	if err != nil {
		c.github.refuse(w, r, err)
		return
	}
	answer := map[string]free{}
	if name != "" {
		other, err := c.taken(r.Context(), access.Token, name, "", "")
		if err != nil {
			c.github.refuse(w, r, err)
			return
		}
		answer["name"] = free{Free: other == "", Why: other}
		if other != "" {
			answer["name"] = free{Why: "It is the name of the project in " + other + "."}
		}
	}
	if owner != "" && repo != "" {
		switch {
		case !accountName.MatchString(owner) || !repositoryName.MatchString(repo) || repo == "." || repo == "..":
			answer["repository"] = free{Why: "Not a name GitHub accepts: letters, digits, hyphen, underscore and dot."}
		default:
			there, err := c.GitHub.Repository(r.Context(), access.Token, owner, repo)
			if err != nil {
				c.github.refuse(w, r, err)
				return
			}
			answer["repository"] = free{Free: there == nil}
			if there != nil {
				answer["repository"] = free{Why: "There is a repository with this name in " + owner + "."}
			}
		}
	}
	writeJSON(w, http.StatusOK, answer)
}
