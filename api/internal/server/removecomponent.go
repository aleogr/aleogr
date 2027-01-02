package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/door"
	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
	"github.com/aleogr/aleogr/api/internal/task"
)

// A component is removed in two steps (docs/layout.md, "Removing"): it
// leaves the project file, and the workflows with it, by a pull request;
// once that is merged, it leaves the cloud, in every environment at once,
// because the project file has one list of components. Its data, its images
// and its code stay.
const (
	componentOutKind    = "take component out"
	componentOutBranch  = "aleogr/no-component-"
	removeComponentKind = "remove component"
)

// withoutComponent returns the project file with one component less.
// Everything else in the file stays byte for byte.
func withoutComponent(file []byte, component string) ([]byte, error) {
	start, end, components, err := elements(file, "components")
	if err != nil {
		return nil, errors.New("the project file cannot be read: " + err.Error())
	}
	at, addressed, reached := -1, false, 0
	for i, c := range components {
		var has struct {
			Name    string `json:"name"`
			Address string `json:"address"`
		}
		_ = json.Unmarshal(c.raw, &has)
		answers := has.Address == "main" || has.Address == "path"
		if answers {
			reached++
		}
		if has.Name == component {
			at, addressed = i, answers
		}
	}
	switch {
	case at < 0:
		return nil, errors.New("the project no longer has the component " + component)
	case len(components) == 1:
		return nil, errors.New(component + " is the only component of the project: remove the project instead")
	case addressed && reached == 1:
		return nil, errors.New("only " + component + " answers at the address of the environments, and without it the address leads nowhere: add another one there first, or remove the project")
	}
	from, to := cut(start, end, components, at)
	out := slices.Concat(file[:from], file[to:])
	if problems := project.Check(out); len(problems) > 0 {
		p := problems[0]
		return nil, errors.New("without the component " + component + " the project file would not be valid: " + p.Where + ": " + p.What)
	}
	return out, nil
}

// componentInput names a component of a project.
type componentInput struct {
	Owner     string `json:"owner"`
	Name      string `json:"name"`
	Project   string `json:"project"`
	Component string `json:"component"`
}

func (in componentInput) wrong() error {
	switch {
	case !accountName.MatchString(in.Owner) || !repositoryName.MatchString(in.Name) || in.Name == "." || in.Name == "..":
		return errors.New("not a repository at GitHub")
	case !shortName.MatchString(in.Project) || !shortName.MatchString(in.Component):
		return errors.New("not the short names of a project and of a component")
	}
	return nil
}

func (c *connections) componentOutTask() task.Kind {
	// The cloud is only read: it says which environments are published to.
	clouds := task.Need{Vendor: "gcp"}
	return task.Kind{Needs: append(slices.Clone(proposalNeeds), clouds), Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in componentInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("a component that leaves takes the repository, the project and its name")
		}
		if err := in.wrong(); err != nil {
			return task.Plan{}, err
		}
		return c.proposal(proposed{
			Owner: in.Owner, Name: in.Name, Project: in.Project,
			Branch: componentOutBranch + in.Component,
			Task:   "Take " + in.Component + " out of the project file",
			Title:  "Take the component " + in.Component + " out of the project",
			Writes: "Take the component " + in.Component + " out of the project file (" + repository.ProjectFilePath + "), and out of the workflows the console wrote: the tests, and what publishes the environments",
			Cloud: "Nothing changes in the cloud yet: " + in.Component + " goes on running in every environment until the second step, after the merge. " +
				"Closing the pull request gives up",
			Text: "The console proposes to take the component `" + in.Component + "` out of `" + repository.ProjectFilePath + "`, and out of the workflows it wrote.\n\n" +
				"Nothing changes in the cloud by this, and the code of the component stays in the repository. Once it is merged, no new version of it is published, " +
				"and the console asks before it removes it from every environment. Closing this pull request gives up.",
			Change: func(file []byte) ([]byte, error) { return withoutComponent(file, in.Component) },
			Also: func(ctx context.Context, run *task.Run, read string, file []byte) ([]repository.File, error) {
				access, err := run.Access(clouds)
				if err != nil {
					return nil, err
				}
				laid, err := c.layOf(ctx, read, in.Owner, in.Name, file, &access)
				return laid.workflows(), err
			},
		}), nil
	}}
}

