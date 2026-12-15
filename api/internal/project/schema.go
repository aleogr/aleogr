package project

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The schema is the one of the design, docs/project.schema.json. A copy
// lives here because the service is built from this folder alone; a test
// fails when the two differ.
//
//go:embed project.schema.json
var schemaFile []byte

var schema = func() *rule {
	r, err := compile(schemaFile)
	if err != nil {
		panic("project schema: " + err.Error())
	}
	return r
}()

// rule is one node of a JSON Schema. Only the rules the project schema uses
// are known; compile refuses any other, so that none is skipped in silence.
type rule struct {
	Description string           `json:"description"`
	Ref         string           `json:"$ref"`
	Defs        map[string]*rule `json:"$defs"`

	Type       types            `json:"type"`
	Const      *json.RawMessage `json:"const"`
	Enum       []any            `json:"enum"`
	Pattern    string           `json:"pattern"`
	Format     string           `json:"format"`
	MinLength  *int             `json:"minLength"`
	MaxLength  *int             `json:"maxLength"`
	Properties map[string]*rule `json:"properties"`
	Required   []string         `json:"required"`
	Additional *bool            `json:"additionalProperties"`
	Items      *rule            `json:"items"`
	MinItems   *int             `json:"minItems"`
	Unique     bool             `json:"uniqueItems"`

	AllOf []*rule `json:"allOf"`
	OneOf []*rule `json:"oneOf"`
	Not   *rule   `json:"not"`
	If    *rule   `json:"if"`
	Then  *rule   `json:"then"`
	Else  *rule   `json:"else"`

	// Notes that decide nothing.
	Schema string `json:"$schema"`
	Title  string `json:"title"`

	pattern *regexp.Regexp
	target  *rule // what $ref points to
	value   any   // what const holds
}

// types is the "type" rule: one name or a list of names.
type types []string

func (t *types) UnmarshalJSON(b []byte) error {
	var one string
	if json.Unmarshal(b, &one) == nil {
		*t = types{one}
		return nil
	}
	return json.Unmarshal(b, (*[]string)(t))
}

func compile(raw []byte) (*rule, error) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	d.UseNumber()
	root := &rule{}
	if err := d.Decode(root); err != nil {
		return nil, err
	}
	return root, root.prepare(root)
}

func (r *rule) prepare(root *rule) error {
	if r == nil {
		return nil
	}
	if r.Ref != "" {
		name, ok := strings.CutPrefix(r.Ref, "#/$defs/")
		if r.target = root.Defs[name]; !ok || r.target == nil {
			return fmt.Errorf("unknown reference %q", r.Ref)
		}
	}
	if r.Pattern != "" {
		p, err := regexp.Compile(r.Pattern)
		if err != nil {
			return err
		}
		r.pattern = p
	}
	if r.Const != nil {
		d := json.NewDecoder(bytes.NewReader(*r.Const))
		d.UseNumber()
		if err := d.Decode(&r.value); err != nil {
			return err
		}
	}
	if r.Format != "" && r.Format != "hostname" {
		return fmt.Errorf("unknown format %q", r.Format)
	}
	for _, t := range r.Type {
		if kindWords[t] == "" {
			return fmt.Errorf("unknown type %q", t)
		}
	}
	children := []*rule{r.Items, r.Not, r.If, r.Then, r.Else}
	children = append(append(children, r.AllOf...), r.OneOf...)
	for _, c := range r.Properties {
		children = append(children, c)
	}
	for _, c := range r.Defs {
		children = append(children, c)
	}
	for _, c := range children {
		if err := c.prepare(root); err != nil {
			return err
		}
	}
	return nil
}

var kindWords = map[string]string{
	"object":  "an object",
	"array":   "a list",
	"string":  "a text",
	"number":  "a number",
	"boolean": "true or false",
	"null":    "null",
}

func kindOf(v any) string {
	switch v.(type) {
	case map[string]any:
		return "object"
	case []any:
		return "array"
	case string:
		return "string"
	case json.Number:
		return "number"
	case bool:
		return "boolean"
	}
	return "null"
}

