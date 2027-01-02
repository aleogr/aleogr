package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/aleogr/aleogr/api/internal/automation"
	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
	"github.com/aleogr/aleogr/api/internal/task"
)

// "Add component" and "Change" of a component (docs/layout.md, "Changing"):
// both are only written in the project file, by a pull request, and nothing
// is done in the cloud. The name, the kind and the folder never change.
const (
	addComponentKind      = "add component"
	addComponentBranch    = "aleogr/component-"
	changeComponentKind   = "change component"
	changeComponentBranch = "aleogr/change-component-"
)

var (
	goVersion  = regexp.MustCompile(`^[0-9]{1,3}(\.[0-9]{1,3}){1,2}$`)
	folderName = regexp.MustCompile(`^(\.|[A-Za-z0-9_-][A-Za-z0-9._-]*(/[A-Za-z0-9_-][A-Za-z0-9._-]*)*)$`)
)

// componentProperties is what of a component can change. Each kind has some
// of them, and leaves the others empty.
type componentProperties struct {
	Version  string `json:"version"` // of Go; a static site has none
	Address  string `json:"address"` // main, path, host or none; a job has none
	Public   bool   `json:"public"`
	Database bool   `json:"database"`
	// Schedule is when a job starts by itself. Empty: only on demand.
	Schedule string `json:"schedule"`
}

// wrong tells what of the properties the kind cannot have.
func (p componentProperties) wrong(kind string) error {
	switch {
	case !slices.Contains([]string{"service", "job", "static"}, kind):
		return errors.New("the kind of a component is a service, a job or a static site")
	case kind == "static" && (p.Version != "" || p.Database):
		return errors.New("a static site has no program, and so no version of Go and no database")
	case kind != "static" && !goVersion.MatchString(p.Version):
		return errors.New("not a version of Go: it is written like 1.24")
	case kind == "job" && (p.Address != "" || p.Public):
		return errors.New("a job has no address, and is not open to anyone")
	case kind == "static" && !slices.Contains([]string{"main", "path", "host"}, p.Address),
		kind == "service" && !slices.Contains([]string{"main", "path", "host", "none"}, p.Address):
		return errors.New("not an address of a component")
	case kind != "job" && p.Schedule != "":
		return errors.New("only a job starts by itself: a " + kind + " has no schedule")
	case strings.TrimSpace(p.Schedule) != p.Schedule || len(p.Schedule) > 100 || strings.ContainsAny(p.Schedule, "\n\r\t`\"\\"):
		return errors.New("not a schedule: it is a cron expression, such as 0 3 * * *")
	}
	return nil
}

// newComponent is a component as the operator describes it.
type newComponent struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	Path string `json:"path"`
	componentProperties
}

// componentOf reads a component of the project file.
func componentOf(raw []byte) newComponent {
	var has struct {
		Name, Kind, Path, Version, Address, Database string
		Public                                       bool
		Schedule                                     *string
	}
	_ = json.Unmarshal(raw, &has)
	c := newComponent{has.Name, has.Kind, has.Path, componentProperties{Version: has.Version, Address: has.Address, Public: has.Public, Database: has.Database == "project"}}
	if has.Schedule != nil {
		c.Schedule = *has.Schedule
	}
	return c
}

// values are the properties of a kind, in the order and the way the project
// file writes them (docs/project-config.md).
func (p componentProperties) values(kind string) [][2]string {
	text := func(v string) string {
		out, _ := json.Marshal(v)
		return string(out)
	}
	database := `"none"`
	if p.Database {
		database = `"project"`
	}
	schedule := "null"
	if p.Schedule != "" {
		schedule = text(p.Schedule)
	}
	public := strconv.FormatBool(p.Public)
	switch kind {
	case "static":
		return [][2]string{{"address", text(p.Address)}, {"public", public}}
	case "job":
		return [][2]string{{"version", text(p.Version)}, {"schedule", schedule}, {"database", database}}
	}
	return [][2]string{{"version", text(p.Version)}, {"address", text(p.Address)}, {"database", database}, {"public", public}}
}

