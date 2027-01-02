package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aleogr/aleogr/api/internal/automation"
	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
	"github.com/aleogr/aleogr/api/internal/task"
)

// automationKind is the task that brings the automation to a project that
// exists (docs/automation.md): it proposes, in a pull request, the files
// that are missing or behind. It never writes to the main line, and the
// operator merges.
const automationKind = "automation"

// automationBranch starts the name of the branch of each proposal; the
// rest is the task that made it.
const automationBranch = "aleogr/automation-"

// How many files a proposal may bring.
const automationFiles = 100

// laidOut is the automation of a project as the repository has it now.
type laidRepository struct {
	automation.Laid
	Name string // the short name of the project
	Tree *repository.Tree
}

// lay reads the project file and the main line of a repository and tells
// how its automation is. A problem of the project, in plain words, comes
// in a family error of kind Refused.
//
// cloud is the access that reads the cloud, when there is one: with it the
// environments that are in the cloud get the file that publishes them.
func (c *connections) lay(ctx context.Context, token, owner, name string, cloudAccess *family.Access) (laidRepository, error) {
	var out laidRepository
	file, err := c.GitHub.ProjectFile(ctx, token, owner, name)
	if err != nil {
		return out, err
	}
	if file == nil {
		return out, &family.Error{Kind: family.NotFound, Detail: "there is no project file in " + owner + "/" + name}
	}
	return c.layOf(ctx, token, owner, name, file.Content, cloudAccess)
}

// layOf is lay for a project file that is not in the main line yet.
func (c *connections) layOf(ctx context.Context, token, owner, name string, file []byte, cloudAccess *family.Access) (laidRepository, error) {
	var out laidRepository
	if len(project.Check(file)) > 0 {
		return out, &family.Error{Kind: family.Refused, Detail: "the project file is not valid; the automation is written from a valid one"}
	}
	var has struct {
		Name string `json:"name"`
	}
	_ = json.Unmarshal(file, &has)
	out.Name = has.Name
	tree, err := c.GitHub.Tree(ctx, token, owner, name, "")
	if err != nil {
		return out, err
	}
	if tree == nil {
		return out, &family.Error{Kind: family.NotFound, Detail: "the repository has nothing in it"}
	}
	if !tree.Whole {
		return out, &family.Error{Kind: family.Refused, Detail: "the repository has more files than the vendor lists at once"}
	}
	out.Tree = tree
	var tests []byte
	if _, there := tree.Files[automation.TestsPath]; there {
		if tests, err = c.GitHub.File(ctx, token, owner, name, automation.TestsPath, tree.Commit); err != nil {
			return out, err
		}
	}
	main, places := "", []automation.Place(nil)
	if cloudAccess != nil && c.GCP != nil {
		boxes, err := c.GCP.Boxes(ctx, *cloudAccess)
		if err != nil {
			return out, err
		}
		for _, b := range boxes {
			var said struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(b.Properties, &said)
			if b.Managed && b.Labels[cloud.LabelProject] == has.Name && b.Labels[cloud.LabelEnvironment] != "" {
				place := automation.Place{Environment: b.Labels[cloud.LabelEnvironment], Box: b.ID, Number: strings.TrimPrefix(said.Name, "projects/")}
				reading, err := c.GCP.Resources(ctx, *cloudAccess, b.ID)
				if err == nil {
					err = programsRead(reading, place.Environment, "what can be published there")
				}
				if err != nil {
					return out, err
				}
				place.Runs = []string{}
				for _, r := range reading.Resources {
					if r.Managed && (r.Kind == cloud.Service || r.Kind == cloud.Job) {
						place.Runs = append(place.Runs, r.Name)
					}
				}
				places = append(places, place)
			}
		}
		if len(places) > 0 {
			repo, err := c.GitHub.Repository(ctx, token, owner, name)
			if err != nil {
				return out, err
			}
			if repo != nil {
				main = repo.MainLine
			}
		}
	}
	laid, err := automation.Lay(file, tree.Files, tests, main, places)
	if err != nil {
		return out, &family.Error{Kind: family.Refused, Detail: err.Error()}
	}
	out.Laid = laid
	return out, nil
}

