package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"strconv"

	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
	"github.com/aleogr/aleogr/api/internal/task"
)

// One more tenant in an environment (docs/layout.md, "Tenants"), in the
// shared model (decision 45): it is only written in the project file, by a
// pull request. Its address is made afterwards.
const (
	addTenantKind = "add tenant"
	tenantBranch  = "aleogr/tenant-"
	// maxTenants is how many a closed environment takes for now: each has a
	// guest list, and the vendor's trust accepts ten (decision 69).
	maxTenants = 9
)

type addTenantInput struct {
	Owner       string `json:"owner"`
	Name        string `json:"name"`
	Project     string `json:"project"`
	Environment string `json:"environment"`
	Tenant      string `json:"tenant"`
}

// withTenant returns the project file with one tenant more in an
// environment. Everything else in the file stays byte for byte.
func withTenant(file []byte, environment, tenant string) ([]byte, error) {
	_, _, environments, err := elements(file, "environments")
	if err != nil {
		return nil, errors.New("the project file cannot be read: " + err.Error())
	}
	var in *span
	var said struct {
		Name     string          `json:"name"`
		Access   string          `json:"access"`
		Database json.RawMessage `json:"database"`
		Tenants  []struct {
			Name string `json:"name"`
		} `json:"tenants"`
	}
	for i := range environments {
		e := said
		if err := json.Unmarshal(environments[i].raw, &e); err != nil {
			return nil, errors.New("the project file cannot be read")
		}
		if e.Name == environment {
			in, said = &environments[i], e
			break
		}
	}
	if in == nil {
		return nil, errors.New("the project has no environment " + environment)
	}
	for _, t := range said.Tenants {
		if t.Name == tenant {
			return nil, errors.New(environment + " already has the tenant " + tenant)
		}
	}
	if said.Access == "closed" && len(said.Tenants) >= maxTenants {
		return nil, errors.New(environment + " already has " + strconv.Itoa(maxTenants) + " tenants, the most a closed environment takes for now")
	}
	start, end, tenants, err := elements(in.raw, "tenants")
	if err != nil {
		return nil, errors.New("the project file cannot be read: " + err.Error())
	}
	database := "shared"
	if len(said.Database) == 0 || string(said.Database) == "null" {
		database = "none"
	}
	added := `{"name": ` + strconv.Quote(tenant) + `, "services": "shared", "database": "` + database + `", "versions": "system"}`
	start, end = in.start+start, in.start+end

	var out bytes.Buffer
	if len(tenants) > 0 {
		// After the last one, set apart as the first one is from the opening
		// of the list; on the same line, by a space.
		first, last := in.start+tenants[0].start, in.start+tenants[len(tenants)-1].end
		apart := string(file[start+1 : first])
		if apart == "" {
			apart = " "
		}
		out.Write(file[:last])
		out.WriteString("," + apart + added)
		out.Write(file[last:])
	} else {
		// The first one goes on a line of its own when the list has one.
		open, shut := "", ""
		line := file[bytes.LastIndexByte(file[:start], '\n')+1 : start]
		if key := bytes.TrimLeft(line, " \t"); bytes.HasPrefix(key, []byte(`"tenants"`)) && len(line) < start {
			indent := string(line[:len(line)-len(key)])
			step := "  "
			if len(indent) > 0 && indent[len(indent)-1] == '\t' {
				step = "\t"
			}
			open, shut = "\n"+indent+step, "\n"+indent
		}
		out.Write(file[:start+1])
		out.WriteString(open + added + shut)
		out.Write(file[end-1:])
	}
	if problems := project.Check(out.Bytes()); len(problems) > 0 {
		p := problems[0]
		return nil, errors.New("with the tenant " + tenant + " the project file would not be valid: " + p.Where + ": " + p.What)
	}
	return out.Bytes(), nil
}

func (c *connections) addTenantTask() task.Kind {
	return task.Kind{Needs: proposalNeeds, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in addTenantInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("a new tenant takes the repository, the project, the environment and its name")
		}
		switch {
		case !accountName.MatchString(in.Owner) || !repositoryName.MatchString(in.Name) || in.Name == "." || in.Name == "..":
			return task.Plan{}, errors.New("not a repository at GitHub")
		case !shortName.MatchString(in.Project):
			return task.Plan{}, errors.New("not the short name of a project")
		case !shortName.MatchString(in.Environment):
			return task.Plan{}, errors.New("not the name of an environment")
		case !shortName.MatchString(in.Tenant) || in.Tenant == "dev" || in.Tenant == "uat" || in.Tenant == "prd":
			return task.Plan{}, errors.New("not the name of a tenant: 3 to 14 lowercase letters and digits, starting with a letter, and never dev, uat or prd")
		}
		return c.proposal(proposed{
			Owner: in.Owner, Name: in.Name, Project: in.Project, Environment: in.Environment,
			Branch: tenantBranch + in.Environment + "-" + in.Tenant,
			Task:   "Add the tenant " + in.Tenant,
			Title:  "Add the tenant " + in.Tenant + " to " + in.Environment,
			Writes: "Write the tenant " + in.Tenant + " in the environment " + in.Environment + " of the project file (" + repository.ProjectFilePath +
				"): it shares the services, the version and the database of the environment",
			After: "the address of the tenant is made afterwards, from the screen of the environment",
			Text: "The console proposes one more tenant for `" + in.Environment + "`: `" + in.Tenant + "`, written in `" + repository.ProjectFilePath + "`. " +
				"It shares the services, the version and the database of the environment.\n\n" +
				"Nothing is made in the cloud by this. Once it is merged, the console shows the tenant, with its address not made yet.",
			Change: func(file []byte) ([]byte, error) { return withTenant(file, in.Environment, in.Tenant) },
		}), nil
	}}
}