// hasDatabase tells whether the project has one for its components to use.
func hasDatabase(file []byte) bool {
	var whole struct {
		Database *struct{} `json:"database"`
	}
	return json.Unmarshal(file, &whole) == nil && whole.Database != nil
}

var errNoDatabase = errors.New("the project has no database for a component to use")

// spaced writes compact JSON in one line, as a person does: with a space
// after each colon and comma and, when asked, inside the braces.
func spaced(compact []byte, braces bool) []byte {
	var out []byte
	text, after := false, false
	for i, b := range compact {
		if text {
			out = append(out, b)
			text, after = after || b != '"', b == '\\' && !after
			continue
		}
		if b == '}' && braces && compact[i-1] != '{' {
			out = append(out, ' ')
		}
		out = append(out, b)
		text = b == '"'
		if b == ':' || b == ',' || (b == '{' && braces && compact[i+1] != '}') {
			out = append(out, ' ')
		}
	}
	return out
}

// withElement puts one more element at the end of a list of the project
// file, set apart as the first one is from the opening of the list and
// written in one line or in several as it is. The rest stays byte for byte.
func withElement(file []byte, start int, list []span, added []byte) ([]byte, error) {
	apart := file[start+1 : list[0].start]
	// Each element in a line of its own. A file with no lines at all stays so.
	flat := bytes.ContainsRune(apart, '\n') && !bytes.ContainsRune(list[0].raw, '\n')
	last := list[len(list)-1].end
	var text bytes.Buffer
	text.WriteByte(',')
	text.Write(apart)
	if at := bytes.LastIndexByte(apart, '\n'); flat {
		text.Write(spaced(added, bytes.HasPrefix(list[0].raw, []byte("{ "))))
	} else if at >= 0 {
		if err := json.Indent(&text, added, string(apart[at+1:]), "  "); err != nil {
			return nil, err
		}
	} else {
		text.Write(added)
	}
	return slices.Concat(file[:last], text.Bytes(), file[last:]), nil
}

// withComponent returns the project file with one component more, the last.
func withComponent(file []byte, c newComponent) ([]byte, error) {
	start, _, list, err := elements(file, "components")
	if err != nil || len(list) == 0 {
		return nil, errors.New("the project file cannot be read")
	}
	for _, one := range list {
		if componentOf(one.raw).Name == c.Name {
			return nil, errors.New("the project already has the component " + c.Name)
		}
	}
	if c.Database && !hasDatabase(file) {
		return nil, errNoDatabase
	}
	name, _ := json.Marshal(c.Name)
	path, _ := json.Marshal(c.Path)
	parts := []string{`"name":` + string(name), `"kind":"` + c.Kind + `"`}
	if c.Kind != "static" {
		parts = append(parts, `"stack":"go"`)
	} else {
		parts = append(parts, `"path":`+string(path))
	}
	for _, v := range c.values(c.Kind) {
		parts = append(parts, `"`+v[0]+`":`+v[1])
		if v[0] == "version" {
			parts = append(parts, `"path":`+string(path))
		}
	}
	out, err := withElement(file, start, list, []byte("{"+strings.Join(parts, ",")+"}"))
	if err != nil {
		return nil, err
	}
	if problems := project.Check(out); len(problems) > 0 {
		p := problems[0]
		return nil, errors.New("with " + c.Name + " the project file would not be valid: " + p.Where + ": " + p.What)
	}
	return out, nil
}