// workflows are the ones the console wrote in a repository and that a
// change of the project file leaves behind, written again for the new file.
// One that is not there is not added: the automation proposes it.
func (l laidRepository) workflows() []repository.File {
	var out []repository.File
	for _, p := range l.Pieces {
		if p.State != automation.Behind {
			continue
		}
		for _, f := range l.Write {
			if f.Path == p.Path {
				out = append(out, repository.File{Path: f.Path, Content: f.Content})
			}
		}
	}
	return out
}

// brings tells whether a tree has every file as a proposal writes it.
func brings(tree *repository.Tree, files []automation.File) bool {
	if tree == nil {
		return false
	}
	for _, f := range files {
		if tree.Files[f.Path] != repository.BlobID(f.Content) {
			return false
		}
	}
	return true
}

// publishes tells whether a proposal brings a file that publishes.
func publishes(paths []string) bool {
	for _, p := range paths {
		if strings.HasPrefix(p, ".github/workflows/publish-") {
			return true
		}
	}
	return false
}

// proposedAnswer is a proposal that waits for the operator at the vendor.
type proposedAnswer struct {
	Branch string `json:"branch"`
	// Name and Link are of the pull request, when the notebook still has
	// the task that opened it.
	Name string     `json:"name,omitempty"`
	Link string     `json:"link,omitempty"`
	Task string     `json:"task,omitempty"`
	At   *time.Time `json:"at,omitempty"`
}

type automationAnswer struct {
	Pieces []automation.Piece `json:"pieces"`
	// Commit is the point of the common pieces the console writes today.
	Commit string `json:"commit"`
	// Paths is what a proposal would write; none: nothing to propose.
	Paths    []string        `json:"paths"`
	Proposed *proposedAnswer `json:"proposed,omitempty"`
	// Cloud: the cloud was read, so the files that publish are told too.
	Cloud bool `json:"cloud"`
	// Problem: why the automation cannot be told for this project.
	Problem string    `json:"problem,omitempty"`
	ReadAt  time.Time `json:"readAt"`
}

// automationRead tells, for the Project screen, how the automation of one
// project is. It only reads.
func (c *connections) automationRead(w http.ResponseWriter, r *http.Request) {
	access, err := c.github.use(w, r)
	if err != nil {
		c.github.refuse(w, r, err)
		return
	}
	owner, name := r.PathValue("owner"), r.PathValue("name")
	answer := automationAnswer{Pieces: []automation.Piece{}, Paths: []string{}, Commit: automation.Commit, ReadAt: c.Now().UTC()}
	// Without the cloud the answer leaves out the files that publish, and
	// says so: the task reads the cloud, and would find them.
	var cloudAccess *family.Access
	if reading, err := c.gcp.use(w, r); err == nil {
		cloudAccess = &reading
	}
	answer.Cloud = cloudAccess != nil
	laid, err := c.lay(r.Context(), access.Token, owner, name, cloudAccess)
	if family.KindOf(err) == family.Refused {
		answer.Problem = err.Error()
		writeJSON(w, http.StatusOK, answer)
		return
	}
	if err != nil {
		c.github.refuse(w, r, err)
		return
	}
	answer.Pieces, answer.Paths = laid.Pieces, laid.Paths()
	if len(laid.Write) > 0 {
		branches, err := c.GitHub.Branches(r.Context(), access.Token, owner, name, automationBranch)
		if err != nil {
			c.github.refuse(w, r, err)
			return
		}
		// The newest first: the name of a branch starts with when its
		// task started.
		slices.Sort(branches)
		slices.Reverse(branches)
		for _, branch := range branches {
			tree, err := c.GitHub.Tree(r.Context(), access.Token, owner, name, branch)
			if err != nil {
				c.github.refuse(w, r, err)
				return
			}
			if brings(tree, laid.Write) {
				answer.Proposed = c.proposalOf(r.Context(), branch)
				break
			}
		}
	}
	writeJSON(w, http.StatusOK, answer)
}

