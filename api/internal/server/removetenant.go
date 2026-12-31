package server

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/door"
	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
	"github.com/aleogr/aleogr/api/internal/task"
)

// A tenant is removed in two steps (docs/layout.md, "Removing"): it leaves
// the project file by a pull request and, once that is merged, its address
// and its guest list leave the cloud (decision 73). Its data is the
// program's: the console neither sees nor erases it.
const (
	tenantOutKind    = "take tenant out"
	tenantOutBranch  = "aleogr/no-tenant-"
	removeTenantKind = "remove tenant"
)

// cut tells what to take out of a file for a list to lose its element i:
// the element, with the comma and the space that stood beside it.
func cut(start, end int, all []span, i int) (from, to int) {
	switch {
	case i > 0:
		return all[i-1].end, all[i].end
	case len(all) > 1:
		return all[0].start, all[1].start
	}
	return start + 1, end - 1
}

// withoutTenant returns the project file with one tenant less in an
// environment. Everything else in the file stays byte for byte.
func withoutTenant(file []byte, environment, tenant string) ([]byte, error) {
	_, _, environments, err := elements(file, "environments")
	if err != nil {
		return nil, errors.New("the project file cannot be read: " + err.Error())
	}
	named := func(raw []byte) string {
		var has struct {
			Name string `json:"name"`
		}
		_ = json.Unmarshal(raw, &has)
		return has.Name
	}
	at := slices.IndexFunc(environments, func(e span) bool { return named(e.raw) == environment })
	if at < 0 {
		return nil, errors.New("the project has no environment " + environment)
	}
	in := environments[at]
	start, end, tenants, err := elements(in.raw, "tenants")
	if err != nil {
		return nil, errors.New("the project file cannot be read: " + err.Error())
	}
	i := slices.IndexFunc(tenants, func(t span) bool { return named(t.raw) == tenant })
	if i < 0 {
		return nil, errors.New(environment + " no longer has the tenant " + tenant)
	}
	// From and to are counted from the start of the environment.
	from, to := cut(start, end, tenants, i)
	out := slices.Concat(file[:in.start+from], file[in.start+to:])
	if problems := project.Check(out); len(problems) > 0 {
		p := problems[0]
		return nil, errors.New("without the tenant " + tenant + " the project file would not be valid: " + p.Where + ": " + p.What)
	}
	return out, nil
}

// wrongTenant tells why what a task was asked for is not a tenant of a
// project.
func wrongTenant(in addTenantInput) error {
	switch {
	case !accountName.MatchString(in.Owner) || !repositoryName.MatchString(in.Name) || in.Name == "." || in.Name == "..":
		return errors.New("not a repository at GitHub")
	case !shortName.MatchString(in.Project) || !shortName.MatchString(in.Environment) || len(in.Project)+len(in.Environment) > 17:
		return errors.New("not the short names of a project and of an environment")
	case !shortName.MatchString(in.Tenant):
		return errors.New("not the name of a tenant")
	}
	return nil
}

func (c *connections) tenantOutTask() task.Kind {
	return task.Kind{Needs: proposalNeeds, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in addTenantInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("a tenant that leaves takes the repository, the project, the environment and its name")
		}
		if err := wrongTenant(in); err != nil {
			return task.Plan{}, err
		}
		return c.proposal(proposed{
			Owner: in.Owner, Name: in.Name, Project: in.Project, Environment: in.Environment,
			Branch: tenantOutBranch + in.Environment + "-" + in.Tenant,
			Task:   "Take " + in.Tenant + " out of the project file",
			Title:  "Take the tenant " + in.Tenant + " out of " + in.Environment,
			Writes: "Take the tenant " + in.Tenant + " out of the environment " + in.Environment + " in the project file (" + repository.ProjectFilePath + ")",
			Cloud: "Nothing changes in the cloud yet: the address of " + in.Tenant + " and its guest list go in the second step, after the merge. " +
				"Closing the pull request gives up",
			Text: "The console proposes to take the tenant `" + in.Tenant + "` out of `" + in.Environment + "`, in `" + repository.ProjectFilePath + "`.\n\n" +
				"Nothing changes in the cloud by this. Once it is merged, the console asks before it removes the address of the tenant and its guest list. " +
				"Closing this pull request gives up.",
			Change: func(file []byte) ([]byte, error) { return withoutTenant(file, in.Environment, in.Tenant) },
		}), nil
	}}
}