// changedComponent returns the project file with the properties of one
// component changed. Everything else stays byte for byte.
func changedComponent(file []byte, component, kind string, was, will componentProperties) ([]byte, error) {
	_, _, list, err := elements(file, "components")
	if err != nil {
		return nil, errors.New("the project file cannot be read: " + err.Error())
	}
	answers := func(address string) bool { return address == "main" || address == "path" }
	at, others := -1, 0
	for i, one := range list {
		if has := componentOf(one.raw); has.Name == component {
			at = i
		} else if answers(has.Address) {
			others++
		}
	}
	if at < 0 {
		return nil, errors.New("the project no longer has the component " + component)
	}
	switch has := componentOf(list[at].raw); {
	case has.Kind != kind:
		return nil, errors.New(component + " is not a " + kind + " in the project file")
	case has.componentProperties != was:
		return nil, errors.New("the project file changed since this was shown: " + component + " is not what was shown. Nothing was written; start again from the project")
	case will.Database && !was.Database && !hasDatabase(file):
		return nil, errNoDatabase
	case answers(was.Address) && !answers(will.Address) && others == 0:
		return nil, errors.New("only " + component + " answers at the address of the environments, and without it the address leads nowhere: put another one there first")
	}
	out := slices.Clone(list[at].raw)
	before := was.values(kind)
	for i, v := range will.values(kind) {
		if v == before[i] {
			continue
		}
		value, err := member(out, v[0])
		if err != nil || value.raw == nil {
			return nil, errors.New("the project file cannot be read")
		}
		out = slices.Concat(out[:value.start], []byte(v[1]), out[value.end:])
	}
	out = slices.Concat(file[:list[at].start], out, file[list[at].end:])
	if problems := project.Check(out); len(problems) > 0 {
		p := problems[0]
		return nil, errors.New("with this change the project file would not be valid: " + p.Where + ": " + p.What)
	}
	return out, nil
}

type addComponentInput struct {
	Owner     string       `json:"owner"`
	Name      string       `json:"name"`
	Project   string       `json:"project"`
	Component newComponent `json:"component"`
}

func (c *connections) addComponentTask() task.Kind {
	return task.Kind{Needs: proposalNeeds, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in addComponentInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("a new component takes the repository, the project, its name and its properties")
		}
		made := in.Component
		if err := (componentInput{in.Owner, in.Name, in.Project, "abc"}).wrong(); err != nil {
			return task.Plan{}, err
		}
		if !shortName.MatchString(made.Name) || made.Name == "dev" || made.Name == "prd" {
			return task.Plan{}, errors.New("not the name of a component: 3 to 14 lowercase letters and digits, starting with a letter, and never dev or prd")
		}
		if err := made.wrong(made.Kind); err != nil {
			return task.Plan{}, err
		}
		if len(made.Path) > 100 || !folderName.MatchString(made.Path) {
			return task.Plan{}, errors.New("not a folder of the repository")
		}
		is := map[string]string{"service": "a service", "job": "a job", "static": "a static site"}[made.Kind]
		says := strings.Join(slices.Concat([]string{is}, made.says(componentProperties{})), "; ")
		first := "its first files go in the folder " + made.Path + ", if it has no Dockerfile yet; no file of the project is written over"
		return c.proposal(proposed{
			Owner: in.Owner, Name: in.Name, Project: in.Project,
			Branch: addComponentBranch + made.Name,
			Title:  "Add the component " + made.Name,
			Writes: "Write the component " + made.Name + " in the project file (" + repository.ProjectFilePath + "): " + says + ". With it, its tests (" + automation.TestsPath + "), and " + first,
			Step:   "Write the files in the branch",
			After: "after the merge, \"Apply the change\", on the screen of each environment, makes it there, with its cost shown first. " +
				"Only then \"Automation\", on the screen of the project, proposes what publishes it",
			Text: "The console proposes one more component for this project: `" + made.Name + "`, written in `" + repository.ProjectFilePath + "`: " + says + ".\n\n" +
				"It comes with its tests, and " + first + ". They are a start: the code is the project's.\n\n" +
				"Nothing is made in the cloud by this, and nothing publishes the component yet.",
			Change: func(file []byte) ([]byte, error) { return withComponent(file, made) },
			Also: func(ctx context.Context, _ *task.Run, read string, file []byte) ([]repository.File, error) {
				// Without the cloud, what publishes is left out.
				laid, err := c.layOf(ctx, read, in.Owner, in.Name, file, nil)
				if err != nil {
					return nil, err
				}
				out := laid.workflows()
				for _, f := range laid.Write {
					if strings.HasPrefix(f.Path, made.Path+"/") {
						out = append(out, repository.File{Path: f.Path, Content: f.Content})
					}
				}
				return out, nil
			},
		}), nil
	}}
}

