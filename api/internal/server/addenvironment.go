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

// addEnvironmentInput names the repository and the project it holds, and
// describes the environment (decision 71).
type addEnvironmentInput struct {
	Owner   string `json:"owner"`
	Name    string `json:"name"`
	Project string `json:"project"`
	// Environment is the name the operator gave it.
	Environment string `json:"environment"`
	Region      string `json:"region"`
	// From names the environment it receives its versions from. Empty: it
	// always runs the newest one.
	From string `json:"from"`
	// Confirm asks for a yes of its own at each promotion.
	Confirm bool `json:"confirm"`
	Alias   bool `json:"alias"`
}

// span is one element of a list in the project file, and where it stands.
type span struct {
	start, end int
	raw        json.RawMessage
}

// member finds the value of a key of an object in the project file, and
// where it stands, counted from the start of the object.
func member(object []byte, key string) (found span, err error) {
	d := json.NewDecoder(bytes.NewReader(object))
	if open, err := d.Token(); err != nil || open != json.Delim('{') {
		return found, errors.New("the project file is not an object")
	}
	for d.More() {
		name, err := d.Token()
		if err != nil {
			return found, err
		}
		var value json.RawMessage
		if err := d.Decode(&value); err != nil {
			return found, err
		}
		if name == key {
			end := int(d.InputOffset())
			found = span{end - len(value), end, value}
		}
	}
	if _, err := d.Token(); err != nil {
		return found, err
	}
	if _, err := d.Token(); err != io.EOF {
		return found, errors.New("there is text after the end of the project file")
	}
	return found, nil
}

// elements finds a list of an object in the project file: where the list
// starts and ends, and where each of its elements does, counted from the
// start of the object. The file is not rewritten: one thing is put into it.
func elements(object []byte, key string) (start, end int, all []span, err error) {
	list, err := member(object, key)
	if err != nil {
		return 0, 0, nil, err
	}
	start, end = list.start, list.end
	in := json.NewDecoder(bytes.NewReader(list.raw))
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

// withEnvironment returns the project file with one environment more, as it
// was asked: closed, under the console's domain and, when the project has a
// database, in the shared instance. Everything else in the file stays byte
// for byte, however it was written.
func withEnvironment(file []byte, in addEnvironmentInput) ([]byte, error) {
	start, _, list, err := elements(file, "environments")
	if err != nil {
		return nil, errors.New("the project file cannot be read: " + err.Error())
	}
	if len(list) == 0 {
		return nil, errors.New("the project file has no environments: the project is on its way out")
	}
	for _, one := range list {
		var e struct {
			Name string `json:"name"`
		}
		if err := json.Unmarshal(one.raw, &e); err != nil {
			return nil, errors.New("the project file cannot be read")
		}
		if e.Name == in.Environment {
			return nil, errors.New("the project already has the environment " + in.Environment)
		}
	}
	var whole struct {
		Database *struct{} `json:"database"`
	}
	if err := json.Unmarshal(file, &whole); err != nil {
		return nil, errors.New("the project file cannot be read")
	}
	var database any
	if whole.Database != nil {
		// A region does not change once written, and the shared instance has
		// a place in one only (docs/facts.md).
		if in.Region != platformRegion {
			return nil, errors.New("the shared instance is in " + platformRegion + ", and an environment that uses it runs in the same region")
		}
		database = map[string]string{"instance": "shared"}
	}
	var versions any = map[string]string{"source": "latest"}
	if in.From != "" {
		versions = struct {
			Source  string `json:"source"`
			From    string `json:"from"`
			Confirm bool   `json:"confirm"`
		}{"promoted", in.From, in.Confirm}
	}
	added, err := json.Marshal(struct {
		Name     string         `json:"name"`
		Region   string         `json:"region"`
		Versions any            `json:"versions"`
		Database any            `json:"database"`
		Access   string         `json:"access"`
		Address  map[string]any `json:"address"`
		Alias    bool           `json:"alias"`
		Tenants  []any          `json:"tenants"`
	}{in.Environment, in.Region, versions, database, "closed", map[string]any{"kind": "aleogr"}, in.Alias, []any{}})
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
		return nil, errors.New("with " + in.Environment + " the project file would not be valid: " + p.Where + ": " + p.What)
	}
	return out.Bytes(), nil
}

func (c *connections) addEnvironmentTask() task.Kind {
	return task.Kind{Needs: proposalNeeds, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in addEnvironmentInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("a new environment takes the repository, the project, its name and its properties")
		}
		switch {
		case !accountName.MatchString(in.Owner) || !repositoryName.MatchString(in.Name) || in.Name == "." || in.Name == "..":
			return task.Plan{}, errors.New("not a repository at GitHub")
		case !shortName.MatchString(in.Project):
			return task.Plan{}, errors.New("not the short name of a project")
		case in.Environment == "prd":
			return task.Plan{}, errors.New("prd comes with \"Launch\": it is where the customers are")
		case !shortName.MatchString(in.Environment) || in.Environment == "shared" || in.Environment == "aleogr" || in.Environment == "remove":
			return task.Plan{}, errors.New("not the name of an environment: 3 to 14 lowercase letters and digits, starting with a letter, and never shared, aleogr or remove")
		case !regionName.MatchString(in.Region):
			return task.Plan{}, errors.New("not a region of the cloud")
		case in.From != "" && !shortName.MatchString(in.From):
			return task.Plan{}, errors.New("not the name of the environment the versions come from")
		case in.From == in.Environment:
			return task.Plan{}, errors.New("an environment does not receive versions from itself")
		case in.From == "" && in.Confirm:
			return task.Plan{}, errors.New("an environment that always runs the newest version has nothing to ask before")
		}
		receives := "it always runs the newest version"
		if in.From != "" {
			receives = "it receives a version when you promote one from " + in.From
			if in.Confirm {
				receives += ", and asks for a yes of its own"
			}
		}
		if in.Alias {
			receives += "; the clean alias is marked for it"
		}
		return c.proposal(proposed{
			Owner: in.Owner, Name: in.Name, Project: in.Project, Environment: in.Environment,
			Branch: environmentBranch + in.Environment,
			Title:  "Add the environment " + in.Environment,
			Writes: "Write the environment " + in.Environment + " in the project file (" + repository.ProjectFilePath + "): in " + in.Region + "; " + receives +
				"; closed, under the console's domain",
			After: "\"Initialize\" does that, after the merge",
			Text: "The console proposes one more environment for this project: `" + in.Environment + "`, written in `" + repository.ProjectFilePath + "`, in " + in.Region + "; " + receives + ".\n\n" +
				"Nothing is made in the cloud by this. Once it is merged, the console shows the environment as not in the cloud yet, with the button that makes it.",
			Change: func(file []byte) ([]byte, error) { return withEnvironment(file, in) },
		}), nil
	}}
}
