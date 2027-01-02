package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/aleogr/aleogr/api/internal/automation"
	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
	"github.com/aleogr/aleogr/api/internal/task"
)

// "Change" of an environment (docs/layout.md, "Changing"): where its
// versions come from, whether each asks for a yes, and the clean alias. Like
// every change of the project file it goes by a pull request, and nothing is
// done in the cloud. The name and the region never change.
const (
	changeEnvironmentKind   = "change environment"
	changeEnvironmentBranch = "aleogr/change-environment-"
)

// environmentProperties is what of an environment can change.
type environmentProperties struct {
	// From names the environment it receives its versions from. Empty: it
	// always runs the newest one.
	From    string `json:"from"`
	Confirm bool   `json:"confirm"`
	Alias   bool   `json:"alias"`
}

// changeEnvironmentInput names the environment, and says what the screen
// showed of it and what is asked.
type changeEnvironmentInput struct {
	environmentInput
	Was  environmentProperties `json:"was"`
	Will environmentProperties `json:"will"`
}

// changedEnvironment returns the project file with the properties of one
// environment changed. What is not asked to change stays byte for byte, and
// what is, is written the way it was: on one line, or on many.
func changedEnvironment(file []byte, environment string, was, will environmentProperties) ([]byte, error) {
	_, _, environments, err := elements(file, "environments")
	if err != nil {
		return nil, errors.New("the project file cannot be read: " + err.Error())
	}
	for _, e := range environments {
		var has struct {
			Name     string `json:"name"`
			Versions struct {
				From    string `json:"from"`
				Confirm bool   `json:"confirm"`
			} `json:"versions"`
			Alias bool `json:"alias"`
		}
		if json.Unmarshal(e.raw, &has) != nil || has.Name != environment {
			continue
		}
		if (environmentProperties{has.Versions.From, has.Versions.Confirm, has.Alias}) != was {
			return nil, errors.New("the project file changed since this was shown: " + environment + " is not what was shown. Nothing was written; start again from its screen")
		}
		versions, err := member(e.raw, "versions")
		if err != nil {
			return nil, errors.New("the project file cannot be read: " + err.Error())
		}
		alias, err := member(e.raw, "alias")
		if err != nil || alias.raw == nil || versions.raw == nil {
			return nil, errors.New("the project file cannot be read")
		}
		type change struct {
			at   span
			text []byte
		}
		var changes []change
		switch {
		case was.From != "" && will.From != "":
			// Only the values that change, where they are.
			for key, text := range map[string]string{"from": strconv.Quote(will.From), "confirm": strconv.FormatBool(will.Confirm)} {
				value, err := member(versions.raw, key)
				if err != nil || value.raw == nil {
					return nil, errors.New("the project file cannot be read")
				}
				value.start, value.end = versions.start+value.start, versions.start+value.end
				changes = append(changes, change{value, []byte(text)})
			}
		case was.From != will.From:
			changes = append(changes, change{versions, versionsLike(versions.raw, will)})
		}
		if was.Alias != will.Alias {
			changes = append(changes, change{alias, strconv.AppendBool(nil, will.Alias)})
		}
		// From the end to the start: what is before keeps its place.
		slices.SortFunc(changes, func(a, b change) int { return b.at.start - a.at.start })
		out := slices.Clone(file)
		for _, c := range changes {
			out = slices.Concat(out[:e.start+c.at.start], c.text, out[e.start+c.at.end:])
		}
		if problems := project.Check(out); len(problems) > 0 {
			p := problems[0]
			return nil, errors.New("with this change the project file would not be valid: " + p.Where + ": " + p.What)
		}
		return out, nil
	}
	return nil, errors.New("the project no longer has the environment " + environment)
}