// removeTenantInput is the tenant and what the screen showed of it: the
// task stops before the first removal when it is no longer so (decision 75).
type removeTenantInput struct {
	addTenantInput
	Stands   bool `json:"stands"`   // its address answers
	Guests   int  `json:"guests"`   // on its own list
	Database bool `json:"database"` // the environment has one, where its data may be
}

func (c *connections) removeTenantTask() task.Kind {
	needs := []task.Need{readsGitHub, {Vendor: "gcp"}, {Vendor: "gcp", Write: true}, {Vendor: "cloudflare", Write: true}}
	return task.Kind{Needs: needs, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in removeTenantInput
		if err := json.Unmarshal(raw, &in); err != nil || in.Guests < 0 {
			return task.Plan{}, errors.New("a removal takes the repository, the project, the environment, the tenant and what was shown of it")
		}
		if err := wrongTenant(in.addTenantInput); err != nil {
			return task.Plan{}, err
		}
		full := in.Owner + "/" + in.Name
		at := in.Tenant + "-" + in.Project + "-" + in.Environment
		doorName, list := door.Name(in.Project, in.Environment), door.TenantList(in.Project, in.Environment, in.Tenant)
		labels := map[string]string{cloud.LabelManaged: "true", cloud.LabelProject: in.Project, cloud.LabelEnvironment: in.Environment}
		no := func(why string) error {
			return &family.Error{Kind: family.Refused, Detail: why + "; nothing was removed"}
		}
		address := func(ctx context.Context) (string, error) {
			domain, err := c.Door.Domain(ctx)
			return at + "." + domain, err
		}
		// standing reads whether the address answers at a door, and whether the
		// list of the tenant is there.
		standing := func(ctx context.Context) (stands, listed bool, err error) {
			address, err := address(ctx)
			if err != nil {
				return false, false, err
			}
			doors, err := c.Door.Doors(ctx)
			if err != nil {
				return false, false, err
			}
			for _, d := range doors {
				stands = stands || d.Address == address
			}
			signed, err := c.Door.Signed(ctx, doorName)
			_, listed = signed[list]
			return stands, listed, err
		}

		plan := task.Plan{Name: "Remove " + in.Tenant, Project: in.Project, Environment: in.Environment, Cost: "No cost"}
		if in.Stands {
			plan.Before = append(plan.Before, task.Line{What: "Address " + at + ", under the console's domain", Where: "Cloudflare", Back: "No. Made again if the tenant is added again"})
		}
		guests := strconv.Itoa(in.Guests) + " guests). They are signed out; who is on another list signs in again there"
		switch in.Guests {
		case 0:
			guests = "nobody on it)"
		case 1:
			guests = "1 guest). They are signed out; who is on another list signs in again there"
		}
		plan.Before = append(plan.Before, task.Line{What: "Its guest list (" + guests, Where: "Cloudflare", Back: "No. A new one is born with nobody on it"})
		if in.Database {
			plan.Stays = append(plan.Stays, task.Line{What: "The data of " + in.Tenant + ", in the database of " + in.Environment +
				". It belongs to the program: the console does not see it and does not erase it", Where: "Google Cloud", Until: "While " + in.Environment + " exists"})
		}
		plan.Stays = append(plan.Stays, task.Line{What: in.Environment + " and its other tenants, as they are", Where: "Google Cloud"})

		plan.Steps = []task.StepDef{
			{Name: "Read the project file again", Vendor: "github", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
				if c.GitHub == nil {
					return task.Result{}, &family.Error{Kind: family.NotConnected, Detail: "the connection with GitHub is not configured"}
				}
				read, err := run.Access(readsGitHub)
				if err != nil {
					return task.Result{}, err
				}
				got, err := c.GitHub.ProjectFile(ctx, read.Token, in.Owner, in.Name)
				if err != nil {
					return task.Result{}, err
				}
				if got == nil {
					return task.Result{}, no("there is no project file in " + full)
				}
				said := asInFile(got.Content, in.Environment)
				switch {
				case len(project.Check(got.Content)) > 0:
					return task.Result{}, no("the project file is not valid")
				case said.Name != in.Project:
					return task.Result{}, no(full + " is not the repository of the project " + in.Project)
				case slices.Contains(said.Tenants, in.Tenant):
					return task.Result{}, no(in.Tenant + " is still in the project file: it leaves the file first, and the cloud after")
				}
				return task.Result{}, nil
			}},
			c.cloudStep("Read again what "+in.Tenant+" has in the cloud", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					boxes, err := c.GCP.Boxes(ctx, read)
					if err != nil {
						return false, nil, err
					}
					var found []string
					for _, b := range boxes {
						if b.Managed && b.Labels[cloud.LabelProject] == in.Project && b.Labels[cloud.LabelEnvironment] == in.Environment {
							found = append(found, b.ID)
						}
					}
					if len(found) > 1 {
						return false, nil, no("there are " + strconv.Itoa(len(found)) + " boxes of " + in.Environment + " in the cloud")
					}
					stands, listed, err := standing(ctx)
					if err != nil {
						return false, nil, err
					}
					if stands != in.Stands {
						return false, nil, no("the address is no longer as it was shown; open the page again")
					}
					guests := 0
					if listed {
						on, err := c.Door.GuestsOf(ctx, list)
						if err != nil {
							return false, nil, err
						}
						if on.Others > 0 {
							return false, nil, no("something else lets people in at this address, made at the vendor and not by the console; take it away there first")
						}
						guests = len(on.Guests)
					}
					if guests != in.Guests {
						return false, nil, no("the guest list is no longer the same as it was shown; open the page again")
					}
					if len(found) == 1 {
						run.SetNote("box", found[0])
					}
					return true, nil, nil
				}),
			{Name: "Take the address " + at + " off the door", Vendor: "cloudflare", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
				address, err := address(ctx)
				if err != nil {
					return task.Result{}, err
				}
				return task.Result{}, c.Door.Detach(ctx, doorName, address)
			}},
			// Before the list goes: it is what says which signature to take off.
			c.cloudStep("Stop letting in who the guest list of "+in.Tenant+" lets in", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					signed, err := c.Door.Signed(ctx, doorName)
					if err != nil || run.Note("box") == "" || signed[list] == "" {
						return err == nil, nil, err
					}
					ready, err := g.NarrowTrust(ctx, write, gcp.Trust{Box: run.Note("box"), Pool: doorPool, Provider: doorProvider, Mark: cloud.Mark(labels)}, signed[list])
					ready, err = patient(run, "the trust in the guest lists", ready, err)
					return ready, nil, err
				}),
			{Name: "Sign out the guests of " + in.Tenant + " and erase its guest list", Vendor: "cloudflare", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
				return task.Result{}, c.Door.RemoveTenantList(ctx, doorName, in.Tenant)
			}},
			{Name: "Read back that nothing is left", Vendor: "cloudflare", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
				stands, listed, err := standing(ctx)
				if err != nil {
					return task.Result{}, err
				}
				if stands || listed {
					return task.Result{}, errors.New("read back, the vendor still shows the address or the guest list of " + in.Tenant + "; continue in a moment")
				}
				return task.Result{}, nil
			}},
		}
		return plan, nil
	}}
}
