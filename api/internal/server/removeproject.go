package server

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/aleogr/aleogr/api/internal/automation"
	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/repository"
	"github.com/aleogr/aleogr/api/internal/task"
)

// A project leaves the console last of all (decision 76): once it has no
// environment in its file nor in the cloud, a pull request takes the
// project file and the workflows of the console out of the repository,
// which stays.
const (
	projectOutKind   = "take project out"
	projectOutBranch = "aleogr/no-project"
)

func (c *connections) projectOutTask() task.Kind {
	// The cloud is only read: nothing of the project may be left there.
	clouds := task.Need{Vendor: "gcp"}
	return task.Kind{Needs: append(slices.Clone(proposalNeeds), clouds), Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in struct {
			Owner   string `json:"owner"`
			Name    string `json:"name"`
			Project string `json:"project"`
		}
		if err := json.Unmarshal(raw, &in); err != nil || !accountName.MatchString(in.Owner) || !repositoryName.MatchString(in.Name) || in.Name == "." || in.Name == ".." ||
			!shortName.MatchString(in.Project) {
			return task.Plan{}, errors.New("a project that leaves takes its repository and its short name")
		}
		return c.proposal(proposed{
			Owner: in.Owner, Name: in.Name, Project: in.Project,
			Branch: projectOutBranch,
			Task:   "Take " + in.Project + " out of its repository",
			Title:  "Take the project file and the automation of the console out",
			Step:   "Take the files out in the branch",
			Writes: "Take the project file (" + repository.ProjectFilePath + ") and the workflows the console wrote out of the repository",
			Cloud:  "The repository stays, with the code. Once merged, the project is no longer in the console, and the repository shows on Not managed",
			Merge:  "Closing the pull request gives up",
			Text: "The console proposes to take `" + repository.ProjectFilePath + "` and the workflows it wrote out of this repository. The project has no environment left.\n\n" +
				"The code and everything else stay. Once it is merged, the project is no longer in the console.",
			Change: func(file []byte) ([]byte, error) {
				_, _, environments, err := elements(file, "environments")
				if err != nil {
					return nil, errors.New("the project file cannot be read: " + err.Error())
				}
				if len(environments) > 0 {
					var first struct {
						Name string `json:"name"`
					}
					_ = json.Unmarshal(environments[0].raw, &first)
					return nil, errors.New("the project still has the environment " + first.Name + ": the environments leave first")
				}
				return nil, nil
			},
			Check: func(ctx context.Context, run *task.Run) error {
				read, err := run.Access(clouds)
				if err != nil {
					return err
				}
				if c.GCP == nil {
					return &family.Error{Kind: family.NotConnected, Detail: "the connection with Google Cloud is not configured"}
				}
				boxes, err := c.GCP.Boxes(ctx, read)
				if err != nil {
					return err
				}
				left := func(environment string) error {
					return &family.Error{Kind: family.Refused, Detail: environment + " is still in the cloud: its removal ends before the project file leaves"}
				}
				for _, b := range boxes {
					if b.Managed && b.Labels[cloud.LabelProject] == in.Project {
						return left(b.Labels[cloud.LabelEnvironment])
					}
				}
				if !c.Door.Configured() {
					return nil
				}
				doors, err := c.Door.Doors(ctx)
				if err != nil {
					return err
				}
				for _, d := range doors {
					if d.Project == in.Project {
						return left(d.Environment)
					}
				}
				return nil
			},
			Also: func(ctx context.Context, _ *task.Run, read string, _ []byte) ([]repository.File, error) {
				tree, err := c.GitHub.Tree(ctx, read, in.Owner, in.Name, "")
				switch {
				case err != nil:
					return nil, err
				case tree == nil || !tree.Whole:
					return nil, &family.Error{Kind: family.Refused, Detail: "the files of the repository could not all be listed"}
				}
				out := []repository.File{{Path: automation.TestsPath, Gone: true}}
				for path := range tree.Files {
					if !strings.HasPrefix(path, automation.PublishPath("")[:len(automation.PublishPath(""))-len(".yml")]) {
						continue
					}
					content, err := c.GitHub.File(ctx, read, in.Owner, in.Name, path, tree.Commit)
					if err != nil {
						return nil, err
					}
					if automation.Written(content) {
						out = append(out, repository.File{Path: path, Gone: true})
					}
				}
				return out, nil
			},
		}), nil
	}}
}
