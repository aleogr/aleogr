package server

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
	"github.com/aleogr/aleogr/api/internal/task"
)

// A change to the project file goes by a pull request, and the operator
// merges it (docs/families.md). The tasks that propose one differ only in
// what they write and how they say it.
var (
	readsGitHub   = task.Need{Vendor: "github"}
	writesGitHub  = task.Need{Vendor: "github", Write: true}
	proposalNeeds = []task.Need{readsGitHub, writesGitHub}
)

// A merge is a merge: said wherever one is asked for.
const mergePublishes = "Where the project publishes by itself, merging also publishes the main line again, as any merge does"

type proposed struct {
	Owner, Name          string
	Project, Environment string
	Branch               string // the start of it; the task completes it
	Task                 string // of the task, where its environment is written beside it. Empty: the title
	Title                string // of the commit and of the pull request
	Writes               string // what is written, on the screen before the start
	After                string // what makes it in the cloud, once merged
	Cloud                string // what a removal says of the cloud, in the place of After
	Text                 string // of the pull request
	Change               func(file []byte) ([]byte, error)
	// Also is what the changed file asks of other files, written with it.
	Also func(ctx context.Context, run *task.Run, read string, file []byte) ([]repository.File, error)
}

func (c *connections) proposal(p proposed) task.Plan {
	full := p.Owner + "/" + p.Name
	tokens := func(run *task.Run) (string, string, error) {
		if c.GitHub == nil || c.GitHubWrite == nil {
			return "", "", &family.Error{Kind: family.NotConnected, Detail: "the console was not given the app that writes"}
		}
		r, err := run.Access(readsGitHub)
		if err != nil {
			return "", "", err
		}
		w, err := run.Access(writesGitHub)
		return r.Token, w.Token, err
	}
	// written reads the project file of the main line and returns it with
	// the change.
	written := func(ctx context.Context, read string) ([]byte, error) {
		file, err := c.GitHub.ProjectFile(ctx, read, p.Owner, p.Name)
		if err != nil {
			return nil, err
		}
		if file == nil {
			return nil, &family.Error{Kind: family.NotFound, Detail: "there is no project file in " + full}
		}
		if len(project.Check(file.Content)) > 0 {
			return nil, &family.Error{Kind: family.Refused, Detail: "the project file is not valid; only a valid one is added to"}
		}
		var has struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(file.Content, &has)
		if has.Name != p.Project {
			return nil, &family.Error{Kind: family.Refused, Detail: full + " is not the repository of the project " + p.Project}
		}
		out, err := p.Change(file.Content)
		if err != nil {
			return nil, &family.Error{Kind: family.Refused, Detail: err.Error()}
		}
		return out, nil
	}
	branch := func(run *task.Run) string { return p.Branch + "-" + run.Task.ID }

	name := p.Task
	if name == "" {
		name = p.Title
	}
	cloud := p.Cloud
	if cloud == "" {
		cloud = "Nothing is made in the cloud: " + p.After
	}
	plan := task.Plan{Name: name, Project: p.Project, Environment: p.Environment}
	plan.Before = []task.Line{
		{What: p.Writes, Where: "GitHub · " + full + ", a new branch"},
		{What: "Open a pull request to the main line, for you to merge. " + cloud + ". " + mergePublishes, Where: "GitHub · " + full},
	}
	plan.Steps = []task.StepDef{
		{Name: "Read the project file", Vendor: "github", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
			read, _, err := tokens(run)
			if err != nil {
				return task.Result{}, err
			}
			_, err = written(ctx, read)
			return task.Result{}, err
		}},
		{Name: "Create the branch", Vendor: "github", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
			_, write, err := tokens(run)
			if err != nil {
				return task.Result{}, err
			}
			if err := c.GitHubWrite.Branch(ctx, write, p.Owner, p.Name, branch(run)); err != nil {
				return task.Result{}, err
			}
			return task.Result{Made: []task.Item{{Name: branch(run), Kind: "branch"}}}, nil
		}},
		{Name: "Write the project file in the branch", Vendor: "github", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
			read, write, err := tokens(run)
			if err != nil {
				return task.Result{}, err
			}
			if run.Note("written") != "" {
				return task.Result{}, nil
			}
			file, err := written(ctx, read)
			if err != nil {
				return task.Result{}, err
			}
			files := []repository.File{{Path: repository.ProjectFilePath, Content: file}}
			if p.Also != nil {
				also, err := p.Also(ctx, run, read, file)
				if err != nil {
					return task.Result{}, err
				}
				files = append(files, also...)
			}
			done, err := c.GitHubWrite.Commit(ctx, write, p.Owner, p.Name, branch(run), p.Title, files)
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
			made, err := c.GitHubWrite.Propose(ctx, write, p.Owner, p.Name, repository.Proposal{Branch: branch(run), Title: p.Title,
				Text: p.Text + " " + mergePublishes + ". You merge."})
			if err != nil {
				return task.Result{}, err
			}
			return task.Result{Made: []task.Item{{Name: "Pull request #" + strconv.Itoa(made.Number), Kind: "pull request", Link: made.Link}}}, nil
		}},
	}
	return plan
}
