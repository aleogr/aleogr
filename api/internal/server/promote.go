package server

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/task"
)

// promoteKind is "Promote" (docs/layout.md, "Environment"; decisions 33 and
// 68): the versions that run in one environment are put to run in the one
// that receives from it, all components or some. The image is not copied:
// the environment that receives is let read the registry it is in.
const promoteKind = "promote"

// A version as it is written on the screen, and as a label may hold it.
var (
	versionWords = regexp.MustCompile(`^[A-Za-z0-9._-]{0,128}$`)
	versionLabel = regexp.MustCompile(`^[a-z0-9_-]{1,63}$`)
	wholeCommit  = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

// promoteInput is what the Environment screen sends: what it showed. The
// task reads everything again, and stops if it is no longer the same.
type promoteInput struct {
	Owner       string `json:"owner"`
	Name        string `json:"name"`
	Project     string `json:"project"`
	Environment string `json:"environment"`
	From        string `json:"from"`
	// Region is where the environment that receives is.
	Region string `json:"region"`
	// Confirmed: the operator gave the confirmation of its own that the
	// environment asks for in the project file.
	Confirmed  bool                `json:"confirmed,omitempty"`
	Components []promotedComponent `json:"components"`
}

type promotedComponent struct {
	Name string `json:"name"`
	Job  bool   `json:"job,omitempty"`
	// Image is what runs where the version comes from, as it was shown.
	Image string `json:"image"`
	// Version is how the screen writes it, when a digest names the image;
	// Now, how it writes what runs in the environment that receives. Both
	// are only said back.
	Version string `json:"version,omitempty"`
	Now     string `json:"now,omitempty"`
}

// said is the version in the words of the screen.
func (p promotedComponent) said(i gcp.Image) string {
	switch {
	case i.Tag == "" && p.Version != "":
		return p.Version
	case i.Tag == "":
		return strings.TrimPrefix(i.Digest, "sha256:")[:12]
	case wholeCommit.MatchString(i.Tag):
		return i.Tag[:7]
	}
	return i.Tag
}

// receives is what a promotion takes from a valid project file.
type receives struct {
	Name        string
	Here, There string // the regions of the two environments; empty: not in the file
	From        string // where the environment receives from; empty: it does not
	Confirm     bool
	Programs    []string // services and static sites
	Jobs        []string
}

func receivesInFile(content []byte, environment, from string) receives {
	var file struct {
		Name       string `json:"name"`
		Components []struct {
			Name string `json:"name"`
			Kind string `json:"kind"`
		} `json:"components"`
		Environments []struct {
			Name     string `json:"name"`
			Region   string `json:"region"`
			Versions struct {
				Source  string `json:"source"`
				From    string `json:"from"`
				Confirm bool   `json:"confirm"`
			} `json:"versions"`
		} `json:"environments"`
	}
	_ = json.Unmarshal(content, &file)
	out := receives{Name: file.Name}
	for _, c := range file.Components {
		switch c.Kind {
		case "service", "static":
			out.Programs = append(out.Programs, c.Name)
		case "job":
			out.Jobs = append(out.Jobs, c.Name)
		}
	}
	for _, e := range file.Environments {
		if e.Name == from {
			out.There = e.Region
		}
		if e.Name == environment {
			out.Here = e.Region
			if e.Versions.Source == "promoted" {
				out.From, out.Confirm = e.Versions.From, e.Versions.Confirm
			}
		}
	}
	return out
}

func (c *connections) promoteTask() task.Kind {
	file := task.Need{Vendor: "github"}
	needs := []task.Need{file, {Vendor: "gcp"}, {Vendor: "gcp", Write: true}}
	return task.Kind{Needs: needs, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in promoteInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("promoting takes the repository, the project, the two environments and the components")
		}
		switch {
		case !accountName.MatchString(in.Owner) || !repositoryName.MatchString(in.Name) || in.Name == "." || in.Name == "..":
			return task.Plan{}, errors.New("not a repository at GitHub")
		case !shortName.MatchString(in.Project) || !shortName.MatchString(in.Environment) || !shortName.MatchString(in.From) || in.From == in.Environment:
			return task.Plan{}, errors.New("not the short names of a project and of two environments")
		case !regionName.MatchString(in.Region):
			return task.Plan{}, errors.New("not a region of the cloud")
		case len(in.Components) == 0:
			return task.Plan{}, errors.New("promoting takes at least one component")
		case len(in.Components) > initializeServices:
			return task.Plan{}, errors.New("too many components for one promotion")
		}
		images := map[string]gcp.Image{}
		// The registries the images are in, each once.
		var registries []gcp.Image
		for _, p := range in.Components {
			i, ok := gcp.ParseImage(p.Image)
			switch {
			case !shortName.MatchString(p.Name) || images[p.Name].Box != "":
				return task.Plan{}, errors.New("not the names of the components, each once")
			case !versionWords.MatchString(p.Version) || !versionWords.MatchString(p.Now):
				return task.Plan{}, errors.New("not a version of " + p.Name)
			case !ok:
				return task.Plan{}, errors.New(p.Name + " runs no version of this project in " + in.From + ": there is nothing to promote")
			}
			images[p.Name] = i
			registry := gcp.Image{Region: i.Region, Box: i.Box, Registry: i.Registry}
			if !slices.Contains(registries, registry) {
				registries = append(registries, registry)
			}
		}

		full := in.Owner + "/" + in.Name
		link := "/console/projects/" + in.Project + "/" + in.Environment
		plan := task.Plan{Name: "Promote from " + in.From, Project: in.Project, Environment: in.Environment}
		for _, r := range registries {
			plan.Before = append(plan.Before, task.Line{What: "Permission on the image registry " + r.Registry + ": what runs the programs of " + in.Environment +
				" may read it, and nothing else. Given only if it is not there yet", Where: "Google Cloud · " + r.Region})
		}
		for _, p := range in.Components {
			what := "Service "
			if p.Job {
				what = "Job "
			}
			line := what + in.Project + "-" + p.Name + ": takes the version " + p.said(images[p.Name]) + ", the exact image that runs in " + in.From
			if p.Now == "" {
				line += ". It has no version now"
			} else {
				line += ". It takes the place of " + p.Now
			}
			if p.Job {
				line += ". The job is not started"
			}
			plan.Before = append(plan.Before, task.Line{What: line, Where: "Google Cloud"})
		}
		plan.Cost = "No cost"
		plan.CostNote = "A permission costs nothing, and the image is not copied: it stays in the registry it is in. A service that sleeps costs nothing, and a job costs nothing while it is not running."
		if slices.ContainsFunc(registries, func(r gcp.Image) bool { return r.Region != in.Region }) {
			// What the vendor charges for this was not read (docs/facts.md).
			plan.Cost = "Not priced"
			plan.CostNote += " The image is read from another region, and the vendor may charge for that: the console does not know how much."
		}

		box := func(name string) func(p promotedComponent, run *task.Run) gcp.Placed {
			return func(p promotedComponent, run *task.Run) gcp.Placed {
				return gcp.Placed{Box: run.Note("box " + name), Region: run.Note("region " + name), Name: in.Project + "-" + p.Name, Job: p.Job}
			}
		}
		here, there := box(in.Environment), box(in.From)
		wanted := func(p promotedComponent, run *task.Run) gcp.Running {
			return gcp.Running{Image: run.Note("image " + p.Name), Version: run.Note("version " + p.Name)}
		}

		plan.Steps = []task.StepDef{
			{Name: "Read the project file again", Vendor: "github", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
				if c.GitHub == nil {
					return task.Result{}, &family.Error{Kind: family.NotConnected, Detail: "the connection with GitHub is not configured"}
				}
				read, err := run.Access(file)
				if err != nil {
					return task.Result{}, err
				}
				got, err := c.GitHub.ProjectFile(ctx, read.Token, in.Owner, in.Name)
				if err != nil {
					return task.Result{}, err
				}
				refused := func(why string) (task.Result, error) {
					return task.Result{}, &family.Error{Kind: family.Refused, Detail: why + "; nothing was changed"}
				}
				switch {
				case got == nil:
					return task.Result{}, &family.Error{Kind: family.NotFound, Detail: "there is no project file in " + full}
				case len(project.Check(got.Content)) > 0:
					return refused("the project file is not valid")
				}
				says := receivesInFile(got.Content, in.Environment, in.From)
				switch {
				case says.Name != in.Project:
					return refused(full + " is not the repository of the project " + in.Project)
				case says.From != in.From || says.Here == "" || says.There == "":
					return refused("the project file does not say that " + in.Environment + " receives its versions from " + in.From)
				case says.Here != in.Region:
					return refused("the project file now puts " + in.Environment + " in another region")
				case says.Confirm && !in.Confirmed:
					return refused(in.Environment + " asks for its own confirmation, and it was not given")
				}
				for _, p := range in.Components {
					of := says.Programs
					if p.Job {
						of = says.Jobs
					}
					if !slices.Contains(of, p.Name) {
						return refused("the project file no longer has the component " + p.Name + " as it was shown")
					}
				}
				run.SetNote("region "+in.Environment, says.Here)
				run.SetNote("region "+in.From, says.There)
				return task.Result{}, nil
			}},
			c.cloudStep("Find what runs in "+in.From+", by its exact digest", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					boxes, err := c.GCP.Boxes(ctx, read)
					if err != nil {
						return false, nil, err
					}
					ours := map[string]bool{}
					for _, b := range boxes {
						if !b.Managed || b.Labels[cloud.LabelProject] != in.Project {
							continue
						}
						ours[b.ID] = true
						if e := b.Labels[cloud.LabelEnvironment]; e == in.Environment || e == in.From {
							run.SetNote("box "+e, b.ID)
						}
					}
					for _, e := range []string{in.From, in.Environment} {
						if run.Note("box "+e) == "" {
							return false, nil, &family.Error{Kind: family.NotFound, Detail: e + " is not in the cloud; nothing was changed"}
						}
					}
					for _, p := range in.Components {
						i := images[p.Name]
						// Only what this project keeps in a box of its own.
						if !ours[i.Box] {
							return false, nil, &family.Error{Kind: family.Refused, Detail: "the image of " + p.Name + " is not in a box of this project; nothing was changed"}
						}
						now, err := g.Runs(ctx, read, there(p, run))
						switch {
						case err != nil:
							return false, nil, err
						case now.Image != p.Image:
							return false, nil, &family.Error{Kind: family.Refused,
								Detail: p.Name + " runs another version in " + in.From + " since this was shown. Nothing was changed; start again from the environment"}
						case !now.Fine:
							return false, nil, &family.Error{Kind: family.Refused, Detail: p.Name + " is not running well in " + in.From + "; nothing was changed"}
						}
						if i, err = g.Digest(ctx, read, i); err != nil {
							return false, nil, err
						}
						name := i.Tag
						if name == "" {
							name = now.Version
						}
						if !versionLabel.MatchString(name) {
							name = "" // the digest tells it, then
						}
						run.SetNote("image "+p.Name, i.Exact())
						run.SetNote("version "+p.Name, name)
					}
					place, err := g.Above(ctx, read, run.Note("box "+in.Environment))
					if err != nil {
						return false, nil, err
					}
					run.SetNote("number", place.Number)
					return true, nil, nil
				}),
		}
		for _, r := range registries {
			plan.Steps = append(plan.Steps, c.cloudStep("Let "+in.Environment+" read the image registry "+r.Registry, waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					return true, nil, g.EnsureReader(ctx, write, r, run.Note("number"))
				}))
		}
		for _, p := range in.Components {
			name := in.Project + "-" + p.Name
			plan.Steps = append(plan.Steps, c.cloudStep("Put the version "+p.said(images[p.Name])+" to run in "+name, waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					failed := "failed " + p.Name
					ready, err := g.EnsureVersion(ctx, write, here(p, run), wanted(p, run), run.Note(failed) != "")
					run.SetNote(failed, "")
					if err != nil {
						// Sent once more the next time: after a wait, when the
						// permission may not be known yet, or on "Continue".
						run.SetNote(failed, "yes")
						if gcp.NotReadYet(err) && len(run.Note("rounds "+name)) < promoteRounds {
							err = nil
						}
					}
					ready, err = patient(run, name, ready, err)
					return ready, []task.Item{{Name: name, Kind: map[bool]string{true: cloud.Job, false: cloud.Service}[p.Job]}}, err
				}))
		}
		plan.Steps = append(plan.Steps, c.cloudStep("Read the environment back, version by version", waitShort,
			func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
				for _, p := range in.Components {
					now, err := g.Runs(ctx, read, here(p, run))
					if err != nil {
						return false, nil, err
					}
					if want := wanted(p, run); !now.Fine || now.Image != want.Image || now.Version != want.Version {
						return false, nil, errors.New("read back, " + p.Name + " does not run the version that was promoted")
					}
				}
				return true, []task.Item{{Name: in.Environment, Kind: "environment", Link: link}}, nil
			}))
		return plan, nil
	}}
}

// How many rounds of waitShort the vendor is given to know the permission
// to read the image: about two minutes.
const promoteRounds = 24