// proposalOf finds, in the notebook, the pull request of a branch.
func (c *connections) proposalOf(ctx context.Context, branch string) *proposedAnswer {
	out := &proposedAnswer{Branch: branch}
	id := strings.TrimPrefix(branch, automationBranch)
	t, err := c.tasks.Get(ctx, id)
	if err != nil || t.Kind != automationKind {
		return out
	}
	out.Task, out.At = t.ID, &t.Started
	for _, step := range t.Steps {
		for _, item := range step.Made {
			if item.Kind == "pull request" {
				out.Name, out.Link = item.Name, item.Link
			}
		}
	}
	return out
}

// automationInput is what the Project screen sends: the repository, the
// project, and the files that were shown to the operator. The task writes
// those files and no other.
type automationInput struct {
	Owner   string   `json:"owner"`
	Name    string   `json:"name"`
	Project string   `json:"project"`
	Paths   []string `json:"paths"`
}

var (
	writtenPath = regexp.MustCompile(`^[A-Za-z0-9._-]+(/[A-Za-z0-9._-]+)*$`)
	shortName   = regexp.MustCompile(`^[a-z][a-z0-9]{2,13}$`)
)

func (c *connections) automationTask() task.Kind {
	reads, writes, clouds := task.Need{Vendor: "github"}, task.Need{Vendor: "github", Write: true}, task.Need{Vendor: "gcp"}
	// The cloud is only read: which environments are there to publish to.
	cloudOf := func(run *task.Run) *family.Access {
		if a, err := run.Access(clouds); err == nil {
			return &a
		}
		return nil
	}
	return task.Kind{Needs: []task.Need{reads, writes}, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in automationInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("the automation takes the repository, the project and the files to write")
		}
		switch {
		case !accountName.MatchString(in.Owner) || !repositoryName.MatchString(in.Name) || in.Name == "." || in.Name == "..":
			return task.Plan{}, errors.New("not a repository at GitHub")
		case !shortName.MatchString(in.Project):
			return task.Plan{}, errors.New("not the short name of a project")
		case len(in.Paths) == 0:
			return task.Plan{}, errors.New("there is nothing to propose: the automation is in the repository and up to date")
		case len(in.Paths) > automationFiles:
			return task.Plan{}, errors.New("too many files for one proposal")
		}
		paths := slices.Clone(in.Paths)
		slices.Sort(paths)
		for i, p := range paths {
			if !writtenPath.MatchString(p) || strings.Contains("/"+p+"/", "/../") || strings.HasPrefix(p, ".git/") || (i > 0 && paths[i-1] == p) {
				return task.Plan{}, errors.New(strconv.Quote(p) + " is not a file the automation writes")
			}
		}
		full := in.Owner + "/" + in.Name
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
		// asked reads the repository again and returns the files to write,
		// only if they still are the ones that were shown.
		asked := func(ctx context.Context, run *task.Run, read string) ([]repository.File, error) {
			laid, err := c.lay(ctx, read, in.Owner, in.Name, cloudOf(run))
			if err != nil {
				return nil, err
			}
			if laid.Name != in.Project {
				return nil, &family.Error{Kind: family.Refused, Detail: full + " is not the repository of the project " + in.Project}
			}
			if !slices.Equal(laid.Paths(), paths) {
				return nil, &family.Error{Kind: family.Refused,
					Detail: "the repository changed since this was shown: the files to write are no longer the same. Nothing was written; start again from the project"}
			}
			files := make([]repository.File, len(laid.Write))
			for i, f := range laid.Write {
				files[i] = repository.File{Path: f.Path, Content: f.Content}
			}
			return files, nil
		}
		branch := func(run *task.Run) string { return automationBranch + run.Task.ID }

		plan := task.Plan{Name: "Propose the automation", Project: in.Project}
		if publishes(paths) {
			plan.Also = []task.Need{clouds}
		}
		where := "GitHub · " + full + ", a new branch"
		for _, p := range paths {
			plan.Before = append(plan.Before, task.Line{What: "Write " + p, Where: where})
		}
		opens := "Open a pull request to the main line, for you to merge"
		if publishes(paths) {
			opens += ". Merged, it publishes: the newest version of each service, static site and job is put in the environment; a job is not started, now and at each merge after it"
		}
		plan.Before = append(plan.Before, task.Line{What: opens, Where: "GitHub · " + full})
		plan.Steps = []task.StepDef{
			{Name: "Read the repository and the project file", Vendor: "github", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
				read, _, err := tokens(run)
				if err != nil {
					return task.Result{}, err
				}
				_, err = asked(ctx, run, read)
				return task.Result{}, err
			}},
			{Name: "Create the branch", Vendor: "github", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
				_, write, err := tokens(run)
				if err != nil {
					return task.Result{}, err
				}
				if err := c.GitHubWrite.Branch(ctx, write, in.Owner, in.Name, branch(run)); err != nil {
					return task.Result{}, err
				}
				return task.Result{Made: []task.Item{{Name: branch(run), Kind: "branch"}}}, nil
			}},
			{Name: "Write the files in the branch", Vendor: "github", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
				read, write, err := tokens(run)
				if err != nil {
					return task.Result{}, err
				}
				if run.Note("written") != "" {
					return task.Result{}, nil
				}
				files, err := asked(ctx, run, read)
				if err != nil {
					return task.Result{}, err
				}
				done, err := c.GitHubWrite.Commit(ctx, write, in.Owner, in.Name, branch(run), "Add the automation of the project", files)
				if err != nil {
					return task.Result{}, err
				}
				run.SetNote("written", done.Commit)
				var result task.Result
				for _, f := range files {
					result.Made = append(result.Made, task.Item{Name: f.Path, Kind: "file"})
				}
				return result, nil
			}},
			{Name: "Open the pull request", Vendor: "github", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
				_, write, err := tokens(run)
				if err != nil {
					return task.Result{}, err
				}
				text := "The console proposes the automation of this project: what makes the repository build and test itself on a pull request.\n\n" +
					"Files:\n"
				for _, p := range paths {
					text += "\n- `" + p + "`"
				}
				text += "\n\nThe tests point to the common pieces at `" + automation.Pieces + "@" + automation.Commit + "`. " +
					"The first files of a component and the development container are a start: change them as you like. " +
					"The tests file is written by the console."
				if publishes(paths) {
					text += "\n\n**Merging this publishes.** A file here puts the newest version to run in an environment that always takes it, " +
						"each time a pull request is merged, this one included. It stores no key: the box of the environment lets in only this repository, " +
						"only from its main line. You merge."
				} else {
					text += "\n\nNothing here changes the cloud. You merge."
				}
				made, err := c.GitHubWrite.Propose(ctx, write, in.Owner, in.Name,
					repository.Proposal{Branch: branch(run), Title: "Add the automation of the project", Text: text})
				if err != nil {
					return task.Result{}, err
				}
				return task.Result{Made: []task.Item{{Name: "Pull request #" + strconv.Itoa(made.Number), Kind: "pull request", Link: made.Link}}}, nil
			}},
			{Name: "Read back what was written", Vendor: "github", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
				read, _, err := tokens(run)
				if err != nil {
					return task.Result{}, err
				}
				tree, err := c.GitHub.Tree(ctx, read, in.Owner, in.Name, branch(run))
				if err != nil {
					return task.Result{}, err
				}
				if tree == nil {
					// Merged and deleted before this step: there is nothing
					// left to read in the branch.
					return task.Result{}, nil
				}
				for _, p := range paths {
					if tree.Files[p] == "" {
						return task.Result{}, errors.New(p + " is not in the branch that was written")
					}
				}
				return task.Result{}, nil
			}},
		}
		return plan, nil
	}}
}
