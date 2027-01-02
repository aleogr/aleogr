package project

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

const docs = "../../../docs/"

func example(t *testing.T) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(docs + "project.example.json")
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]any
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	return file
}

// check validates the example after change touched it.
func check(t *testing.T, change func(file map[string]any)) []Problem {
	t.Helper()
	file := example(t)
	if change != nil {
		change(file)
	}
	raw, err := json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	return Check(raw)
}

func list(file map[string]any, key string) []any { return file[key].([]any) }

func item(file map[string]any, key string, i int) map[string]any {
	return list(file, key)[i].(map[string]any)
}

// expect asserts that exactly one problem came back, at where, saying what.
func expect(t *testing.T, got []Problem, where, what string) {
	t.Helper()
	if len(got) != 1 || got[0].Where != where || !strings.Contains(got[0].What, what) {
		t.Fatalf("want one problem at %q saying %q, got %+v", where, what, got)
	}
}

func TestTheSchemaInTheServiceIsTheOneInTheDesign(t *testing.T) {
	design, err := os.ReadFile(docs + "project.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(design, schemaFile) {
		t.Fatal("api/internal/project/project.schema.json differs from docs/project.schema.json: copy it again")
	}
}

func TestTheExampleOfTheDesignIsValid(t *testing.T) {
	if got := check(t, nil); len(got) != 0 {
		t.Fatalf("the example should be valid, got %+v", got)
	}
}

func TestWhatIsNotJSONSaysSo(t *testing.T) {
	expect(t, Check([]byte(`{"version": 1,`)), "", "not valid JSON")
	expect(t, Check([]byte(`{} {}`)), "", "not valid JSON")
}

func TestTheSchemaSaysWhy(t *testing.T) {
	cases := []struct {
		name   string
		change func(f map[string]any)
		where  string
		what   string
	}{
		{"a missing key", func(f map[string]any) { delete(f, "test") }, "", `key "test" is missing`},
		{"an unknown key", func(f map[string]any) { f["note"] = "x" }, "", `key "note" is not known`},
		{"another format version", func(f map[string]any) { f["version"] = 2 }, "version", "must be 1"},
		{"a wrong type", func(f map[string]any) { f["test"] = "no" }, "test", "must be true or false"},
		{"a name with a capital letter", func(f map[string]any) { f["name"] = "Loja" }, "name", "3 to 14 characters"},
		{"a reserved project name", func(f map[string]any) { f["name"] = "shared" }, "name", `must not be "shared"`},
		{"an environment name as project name", func(f map[string]any) { f["name"] = "dev" }, "name", `must not be "dev"`},
		{"an empty display name", func(f map[string]any) { f["displayName"] = "" }, "displayName", "at least 1 character"},
		{"a value outside the list", func(f map[string]any) { f["repo"].(map[string]any)["visibility"] = "internal" },
			"repo.visibility", `must be one of "private", "public"`},
		{"a repeated topic", func(f map[string]any) { f["repo"].(map[string]any)["topics"] = []any{"a", "a"} },
			"repo.topics", "repeated"},
		{"a folder that climbs", func(f map[string]any) { item(f, "components", 0)["path"] = "../web" },
			"components[0].path", "A folder of the repository"},
		{"a service without a key of its kind", func(f map[string]any) { delete(item(f, "components", 0), "public") },
			"components[0]", `key "public" is missing`},
		{"a kind that does not exist", func(f map[string]any) { item(f, "components", 0)["kind"] = "app" },
			"components[0].kind", "must be"},
		{"promoted without saying from where", func(f map[string]any) {
			delete(item(f, "environments", 1)["versions"].(map[string]any), "from")
		}, "environments[1].versions", `key "from" is missing`},
		{"an own address that is not a hostname", func(f map[string]any) {
			item(f, "environments", 2)["address"].(map[string]any)["domain"] = "loja com br"
		}, "environments[2].address.domain", "hostname"},
		{"open access without a ceiling", func(f map[string]any) { delete(item(f, "environments", 2), "instances") },
			"environments[2]", `key "instances" is missing`},
		{"a ceiling where nobody but guests enters", func(f map[string]any) { item(f, "environments", 0)["instances"] = 1 },
			"environments[0].instances", "only an open environment"},
		{"a ceiling too high", func(f map[string]any) { item(f, "environments", 2)["instances"] = 50 },
			"environments[2].instances", "must be one of 1, 2, 3"},
		{"open access under aleogr.dev", func(f map[string]any) {
			item(f, "environments", 0)["access"], item(f, "environments", 0)["instances"] = "open", 1
		},
			"environments[0].address.kind", `must be "own"`},
		{"a database in an environment of a project without one", func(f map[string]any) {
			f["database"] = nil
			for _, c := range list(f, "components") {
				if _, has := c.(map[string]any)["database"]; has {
					c.(map[string]any)["database"] = "none"
				}
			}
			for i, e := range list(f, "environments") {
				env := e.(map[string]any)
				if i != 0 {
					env["database"] = nil
				}
				for _, tn := range env["tenants"].([]any) {
					tn.(map[string]any)["database"] = "none"
				}
			}
		}, "environments[0].database", "must be null"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { expect(t, check(t, c.change), c.where, c.what) })
	}
	t.Run("not an object", func(t *testing.T) { expect(t, Check([]byte(`[]`)), "", "must be an object") })
}

