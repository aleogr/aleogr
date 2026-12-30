package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"strconv"

	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
	"github.com/aleogr/aleogr/api/internal/task"
)

// One more environment in a project that exists (docs/layout.md, "Add
// environment"). An environment is only written in the project file, and
// after the first files every change to that file goes by a pull request
// (docs/families.md): the task proposes it and the operator merges. Nothing
// is made in the cloud; "Initialize" does that afterwards.
const addEnvironmentKind = "add environment"

// The branch of a proposal: the name of the environment and the task.
const environmentBranch = "aleogr/environment-"

// addEnvironmentInput names the repository, the project it holds and the
// template of the environment: the ready-made ones of decision 18.
type addEnvironmentInput struct {
	Owner    string `json:"owner"`
	Name     string `json:"name"`
	Project  string `json:"project"`
	Template string `json:"template"`
}

// listed finds the list of environments in the project file: where its
// value starts, and where its first element starts and its last one ends,
// counted from there. The file is not rewritten: one thing is put into it.
func listed(file []byte) (start, first, last int, elements []json.RawMessage, err error) {
	d := json.NewDecoder(bytes.NewReader(file))
	if open, err := d.Token(); err != nil || open != json.Delim('{') {
		return 0, 0, 0, nil, errors.New("the project file is not an object")
	}
	var list json.RawMessage
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return 0, 0, 0, nil, err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return 0, 0, 0, nil, err
		}
		if key == "environments" {
			list, start = value, int(d.InputOffset())-len(value)
		}
	}
	if _, err := d.Token(); err != nil {
		return 0, 0, 0, nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return 0, 0, 0, nil, errors.New("there is text after the end of the project file")
	}
	in := json.NewDecoder(bytes.NewReader(list))
	if open, err := in.Token(); err != nil || open != json.Delim('[') {
		return 0, 0, 0, nil, errors.New("the project file has no environments to stand beside")
	}
	for in.More() {
		var element json.RawMessage
		if err := in.Decode(&element); err != nil {
			return 0, 0, 0, nil, err
		}
		last = int(in.InputOffset())
		if len(elements) == 0 {
			first = last - len(element)
		}
		elements = append(elements, element)
	}
	if len(elements) == 0 {
		return 0, 0, 0, nil, errors.New("the project file has no environments to stand beside")
	}
	return start, first, last, elements, nil
}

// withEnvironment returns the project file with one environment more, made
// from a template: `dev` always runs the newest version; `uat` receives
// from the environment that does. Region and database are the ones of the
// environment it stands beside: one cloud and one choice of database for
// the whole project. Everything else in the file stays byte for byte,
// however it was written.
func withEnvironment(file []byte, template string) ([]byte, error) {
	if template != "dev" && template != "uat" {
		return nil, errors.New("not a template of environment: dev or uat")
	}
	start, first, last, list, err := listed(file)
	if err != nil {
		return nil, errors.New("the project file cannot be read: " + err.Error())
	}
	type existing struct {
		Name     string `json:"name"`
		Region   string `json:"region"`
		Versions struct {
			Source string `json:"source"`
		} `json:"versions"`
		Database json.RawMessage `json:"database"`
	}
	var beside *existing
	for _, raw := range list {
		var e existing
		if err := json.Unmarshal(raw, &e); err != nil {
			return nil, errors.New("the project file cannot be read")
		}
		if e.Name == template {
			return nil, errors.New("the project already has the environment " + template)
		}
		// The newest version comes from dev, or from the first environment
		// that always takes it.
		if e.Versions.Source == "latest" && (beside == nil || beside.Versions.Source != "latest" || e.Name == "dev") {
			beside = &e
		} else if beside == nil {
			beside = &e
		}
	}
	var versions any = struct {
		Source string `json:"source"`
	}{"latest"}
	if template == "uat" {
		if beside.Versions.Source != "latest" {
			return nil, errors.New("uat receives its versions from an environment that always runs the newest one, and the project has none")
		}
		versions = struct {
			Source  string `json:"source"`
			From    string `json:"from"`
			Confirm bool   `json:"confirm"`
		}{"promoted", beside.Name, false}
	}
	database := beside.Database
	if len(database) == 0 {
		database = json.RawMessage("null")
	}
	added, err := json.Marshal(struct {
		Name     string          `json:"name"`
		Region   string          `json:"region"`
		Versions any             `json:"versions"`
		Database json.RawMessage `json:"database"`
		Access   string          `json:"access"`
		Address  map[string]any  `json:"address"`
		Alias    bool            `json:"alias"`
		Tenants  []any           `json:"tenants"`
	}{template, beside.Region, versions, database, "closed", map[string]any{"kind": "aleogr"}, false, []any{}})
	if err != nil {
		return nil, err
	}
	// The new environment comes after the last one, set apart as the first
	// one is from the opening of the list, and indented as it is.
	apart := file[start+1 : start+first]
	var text bytes.Buffer
	text.WriteByte(',')
	text.Write(apart)
	if at := bytes.LastIndexByte(apart, '\n'); at >= 0 {
		if err := json.Indent(&text, added, string(apart[at+1:]), "  "); err != nil {
			return nil, err
		}
	} else {
		text.Write(added)
	}
	var out bytes.Buffer
	out.Write(file[:start+last])
	out.Write(text.Bytes())
	out.Write(file[start+last:])
	if problems := project.Check(out.Bytes()); len(problems) > 0 {
		p := problems[0]
		return nil, errors.New("with " + template + " the project file would not be valid: " + p.Where + ": " + p.What)
	}
	return out.Bytes(), nil
}