// versionsLike writes how an environment receives versions, in the shape of
// what it takes the place of.
func versionsLike(was []byte, will environmentProperties) []byte {
	keys := []string{`"source"`}
	values := []string{`"latest"`}
	if will.From != "" {
		keys = []string{`"source"`, `"from"`, `"confirm"`}
		values = []string{`"promoted"`, strconv.Quote(will.From), strconv.FormatBool(will.Confirm)}
	}
	open, between, close, colon := "{", ",", "}", ":"
	if bytes.Contains(was, []byte(`": `)) || bytes.Contains(was, []byte("\":\t")) {
		between, colon = ", ", ": "
	}
	if bytes.IndexByte(was, '\n') >= 0 {
		// The opening and the closing, with the indentation they had.
		first := bytes.IndexByte(was, '"')
		last := bytes.LastIndexByte(was, '\n')
		open, close = string(was[:first]), string(was[last:])
		between = "," + string(was[bytes.LastIndexByte(was[:first], '\n'):first])
		if bytes.IndexByte(was[:first], '\n') < 0 {
			between = ", "
		}
	}
	lines := make([]string, len(keys))
	for i := range keys {
		lines[i] = keys[i] + colon + values[i]
	}
	return []byte(open + strings.Join(lines, between) + close)
}

func (c *connections) changeEnvironmentTask() task.Kind {
	return task.Kind{Needs: proposalNeeds, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in changeEnvironmentInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("a change takes the repository, the project, the environment, what it is and what it will be")
		}
		if err := in.wrong(); err != nil {
			return task.Plan{}, err
		}
		name, was, will := in.Environment, in.Was, in.Will
		switch {
		case was == will:
			return task.Plan{}, errors.New("nothing changes: this is how " + name + " is already")
		case will.From != "" && !shortName.MatchString(will.From):
			return task.Plan{}, errors.New("not the name of the environment the versions come from")
		case will.From == name:
			return task.Plan{}, errors.New("an environment does not receive versions from itself")
		case name == "prd" && (will.From == "" || !will.Confirm):
			return task.Plan{}, errors.New("prd receives only promoted versions, each with its own yes")
		case will.From == "" && will.Confirm:
			return task.Plan{}, errors.New("an environment that always runs the newest version has nothing to ask before")
		}
		publish := automation.PublishPath(name)
		// What it will be, and what of that the file alone does not do.
		var says []string
		cloud := "Nothing changes in the cloud by this"
		properties := 0
		writes := ""
		switch {
		case was.From != will.From && will.From == "":
			says = append(says, "it always runs the newest version")
			properties++
			cloud += ": the version that runs goes on running. After the merge, \"Initialize\" or \"Initialize again\" on the screen of " + name +
				" lets the automation publish to it, and \"Automation\", on the screen of the project, proposes what publishes"
		case was.From != will.From:
			says = append(says, "it receives a version when you promote one from "+will.From)
			properties++
			if was.From == "" {
				writes = ". The workflow that publishes to it leaves, if there is one (" + publish + ")"
				cloud += ": the version that runs goes on running, until you promote another"
			}
		}
		if was.Confirm != will.Confirm && will.From != "" {
			if will.Confirm {
				says = append(says, "each promotion to it asks for a yes of its own")
			} else {
				says = append(says, "a promotion to it asks for no yes of its own")
			}
			properties++
		}
		if was.Alias != will.Alias {
			properties++
			if will.Alias {
				says = append(says, "the clean alias is marked for it")
				cloud += ". After the merge, \"Apply the change\", on the screen of " + name + ", makes the address of the clean alias"
			} else {
				says = append(says, "the clean alias is no longer marked for it")
				cloud += ". After the merge, \"Apply the change\", on the screen of " + name + ", takes the address of the clean alias off"
			}
		}
		count := strconv.Itoa(properties) + " properties"
		if properties == 1 {
			count = "1 property"
		}
		said := strings.Join(says, "; ")
		p := proposed{
			Owner: in.Owner, Name: in.Name, Project: in.Project, Environment: name,
			Branch: changeEnvironmentBranch + name,
			Title:  "Change the environment " + name,
			Writes: "Change " + count + " of " + name + " in the project file (" + repository.ProjectFilePath + "): " + said + writes,
			Cloud:  cloud,
			Text: "The console proposes a change of the environment `" + name + "` in `" + repository.ProjectFilePath + "`: " + said + writes + ".\n\n" +
				cloud + ".",
			Change: func(file []byte) ([]byte, error) { return changedEnvironment(file, name, was, will) },
		}
		if was.From == "" && will.From != "" {
			p.Also = func(context.Context, *task.Run, string, []byte) ([]repository.File, error) {
				return []repository.File{{Path: publish, Gone: true}}, nil
			}
		}
		return c.proposal(p), nil
	}}
}