var hostname = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?(\.[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?)*$`)

// problem is a Problem and whether it came from a "const" rule: that is how
// the closest shape of a "oneOf" is found.
type problem struct {
	Problem
	fixed bool
}

func show(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func same(a, b any) bool { return show(a) == show(b) }

func join(where, key string) string {
	if where == "" {
		return key
	}
	return where + "." + key
}

// check returns what v breaks of r. where is the place of v in the file.
func (r *rule) check(v any, where string) []problem {
	var out []problem
	say := func(format string, a ...any) {
		out = append(out, problem{Problem: Problem{Where: where, What: fmt.Sprintf(format, a...)}})
	}
	if r.target != nil {
		out = append(out, r.target.check(v, where)...)
	}
	kind := kindOf(v)
	if len(r.Type) > 0 {
		ok := false
		words := make([]string, len(r.Type))
		for i, t := range r.Type {
			ok = ok || t == kind
			words[i] = kindWords[t]
		}
		if !ok {
			say("must be %s", strings.Join(words, " or "))
			return out
		}
	}
	if r.Const != nil && !same(v, r.value) {
		say("must be %s", show(r.value))
		out[len(out)-1].fixed = true
	}
	if r.Enum != nil {
		found := false
		words := make([]string, len(r.Enum))
		for i, e := range r.Enum {
			found = found || same(v, e)
			words[i] = show(e)
		}
		if !found {
			say("must be one of %s", strings.Join(words, ", "))
		}
	}
	switch v := v.(type) {
	case string:
		n := utf8.RuneCountInString(v)
		if r.MinLength != nil && n < *r.MinLength {
			say("must have at least %s", count(*r.MinLength, "character"))
		}
		if r.MaxLength != nil && n > *r.MaxLength {
			say("must have at most %s", count(*r.MaxLength, "character"))
		}
		if r.pattern != nil && !r.pattern.MatchString(v) {
			if r.Description != "" {
				say("%s is not accepted. %s", show(v), r.Description)
			} else {
				say("%s is not accepted: it must match %s", show(v), r.Pattern)
			}
		}
		if r.Format == "hostname" && v != "" && (len(v) > 253 || !hostname.MatchString(v)) {
			say("%s is not a hostname", show(v))
		}
	case []any:
		if r.MinItems != nil && len(v) < *r.MinItems {
			say("must have at least %s", count(*r.MinItems, "item"))
		}
		seen := map[string]bool{}
		for i, e := range v {
			if r.Unique {
				if s := show(e); seen[s] {
					say("%s is repeated", s)
				} else {
					seen[s] = true
				}
			}
			if r.Items != nil {
				out = append(out, r.Items.check(e, where+"["+strconv.Itoa(i)+"]")...)
			}
		}
	case map[string]any:
		for _, key := range r.Required {
			if _, has := v[key]; !has {
				say("key %q is missing", key)
			}
		}
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if p := r.Properties[key]; p != nil {
				out = append(out, p.check(v[key], join(where, key))...)
			} else if r.Additional != nil && !*r.Additional {
				say("key %q is not known", key)
			}
		}
	}
	for _, all := range r.AllOf {
		out = append(out, all.check(v, where)...)
	}
	if r.Not != nil && len(r.Not.check(v, where)) == 0 {
		say("must not be %s", show(v))
	}
	if r.OneOf != nil {
		out = append(out, r.oneOf(v, where)...)
	}
	if r.If != nil {
		if branch := r.Then; len(r.If.check(v, where)) == 0 {
			if branch != nil {
				out = append(out, branch.check(v, where)...)
			}
		} else if r.Else != nil {
			out = append(out, r.Else.check(v, where)...)
		}
	}
	return out
}

// oneOf asks for exactly one shape. When none fits, it tells what is wrong
// against the closest one: the shape whose fixed values match, then the one
// with the fewest problems.
func (r *rule) oneOf(v any, where string) []problem {
	fits := 0
	var closest []problem
	best := -1
	for _, shape := range r.OneOf {
		found := shape.check(v, where)
		if len(found) == 0 {
			fits++
			continue
		}
		score := len(found)
		for _, p := range found {
			if p.fixed || strings.HasPrefix(p.What, "must be "+kindWords["object"]) ||
				strings.HasPrefix(p.What, "must be "+kindWords["null"]) {
				score += 1000
			}
		}
		if best < 0 || score < best {
			best, closest = score, found
		}
	}
	switch {
	case fits == 1:
		return nil
	case fits > 1:
		return []problem{{Problem: Problem{Where: where, What: "fits more than one of the accepted shapes"}}}
	}
	return closest
}

func count(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}
