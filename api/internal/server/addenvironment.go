package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"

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

// span is one element of a list in the project file, and where it stands.
type span struct {
	start, end int
	raw        json.RawMessage
}

// elements finds a list of an object in the project file: where the list
// starts and ends, and where each of its elements does, counted from the
// start of the object. The file is not rewritten: one thing is put into it.
func elements(object []byte, key string) (start, end int, all []span, err error) {
	d := json.NewDecoder(bytes.NewReader(object))
	if open, err := d.Token(); err != nil || open != json.Delim('{') {
		return 0, 0, nil, errors.New("the project file is not an object")
	}
	var list json.RawMessage
	for d.More() {
		name, err := d.Token()
		if err != nil {
			return 0, 0, nil, err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return 0, 0, nil, err
		}
		if name == key {
			list, end = value, int(d.InputOffset())
			start = end - len(value)
		}
	}
	if _, err := d.Token(); err != nil {
		return 0, 0, nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return 0, 0, nil, errors.New("there is text after the end of the project file")
	}
	in := json.NewDecoder(bytes.NewReader(list))
	if open, err := in.Token(); err != nil || open != json.Delim('[') {
		return 0, 0, nil, errors.New("it has no list of " + key)
	}
	for in.More() {
		var element json.RawMessage
		if err := in.Decode(&element); err != nil {
			return 0, 0, nil, err
		}
		to := start + int(in.InputOffset())
		all = append(all, span{to - len(element), to, element})
	}
	return start, end, all, nil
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
	start, _, list, err := elements(file, "environments")
	if err != nil {
		return nil, errors.New("the project file cannot be read: " + err.Error())
	}
	if len(list) == 0 {
		return nil, errors.New("the project file has no environments to stand beside")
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
	for _, one := range list {
		var e existing
		if err := json.Unmarshal(one.raw, &e); err != nil {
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
	apart := file[start+1 : list[0].start]
	last := list[len(list)-1].end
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
	out.Write(file[:last])
	out.Write(text.Bytes())
	out.Write(file[last:])
	if problems := project.Check(out.Bytes()); len(problems) > 0 {
		p := problems[0]
		return nil, errors.New("with " + template + " the project file would not be valid: " + p.Where + ": " + p.What)
	}
	return out.Bytes(), nil
}

func (c *connections) addEnvironmentTask() task.Kind {
	return task.Kind{Needs: proposalNeeds, Plan: func(raw json.RawMessage) (task.Plan, error) {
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
		receives := "it always runs the newest version"
		if in.Template == "uat" {
			receives = "it receives a version when you promote one"
		}
		return c.proposal(proposed{
			Owner: in.Owner, Name: in.Name, Project: in.Project, Environment: in.Template,
			Branch: environmentBranch + in.Template,
			Title:  "Add the environment " + in.Template,
			Writes: "Write the environment " + in.Template + " in the project file (" + repository.ProjectFilePath + "): " + receives +
				"; closed, under the console's domain; region and database as the environment beside it",
			After: "\"Initialize\" does that, after the merge",
			Text: "The console proposes one more environment for this project: `" + in.Template + "`, written in `" + repository.ProjectFilePath + "`; " + receives + ".\n\n" +
				"Nothing is made in the cloud by this. Once it is merged, the console shows the environment as not in the cloud yet, with the button that makes it.",
			Change: func(file []byte) ([]byte, error) { return withEnvironment(file, in.Template) },
		}), nil
	}}
}