func TestEveryProblemIsToldAtOnce(t *testing.T) {
	got := check(t, func(f map[string]any) {
		delete(f, "test")
		f["name"] = "x"
	})
	if len(got) != 2 {
		t.Fatalf("want two problems, got %+v", got)
	}
}

func TestRulesTheSchemaCannotExpress(t *testing.T) {
	tenant := func(name string) map[string]any {
		return map[string]any{"name": name, "services": "shared", "database": "shared", "versions": "system"}
	}
	cases := []struct {
		name   string
		change func(f map[string]any)
		where  string
		what   string
	}{
		{"two components with one name", func(f map[string]any) { item(f, "components", 1)["name"] = "web" },
			"components[1].name", `"web" is already the name of another component`},
		{"two environments with one name", func(f map[string]any) {
			item(f, "environments", 1)["name"] = "dev"
			item(f, "environments", 1)["versions"] = map[string]any{"source": "latest"}
			f["environments"] = list(f, "environments")[:2]
		}, "environments[1].name", `"dev" is already the name of another environment`},
		{"two tenants with one name in an environment", func(f map[string]any) {
			e := item(f, "environments", 1)
			e["tenants"] = append(e["tenants"].([]any), tenant("acme"))
		}, "environments[1].tenants[1].name", `"acme" is already the name of another tenant`},
		{"two components in one folder", func(f map[string]any) { item(f, "components", 1)["path"] = "web" },
			"components[1].path", `"web" is also the folder of component "web"`},
		{"a component inside another's folder", func(f map[string]any) { item(f, "components", 1)["path"] = "web/api" },
			"components[1].path", `"web/api" is inside the folder of component "web"`},
		{"a component at the root beside another", func(f map[string]any) {
			f["components"] = list(f, "components")[:2]
			item(f, "components", 1)["path"] = "."
		},
			"components[0].path", `"web" is inside the folder of component "api"`},
		{"two main addresses", func(f map[string]any) { item(f, "components", 1)["address"] = "main" },
			"components[1].address", "only one component"},
		{"a tenant named as a component", func(f map[string]any) {
			e := item(f, "environments", 0)
			e["tenants"] = []any{tenant("api")}
		}, "environments[0].tenants[0].name", `"api" is the name of a component`},
		{"an environment named as the project", func(f map[string]any) {
			f["name"] = "dev1"
			item(f, "environments", 0)["name"] = "dev1"
			item(f, "environments", 1)["versions"].(map[string]any)["from"] = "dev1"
		}, "environments[0].name", `"dev1" is also the name of the project`},
		{"an environment named as a component", func(f map[string]any) {
			item(f, "environments", 0)["name"] = "api"
			item(f, "environments", 1)["versions"].(map[string]any)["from"] = "api"
		}, "environments[0].name", `"api" is also the name of a component`},
		{"an environment named as a tenant of another", func(f map[string]any) {
			item(f, "environments", 0)["name"] = "acme"
			item(f, "environments", 1)["versions"].(map[string]any)["from"] = "acme"
		}, "environments[0].name", `"acme" is also the name of a tenant`},
		{"prd on the newest version", func(f map[string]any) {
			item(f, "environments", 2)["versions"] = map[string]any{"source": "latest"}
		}, "environments[2].versions", "prd receives only promoted versions"},
		{"prd with no yes of its own", func(f map[string]any) {
			item(f, "environments", 2)["versions"].(map[string]any)["confirm"] = false
		}, "environments[2].versions", "each with its own yes"},
		{"project and environment names too long together", func(f map[string]any) {
			f["name"] = "lojadobairro"
			item(f, "environments", 0)["name"] = "sandbox"
			item(f, "environments", 1)["versions"].(map[string]any)["from"] = "sandbox"
		}, "environments[0].name", "17 characters"},
		{"promoted from an environment that does not exist", func(f map[string]any) {
			item(f, "environments", 1)["versions"].(map[string]any)["from"] = "demo"
		}, "environments[1].versions.from", `"demo" is not an environment of this project`},
		{"promoted from itself", func(f map[string]any) {
			item(f, "environments", 1)["versions"].(map[string]any)["from"] = "uat"
		}, "environments[1].versions.from", "loop"},
		{"two aliases", func(f map[string]any) { item(f, "environments", 0)["alias"] = true },
			"environments[2].alias", "only one environment"},
		{"two environments on one domain", func(f map[string]any) {
			e := item(f, "environments", 1)
			e["address"] = map[string]any{"kind": "own", "domain": "LOJA.com.br", "dns": map[string]any{"provider": "cloudflare"}}
		}, "environments[2].address.domain", `is also the domain of environment "uat"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { expect(t, check(t, c.change), c.where, c.what) })
	}
}

// uat is a name as any other since decision 71; dev and prd are kept, and so
// is the word that stands for a page of the console.
func TestTheNamesThatAreKept(t *testing.T) {
	named := func(list, name string) func(map[string]any) {
		return func(f map[string]any) {
			if list == "" {
				f["name"] = name
				return
			}
			item(f, list, 1)["name"] = name
		}
	}
	alone := func(change func(map[string]any)) func(map[string]any) {
		return func(f map[string]any) {
			f["environments"] = list(f, "environments")[:1]
			change(f)
		}
	}
	for _, where := range []string{"", "components"} {
		if got := check(t, alone(named(where, "uat"))); len(got) != 0 {
			t.Errorf("uat in %q: %+v", where, got)
		}
		for _, name := range []string{"dev", "prd"} {
			if got := check(t, alone(named(where, name))); len(got) == 0 {
				t.Errorf("%s was taken in %q", name, where)
			}
		}
	}
	for _, name := range []string{"remove", "shared", "aleogr"} {
		if got := check(t, named("environments", name)); len(got) == 0 || got[0].Where != "environments[1].name" {
			t.Errorf("an environment may be named %s: %+v", name, got)
		}
	}
}

func TestALoopOfPromotionsIsToldOnce(t *testing.T) {
	got := check(t, func(f map[string]any) {
		item(f, "environments", 0)["versions"] = map[string]any{"source": "promoted", "from": "prd", "confirm": false}
	})
	expect(t, got, "environments[0].versions.from", "loop")
}

func TestASchemaWithAnUnknownRuleIsRefused(t *testing.T) {
	// A rule the checker does not know would be skipped in silence.
	if _, err := compile([]byte(`{"type": "object", "maxProperties": 3}`)); err == nil {
		t.Fatal("a schema with a rule the checker does not know must be refused")
	}
	if _, err := compile([]byte(`{"properties": {"a": {"$ref": "#/$defs/missing"}}}`)); err == nil {
		t.Fatal("a schema that points to a missing definition must be refused")
	}
}

// The files the wizard composes (web/src/screens/NewProject.tsx) are kept
// as the screen's tests pin them; here they are checked against the design.
func TestTheFilesTheWizardComposesAreValid(t *testing.T) {
	for _, name := range []string{"new-project-small.json", "new-project-full.json"} {
		raw, err := os.ReadFile("../../../web/src/screens/testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if problems := Check(raw); len(problems) > 0 {
			t.Errorf("%s: %+v", name, problems)
		}
	}
}

// Before the project file leaves the repository, the last environment
// leaves the file (docs/layout.md, "Removing").
func TestAProjectMayHaveNoEnvironment(t *testing.T) {
	if got := check(t, func(f map[string]any) { f["environments"] = []any{} }); len(got) != 0 {
		t.Errorf("%+v", got)
	}
}
