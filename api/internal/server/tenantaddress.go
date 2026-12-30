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
	"github.com/aleogr/aleogr/api/internal/task"
)

// tenantAddressKind makes the address of a tenant the project file has and
// the cloud does not (roadmap step 2.11): one more address of the door of
// its environment, closed, with a guest list of its own. The environment
// itself is already in the cloud, with its own address.
const tenantAddressKind = "make tenant address"

func (c *connections) tenantAddressTask() task.Kind {
	needs := []task.Need{readsGitHub, {Vendor: "gcp"}, {Vendor: "gcp", Write: true}, {Vendor: "cloudflare", Write: true}}
	return task.Kind{Needs: needs, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in addTenantInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("the address of a tenant takes the repository, the project, the environment and the tenant")
		}
		switch {
		case !accountName.MatchString(in.Owner) || !repositoryName.MatchString(in.Name) || in.Name == "." || in.Name == "..":
			return task.Plan{}, errors.New("not a repository at GitHub")
		case !shortName.MatchString(in.Project) || !shortName.MatchString(in.Environment) || len(in.Project)+len(in.Environment) > 17:
			return task.Plan{}, errors.New("not the short names of a project and of an environment")
		case !shortName.MatchString(in.Tenant):
			return task.Plan{}, errors.New("not the name of a tenant")
		}
		full := in.Owner + "/" + in.Name
		short := in.Project + "-" + in.Environment
		doorName := door.Name(in.Project, in.Environment)
		labels := map[string]string{cloud.LabelManaged: "true", cloud.LabelProject: in.Project, cloud.LabelEnvironment: in.Environment}
		at := doorway{c: c, project: in.Project, environment: in.Environment, tenants: []string{in.Tenant}, mark: cloud.Mark(labels),
			box:    func(run *task.Run) string { return run.Note("box") },
			region: func(run *task.Run) string { return run.Note("region") }}

		plan := task.Plan{Name: "Make the address of " + in.Tenant, Project: in.Project, Environment: in.Environment, Cost: "No cost",
			CostNote: "One more address, its guest list and the door are within what Cloudflare gives for free. No program is created: the tenant opens the ones of " + in.Environment + "."}
		plan.Before = []task.Line{
			tenantAddressLine(in.Tenant, short, in.Environment),
			{What: "Door " + doorName + ": receives this address too, and leads it where it leads the address of " + in.Environment, Where: "Cloudflare"},
			{What: "Trust in the guest lists of " + in.Environment + ": lets in also who signed in at this address. No key is stored anywhere", Where: "Google Cloud"},
		}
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
				no := func(why string) (task.Result, error) {
					return task.Result{}, &family.Error{Kind: family.Refused, Detail: why + "; nothing was created"}
				}
				if got == nil {
					return task.Result{}, &family.Error{Kind: family.NotFound, Detail: "there is no project file in " + full}
				}
				if len(project.Check(got.Content)) > 0 {
					return no("the project file is not valid")
				}
				said := asInFile(got.Content, in.Environment)
				switch {
				case said.Name != in.Project:
					return no(full + " is not the repository of the project " + in.Project)
				case !said.There:
					return no("the project file has no environment " + in.Environment)
				case len(said.Reach) == 0:
					return no(in.Environment + " is not a closed environment under the console's domain, and only there the console makes the address of a tenant")
				case !slices.Contains(said.Tenants, in.Tenant):
					return no("the project file has no tenant " + in.Tenant + " in " + in.Environment)
				}
				reach, _ := json.Marshal(said.Reach)
				run.SetNote("reach", string(reach))
				run.SetNote("region", said.Region)
				return task.Result{}, nil
			}},
			c.cloudStep("Find "+in.Environment+" in the cloud, with its own address", waitShort,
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
					if len(found) != 1 {
						return false, nil, &family.Error{Kind: family.Refused, Detail: "there are " + strconv.Itoa(len(found)) + " boxes of " + in.Environment +
							" in the cloud, and the address of a tenant is made where there is one; nothing was created"}
					}
					domain, err := c.Door.Domain(ctx)
					if err != nil {
						return false, nil, err
					}
					doors, err := c.Door.Doors(ctx)
					if err != nil {
						return false, nil, err
					}
					signed, err := c.Door.Signed(ctx, doorName)
					if err != nil {
						return false, nil, err
					}
					stands := false
					for _, d := range doors {
						stands = stands || d.Name == doorName && d.Address == short+"."+domain
					}
					list := door.TenantList(in.Project, in.Environment, in.Tenant)
					switch {
					case !stands || signed[doorName] == "":
						return false, nil, &family.Error{Kind: family.Refused, Detail: in.Environment + " has no closed address yet, and the one of a tenant comes after it: use \"Initialize again\" on the environment, " +
							"which makes both; nothing was created"}
					case signed[list] == "" && len(signed) > maxTenants:
						return false, nil, &family.Error{Kind: family.Refused, Detail: in.Environment + " already has " + strconv.Itoa(len(signed)-1) +
							" addresses of tenants, the most a closed environment takes for now; nothing was created"}
					}
					run.SetNote("box", found[0])
					return true, nil, nil
				}),
			at.closeTenant(in.Tenant),
			at.letIn("Let in who the guest list of " + in.Tenant + " lets in"),
			at.open("Open the door "+doorName+" at the address", func(run *task.Run) map[string]string {
				var reach map[string]string
				_ = json.Unmarshal([]byte(run.Note("reach")), &reach)
				return reach
			}),
			{Name: "Read the address back", Vendor: "cloudflare", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
				domain, err := c.Door.Domain(ctx)
				if err != nil {
					return task.Result{}, err
				}
				doors, err := c.Door.Doors(ctx)
				if err != nil {
					return task.Result{}, err
				}
				address := in.Tenant + "-" + short + "." + domain
				for _, d := range doors {
					if d.Address == address && d.Name == doorName && d.Closed {
						return task.Result{Made: []task.Item{{Name: in.Environment, Kind: "environment", Link: "/console/projects/" + in.Project + "/" + in.Environment}}}, nil
					}
				}
				return task.Result{}, errors.New("read back, " + address + " does not show at the door, closed")
			}},
		}
		return plan, nil
	}}
}