// says tells, in words, each property that is not as it was.
func (p componentProperties) says(was componentProperties) []string {
	var out []string
	if p.Version != was.Version {
		out = append(out, "the version of Go is "+p.Version)
	}
	if p.Address != was.Address {
		out = append(out, map[string]string{"main": "it answers at the main address", "path": "it answers at the main address, under its name",
			"host": "it answers at an address of its own", "none": "it has no address"}[p.Address])
	}
	if p.Public != was.Public {
		if p.Public {
			out = append(out, "it is open to anyone")
		} else {
			out = append(out, "it is no longer open to anyone")
		}
	}
	if p.Database != was.Database {
		if p.Database {
			out = append(out, "it uses the database of the project")
		} else {
			out = append(out, "it no longer uses the database")
		}
	}
	if p.Schedule != was.Schedule {
		if p.Schedule != "" {
			out = append(out, "it starts by itself at "+p.Schedule+" (UTC)")
		} else {
			out = append(out, "it starts only on demand")
		}
	}
	return out
}

type changeComponentInput struct {
	componentInput
	// Kind is what the screen showed: it never changes.
	Kind string              `json:"kind"`
	Was  componentProperties `json:"was"`
	Will componentProperties `json:"will"`
}

func (c *connections) changeComponentTask() task.Kind {
	return task.Kind{Needs: proposalNeeds, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in changeComponentInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("a change takes the repository, the project, the component, what it is and what it will be")
		}
		if err := in.wrong(); err != nil {
			return task.Plan{}, err
		}
		if in.Was == in.Will {
			return task.Plan{}, errors.New("nothing changes: this is how " + in.Component + " is already")
		}
		if err := in.Will.wrong(in.Kind); err != nil {
			return task.Plan{}, err
		}
		changes := in.Will.says(in.Was)
		count := strconv.Itoa(len(changes)) + " properties"
		if len(changes) == 1 {
			count = "1 property"
		}
		said := strings.Join(changes, "; ")
		cloud := "Nothing changes in the cloud by this: what runs there goes on as it is"
		if was, will := in.Was, in.Will; was.Address != will.Address || was.Database != will.Database || was.Schedule != will.Schedule {
			cloud += ". After the merge, \"Apply the change\", on the screen of each environment, takes it there, with its cost shown first"
		}
		if in.Will.Public && !in.Was.Public {
			cloud += ". It stays closed until the project is launched"
		}
		if in.Will.Version != in.Was.Version {
			cloud += ". The code names its own version of Go, in go.mod and in the Dockerfile: change it there too"
		}
		return c.proposal(proposed{
			Owner: in.Owner, Name: in.Name, Project: in.Project,
			Branch: changeComponentBranch + in.Component,
			Title:  "Change the component " + in.Component,
			Writes: "Change " + count + " of " + in.Component + " in the project file (" + repository.ProjectFilePath + "): " + said,
			Cloud:  cloud,
			Text:   "The console proposes a change of the component `" + in.Component + "` in `" + repository.ProjectFilePath + "`: " + said + ".\n\n" + cloud + ".",
			Change: func(file []byte) ([]byte, error) {
				return changedComponent(file, in.Component, in.Kind, in.Was, in.Will)
			},
		}), nil
	}}
}