func (c *connections) addEnvironmentTask() task.Kind {
	reads, writes := task.Need{Vendor: "github"}, task.Need{Vendor: "github", Write: true}
	return task.Kind{Needs: []task.Need{reads, writes}, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in addEnvironmentInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("a new environment takes the repository, the project and the template")
		}
		switch {
		case !accountName.MatchString(in.Owner) || !repositoryName.MatchString(in.Name) || in.Name == "." || in.Name == "..":
			return task.Plan{}, errors.New("not a repository at GitHub")
		case !shortName.MatchString(in.Project):
			return task.Plan{}, errors.New("not the short name of a project")
		case in.Template != "dev" && in.Template != "uat":
			return task.Plan{}, errors.New("not a template of environment: dev or uat")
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
		// written reads the project file of the main line and returns it
		// with the environment added.
		written := func(ctx context.Context, read string) ([]byte, error) {
			file, err := c.GitHub.ProjectFile(ctx, read, in.Owner, in.Name)
			if err != nil {
				return nil, err
			}
			if file == nil {
				return nil, &family.Error{Kind: family.NotFound, Detail: "there is no project file in " + full}
			}
			if len(project.Check(file.Content)) > 0 {
				return nil, &family.Error{Kind: family.Refused, Detail: "the project file is not valid; an environment is added to a valid one"}
			}
			var has struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(file.Content, &has)
			if has.Name != in.Project {
				return nil, &family.Error{Kind: family.Refused, Detail: full + " is not the repository of the project " + in.Project}
			}
			out, err := withEnvironment(file.Content, in.Template)
			if err != nil {
				return nil, &family.Error{Kind: family.Refused, Detail: err.Error()}
			}
			return out, nil
		}
		branch := func(run *task.Run) string { return environmentBranch + in.Template + "-" + run.Task.ID }
		title := "Add the environment " + in.Template

		receives := "it always runs the newest version"
		if in.Template == "uat" {
			receives = "it receives a version when you promote one"
		}
		plan := task.Plan{Name: title, Project: in.Project, Environment: in.Template}
		plan.Before = []task.Line{
			{What: "Write the environment " + in.Template + " in the project file (" + repository.ProjectFilePath + "): " + receives +
				"; closed, under the console's domain; region and database as the environment beside it", Where: "GitHub · " + full + ", a new branch"},
			{What: "Open a pull request to the main line, for you to merge. Nothing is made in the cloud: \"Initialize\" does that, after the merge", Where: "GitHub · " + full},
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
				if err := c.GitHubWrite.Branch(ctx, write, in.Owner, in.Name, branch(run)); err != nil {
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
				done, err := c.GitHubWrite.Commit(ctx, write, in.Owner, in.Name, branch(run), title,
					[]repository.File{{Path: repository.ProjectFilePath, Content: file}})
				if err != nil {
					return task.Result{}, err
				}
				run.SetNote("written", done.Commit)
				return task.Result{Made: []task.Item{{Name: repository.ProjectFilePath, Kind: "file"}}}, nil
			}},
			{Name: "Open the pull request", Vendor: "github", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
				_, write, err := tokens(run)
				if err != nil {
					return task.Result{}, err
				}
				text := "The console proposes one more environment for this project: `" + in.Template + "`, written in `" + repository.ProjectFilePath + "`; " + receives + ".\n\n" +
					"Nothing here changes the cloud. Once this is merged, the console shows the environment as not in the cloud yet, with the button that makes it. You merge."
				made, err := c.GitHubWrite.Propose(ctx, write, in.Owner, in.Name, repository.Proposal{Branch: branch(run), Title: title, Text: text})
				if err != nil {
					return task.Result{}, err
				}
				return task.Result{Made: []task.Item{{Name: "Pull request #" + strconv.Itoa(made.Number), Kind: "pull request", Link: made.Link}}}, nil
			}},
		}
		return plan, nil
	}}
}
