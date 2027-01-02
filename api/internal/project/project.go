// Package project knows the project file, .aleogr/project.json: it tells
// whether a file follows the design and, when it does not, why.
package project

import (
	"bytes"
	"encoding/json"
	"io"
	"strconv"
	"strings"
)

// Problem is one reason a project file is not valid.
type Problem struct {
	Where string `json:"where"` // the place in the file, for example environments[0].name; empty: the file itself
	What  string `json:"what"`  // what is wrong there, in plain words
}

// Check tells every problem of a project file. None: the file is valid.
// The schema comes first; the rules it cannot express are checked only on a
// file the schema accepts.
func Check(raw []byte) []Problem {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	if err := d.Decode(&v); err != nil {
		return []Problem{{What: "the file is not valid JSON: " + err.Error()}}
	}
	if _, err := d.Token(); err != io.EOF {
		return []Problem{{What: "the file is not valid JSON: there is text after the end"}}
	}
	if found := schema.check(v, ""); len(found) > 0 {
		out := make([]Problem, len(found))
		for i, p := range found {
			out[i] = p.Problem
		}
		return out
	}
	var f file
	if err := json.Unmarshal(raw, &f); err != nil {
		return []Problem{{What: "the file cannot be read: " + err.Error()}}
	}
	return f.check()
}

// file holds the parts of a project file the rules below look at.
type file struct {
	Name       string `json:"name"`
	Components []struct {
		Name    string `json:"name"`
		Path    string `json:"path"`
		Address string `json:"address"`
	} `json:"components"`
	Environments []struct {
		Name     string `json:"name"`
		Versions struct {
			Source  string `json:"source"`
			From    string `json:"from"`
			Confirm bool   `json:"confirm"`
		} `json:"versions"`
		Address struct {
			Domain string `json:"domain"`
		} `json:"address"`
		Access    string `json:"access"`
		Instances *int   `json:"instances"`
		Alias     bool   `json:"alias"`
		Tenants   []struct {
			Name string `json:"name"`
		} `json:"tenants"`
	} `json:"environments"`
}

// maxProjectAndEnvironment is how long the two names may be together: the
// name of the box in the cloud is limited (docs/naming.md).
const maxProjectAndEnvironment = 17

// check applies the rules the schema cannot express
// (docs/project-config.md).
func (f *file) check() []Problem {
	var out []Problem
	say := func(where, what string) { out = append(out, Problem{Where: where, What: what}) }
	at := func(list string, i int, key string) string { return list + "[" + strconv.Itoa(i) + "]." + key }

	components := map[string]bool{}
	main := false
	for i, c := range f.Components {
		if components[c.Name] {
			say(at("components", i, "name"), strconv.Quote(c.Name)+" is already the name of another component")
		}
		components[c.Name] = true
		if c.Address == "main" {
			if main {
				say(at("components", i, "address"), "only one component may have the address \"main\"")
			}
			main = true
		}
		for j, other := range f.Components {
			switch {
			case i == j:
			case c.Path == other.Path:
				if j < i {
					say(at("components", i, "path"), strconv.Quote(c.Path)+" is also the folder of component "+strconv.Quote(other.Name))
				}
			case other.Path == "." || strings.HasPrefix(c.Path, other.Path+"/"):
				say(at("components", i, "path"), strconv.Quote(c.Path)+" is inside the folder of component "+strconv.Quote(other.Name))
			}
		}
	}

	environments := map[string]int{}
	for i, e := range f.Environments {
		if _, has := environments[e.Name]; !has {
			environments[e.Name] = i
		}
	}
	// Every name of the project that is not of an environment: none of them
	// may be one, so that no address and no screen reads two ways.
	taken := map[string]string{f.Name: "the project"}
	for _, c := range f.Components {
		taken[c.Name] = "a component"
	}
	for _, e := range f.Environments {
		for _, t := range e.Tenants {
			if taken[t.Name] == "" {
				taken[t.Name] = "a tenant"
			}
		}
	}
	alias := false
	domains := map[string]string{}
	for i, e := range f.Environments {
		if environments[e.Name] != i {
			say(at("environments", i, "name"), strconv.Quote(e.Name)+" is already the name of another environment")
		}
		if of := taken[e.Name]; of != "" {
			say(at("environments", i, "name"), strconv.Quote(e.Name)+" is also the name of "+of)
		}
		if e.Name == "prd" && (e.Versions.Source != "promoted" || !e.Versions.Confirm) {
			say(at("environments", i, "versions"), "prd receives only promoted versions, each with its own yes")
		}
		if e.Instances != nil && e.Access != "open" {
			say(at("environments", i, "instances"), "only an open environment says how many instances it has at most")
		}
		if len(f.Name)+len(e.Name) > maxProjectAndEnvironment {
			say(at("environments", i, "name"), "project name plus environment name have more than "+
				strconv.Itoa(maxProjectAndEnvironment)+" characters together")
		}
		if e.Versions.Source == "promoted" {
			where := at("environments", i, "versions.from")
			if _, has := environments[e.Versions.From]; !has {
				say(where, strconv.Quote(e.Versions.From)+" is not an environment of this project")
			} else if f.firstOfALoop(i, environments) {
				say(where, "the promotions make a loop: "+strings.Join(f.chain(i, environments), " from "))
			}
		}
		if e.Alias {
			if alias {
				say(at("environments", i, "alias"), "only one environment may have the alias")
			}
			alias = true
		}
		if d := strings.ToLower(e.Address.Domain); d != "" {
			if other, has := domains[d]; has {
				say(at("environments", i, "address.domain"), strconv.Quote(e.Address.Domain)+" is also the domain of environment "+strconv.Quote(other))
			} else {
				domains[d] = e.Name
			}
		}
		tenants := map[string]bool{}
		for j, t := range e.Tenants {
			where := at("environments", i, "tenants["+strconv.Itoa(j)+"].name")
			if tenants[t.Name] {
				say(where, strconv.Quote(t.Name)+" is already the name of another tenant of this environment")
			}
			tenants[t.Name] = true
			if components[t.Name] {
				say(where, strconv.Quote(t.Name)+" is the name of a component of the project")
			}
		}
	}
	return out
}

// chain follows where environment i receives versions from, until it comes
// back to i or stops. It returns the names walked, starting and, in a loop,
// ending with i.
func (f *file) chain(i int, environments map[string]int) []string {
	names := []string{f.Environments[i].Name}
	for at, steps := i, 0; steps <= len(f.Environments); steps++ {
		e := f.Environments[at]
		next, has := environments[e.Versions.From]
		if e.Versions.Source != "promoted" || !has {
			return names
		}
		names = append(names, f.Environments[next].Name)
		if next == i {
			return names
		}
		at = next
	}
	return names
}

// firstOfALoop tells whether environment i receives versions, in the end,
// from itself, and is the first environment of that loop in the file: a loop
// is told once.
func (f *file) firstOfALoop(i int, environments map[string]int) bool {
	names := f.chain(i, environments)
	if len(names) < 2 || names[len(names)-1] != names[0] {
		return false
	}
	for _, name := range names {
		if environments[name] < i {
			return false
		}
	}
	return true
}