// componentHas is what a component has in one environment, as it is shown
// before the removal and as the task finds it again.
type componentHas struct {
	Environment string `json:"environment"`
	Box         string `json:"box"`
	Region      string `json:"region"`
	Job         bool   `json:"job,omitempty"`      // its program is a job; if not, a service
	Schedule    bool   `json:"schedule,omitempty"` // that starts the job
	Path        string `json:"path,omitempty"`     // where the door leads to it; empty: nowhere
	Database    bool   `json:"database,omitempty"` // it signs in to the one of the environment
	Images      bool   `json:"images,omitempty"`   // the environment keeps images of the project
}

// programsRead tells when a part that holds programs could not be read: what
// is not known is said, never taken as absent.
func programsRead(reading cloud.Reading, environment, what string) error {
	// Where the environment has something: what it has of a component is in
	// the same places, so a region elsewhere that did not answer hides
	// nothing.
	used := map[string]bool{}
	for _, r := range reading.Resources {
		if r.Managed {
			used[r.Region] = true
		}
	}
	for _, n := range reading.NotRead {
		if n.Kind == gcp.SomeRegions && !slices.ContainsFunc(strings.Split(n.Why, ", "), func(region string) bool { return used[region] }) {
			continue
		}
		if n.Kind != gcp.TurnedOff && slices.Contains([]string{"Cloud Run services", "Cloud Run jobs", "Cloud Scheduler jobs"}, n.What) {
			return &family.Error{Kind: family.Unavailable, Detail: "in " + environment + ", " + n.What + " could not be read (" + n.Why + "), and " + what + " is not known"}
		}
	}
	return nil
}

// hasInCloud reads what a component has, in every environment of its
// project that is in the cloud. Whatever carries its marks and is not one
// of the things the console makes for a component stops the reading: it
// would be left behind without a word.
func (c *connections) hasInCloud(ctx context.Context, read family.Access, projectName, componentName string) ([]componentHas, error) {
	name := projectName + "-" + componentName
	boxes, err := c.GCP.Boxes(ctx, read)
	if err != nil {
		return nil, err
	}
	out := []componentHas{}
	for _, b := range boxes {
		environment := b.Labels[cloud.LabelEnvironment]
		if !b.Managed || b.Labels[cloud.LabelProject] != projectName || environment == "" {
			continue
		}
		reading, err := c.GCP.Resources(ctx, read, b.ID)
		if err != nil {
			return nil, err
		}
		if err := programsRead(reading, environment, "what "+componentName+" has there"); err != nil {
			return nil, err
		}
		has := componentHas{Environment: environment, Box: b.ID}
		there := false
		var addresses []string
		for _, r := range reading.Resources {
			if r.Managed && r.Kind == cloud.ImageRegistry {
				has.Images = true
			}
			if !r.Managed || r.Labels[cloud.LabelComponent] != componentName {
				continue
			}
			known := r.Name == name && r.Labels[cloud.LabelTenant] == "" && (!there || r.Region == has.Region)
			switch {
			case known && r.Kind == cloud.Service:
				addresses, _ = r.Fields["addresses"].([]string)
			case known && r.Kind == cloud.Job:
				has.Job = true
			case known && r.Kind == cloud.ScheduledJob:
				has.Schedule = true
			default:
				return nil, &family.Error{Kind: family.Refused, Detail: "in " + environment + ", " + r.Name + " (" + r.VendorKind + ") carries the marks of " + componentName +
					", and the console does not remove it; nothing was removed"}
			}
			if variables, _ := r.Fields["variables"].([]string); slices.Contains(variables, "DATABASE_USER") {
				has.Database = true
			}
			has.Region, there = r.Region, true
		}
		if !there {
			continue
		}
		if len(addresses) > 0 && c.Door.Configured() {
			leads, err := c.Door.Leads(ctx, door.Name(projectName, environment))
			if err != nil {
				return nil, err
			}
			for _, l := range leads {
				if slices.Contains(addresses, l.Origin) {
					has.Path = l.Path
				}
			}
		}
		out = append(out, has)
	}
	slices.SortFunc(out, func(a, b componentHas) int { return strings.Compare(a.Environment+" "+a.Box, b.Environment+" "+b.Box) })
	return out, nil
}

// ComponentLeftPath answers what a component still has in the cloud, for
// the page that removes it.
const ComponentLeftPath = "/api/removals/component"

// refuseLeft answers why what is left in the cloud could not be told.
func refuseLeft(w http.ResponseWriter, err error) {
	detail := err.Error()
	var said *family.Error
	if errors.As(err, &said) && said.Detail != "" {
		detail = said.Detail
	}
	writeJSON(w, statusOf(family.KindOf(err)), map[string]string{"error": string(family.KindOf(err)), "detail": detail})
}

func (c *connections) componentLeft(w http.ResponseWriter, r *http.Request) {
	access, err := c.gcp.use(w, r)
	if err != nil {
		c.gcp.refuse(w, r, err)
		return
	}
	project, component := r.URL.Query().Get("project"), r.URL.Query().Get("component")
	if !shortName.MatchString(project) || !shortName.MatchString(component) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not valid", "detail": "not the short names of a project and of a component"})
		return
	}
	has, err := c.hasInCloud(r.Context(), access, project, component)
	if err != nil {
		refuseLeft(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"has": has, "readAt": c.Now().UTC()})
}

func (c *connections) removeComponentTask() task.Kind {
	needs := []task.Need{readsGitHub, {Vendor: "gcp"}, {Vendor: "gcp", Write: true}}
	return task.Kind{Needs: needs, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in struct {
			componentInput
			Has []componentHas `json:"has"`
		}
		if err := json.Unmarshal(raw, &in); err != nil || len(in.Has) == 0 {
			return task.Plan{}, errors.New("a removal takes the repository, the project, the component and what was shown of it in the cloud")
		}
		if err := in.wrong(); err != nil {
			return task.Plan{}, err
		}
		for _, h := range in.Has {
			if !shortName.MatchString(h.Environment) || !regionName.MatchString(h.Region) || !strings.HasPrefix(h.Box, environmentBox(in.Project, h.Environment, "")) ||
				!boxSuffix.MatchString(strings.TrimPrefix(h.Box, environmentBox(in.Project, h.Environment, ""))) ||
				(h.Path != "" && h.Path != "/" && h.Path != "/"+in.Component) {
				return task.Plan{}, errors.New("not what a component has in an environment")
			}
		}
		full, name := in.Owner+"/"+in.Name, in.Project+"-"+in.Component
		no := func(why string) error {
			return &family.Error{Kind: family.Refused, Detail: why + "; nothing was removed"}
		}
		plan := task.Plan{Name: "Remove " + in.Component, Project: in.Project, Cost: "No cost"}
		atDoor, database, images := false, false, []string{}
		for _, h := range in.Has {
			line := task.Line{What: h.Environment + ": service " + name, Where: "Google Cloud", Back: "No. Made again if the component is added again"}
			if h.Job {
				line.What = h.Environment + ": job " + name
				if h.Schedule {
					line.What += ", and its schedule"
				}
				line.What += ". A run in progress is ended"
			}
			switch h.Path {
			case "":
			case "/":
				line.What += ", and the start of the address, which leads nowhere until another component takes it"
			default:
				line.What += ", and its path " + h.Path + " at the address"
			}
			if h.Path != "" {
				line.Where, atDoor = "Google Cloud, Cloudflare", true
			}
			database = database || h.Database
			if h.Images {
				images = append(images, h.Environment)
			}
			plan.Before = append(plan.Before, line)
		}
		if atDoor {
			plan.Also = []task.Need{{Vendor: "cloudflare", Write: true}}
		}
		if database {
			plan.Stays = append(plan.Stays, task.Line{What: "Its data, in the database of each environment. Its user there goes too, unless it owns something or the shared instance is stopped: " +
				"then it stays, and nobody signs in with it", Where: "Google Cloud", Until: "While the environment exists"})
		}
		for _, e := range images {
			plan.Stays = append(plan.Stays, task.Line{What: "Its images, in the registry of " + e, Where: "Google Cloud", Until: "While " + e + " exists"})
		}
		plan.Stays = append(plan.Stays, task.Line{What: "Its code, in " + full + ". Take it out there if you want", Where: "GitHub", Until: "Always"})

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
				said := asInFile(got.Content, "")
				switch {
				case len(project.Check(got.Content)) > 0:
					return task.Result{}, no("the project file is not valid")
				case said.Name != in.Project:
					return task.Result{}, no(full + " is not the repository of the project " + in.Project)
				case slices.Contains(slices.Concat(said.Services, said.Sites, said.Jobs), in.Component):
					return task.Result{}, no(in.Component + " is still in the project file: it leaves the file first, and the cloud after")
				}
				return task.Result{}, nil
			}},
			c.cloudStep("Read again what "+in.Component+" has in every environment", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					now, err := c.hasInCloud(ctx, read, in.Project, in.Component)
					if err != nil {
						return false, nil, err
					}
					if !slices.Equal(now, in.Has) {
						return false, nil, no("what " + in.Component + " has in the cloud is no longer the same as it was shown; open the page again")
					}
					for _, h := range in.Has {
						if h.Path == "" {
							continue
						}
						leads, err := c.Door.Leads(ctx, door.Name(in.Project, h.Environment))
						if err != nil {
							return false, nil, err
						}
						if len(leads) < 2 {
							return false, nil, no("only " + in.Component + " answers at the address of " + h.Environment + ", and without it the address leads nowhere")
						}
					}
					if !database {
						return true, nil, nil
					}
					platform, err := c.platformBox(ctx, read)
					if platform != nil {
						run.SetNote("platform", platform.ID)
					}
					return err == nil, nil, err
				}),
		}
		// In each environment the address stops leading to it first, and the
		// program goes last: until then the screens still show that something
		// of it is left.
		for _, h := range in.Has {
			of := gcp.Program{Box: h.Box, Name: name, Region: h.Region, Labels: map[string]string{cloud.LabelManaged: "true", cloud.LabelProject: in.Project,
				cloud.LabelEnvironment: h.Environment, cloud.LabelComponent: in.Component}}
			remove := func(step, what string, do func(ctx context.Context, run *task.Run, g *gcp.GCP, write family.Access) (bool, error)) {
				plan.Steps = append(plan.Steps, c.cloudStep(h.Environment+": "+step, waitShort,
					func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
						ready, err := do(ctx, run, g, write)
						ready, err = patient(run, what+" of "+h.Environment, ready, err)
						return ready, nil, err
					}))
			}
			if h.Path != "" {
				plan.Steps = append(plan.Steps, task.StepDef{Name: h.Environment + ": stop leading " + h.Path + " to " + name, Vendor: "cloudflare",
					Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
						return task.Result{}, c.Door.Unlead(ctx, door.Name(in.Project, h.Environment), h.Path)
					}})
			}
			if h.Schedule {
				remove("remove the schedule "+name, "the removal of the schedule", func(ctx context.Context, run *task.Run, g *gcp.GCP, write family.Access) (bool, error) {
					return g.RemoveSchedule(ctx, write, of)
				})
			}
			if h.Database {
				remove("take back what let "+name+" into the database", "the way out of the database", func(ctx context.Context, run *task.Run, g *gcp.GCP, write family.Access) (bool, error) {
					if run.Note("platform") == "" {
						return true, nil
					}
					ready, asked, err := g.LeaveDatabase(ctx, write, run.Note("platform"), instanceName(), name+"@"+h.Box+".iam.gserviceaccount.com", run.Note("leaving "+h.Box))
					run.SetNote("leaving "+h.Box, asked)
					return ready, err
				})
			}
			remove("remove the identity "+name+" runs as", "the removal of the identity", func(ctx context.Context, run *task.Run, g *gcp.GCP, write family.Access) (bool, error) {
				return g.RemoveIdentity(ctx, write, of)
			})
			kind := "service"
			if h.Job {
				kind = "job"
			}
			remove("remove the "+kind+" "+name, "the removal of the "+kind, func(ctx context.Context, run *task.Run, g *gcp.GCP, write family.Access) (bool, error) {
				return g.RemoveProgram(ctx, write, of, h.Job)
			})
		}
		plan.Steps = append(plan.Steps, c.cloudStep("Read back that nothing is left", waitShort,
			func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
				left, err := c.hasInCloud(ctx, read, in.Project, in.Component)
				if err != nil {
					return false, nil, err
				}
				ready, err := patient(run, "the reading of what was removed", len(left) == 0, nil)
				return ready, nil, err
			}))
		return plan, nil
	}}
}
