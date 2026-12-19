package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/aleogr/aleogr/api/internal/automation"
	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/task"
)

// initializeKind is "Initialize" (docs/layout.md, "Environment"): it takes
// an environment that is in the project file and not in the cloud, and
// gives it its box (roadmap step 2.7): the folder of the project, the box,
// the image registry, each service, closed, running the vendor's sample
// image (part B), and what lets the automation of the project publish
// with no stored key (part C). The address, the database, jobs and static
// sites come with the next parts.
//
// Every step looks before it makes: run again on an environment that is
// already in the cloud, with the same box, it creates only what is
// missing.
const initializeKind = "initialize environment"

// How many times in a row a step of "Initialize" may find its thing not
// ready: ten minutes of waitShort. A service the vendor has just switched
// on answers "not switched on" for a while; one that never comes stops the
// task with the reason, and "Continue" tries again.
const initializeRounds = 120

// patient counts the rounds a step was not ready, and gives up after
// initializeRounds.
func patient(run *task.Run, what string, ready bool, err error) (bool, error) {
	if err != nil || ready {
		run.SetNote("rounds "+what, "")
		return ready, err
	}
	rounds := len(run.Note("rounds "+what)) + 1
	if rounds > initializeRounds {
		run.SetNote("rounds "+what, "")
		return false, errors.New(what + " is still not ready at the vendor after ten minutes; nothing was undone")
	}
	run.SetNote("rounds "+what, strings.Repeat(".", rounds))
	return false, nil
}

// What lets the automation of the project in with no key (decision 64,
// docs/naming.md): the pool and its provider, and the account it acts as.
const (
	trustPool     = automation.TrustPool
	trustProvider = automation.TrustProvider
	publisherName = automation.Publisher
	githubIssuer  = "https://token.actions.githubusercontent.com"
)

// A branch name that may be written inside the condition of the trust.
var branchName = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,100}$`)

// How many services one environment may bring.
const initializeServices = 30

var (
	regionName = regexp.MustCompile(`^[a-z]+(-[a-z]+)+[0-9]$`)
	boxSuffix  = regexp.MustCompile(`^[a-z0-9]{4}$`)
)

// initializeInput is what the Environment screen sends: what it read in
// the project file and showed. The task reads the file again and stops if
// it no longer says the same.
type initializeInput struct {
	Owner       string `json:"owner"`
	Name        string `json:"name"`
	Project     string `json:"project"`
	Environment string `json:"environment"`
	Region      string `json:"region"`
	// Suffix ends the name of the box (decision 21). The screen draws it,
	// so that the plan is the same each time it is asked again.
	Suffix string `json:"suffix"`
	// Services are the names of the components of kind service.
	Services []string `json:"services"`
}

// environmentBox is the name of the box of an environment (docs/naming.md).
func environmentBox(project, environment, suffix string) string {
	return "aleogr-" + environment + "-" + project + "-" + suffix
}

// asInFile reads, from a valid project file, what "Initialize" builds on.
func asInFile(content []byte, environment string) (name, region string, services []string, there bool) {
	var file struct {
		Name       string `json:"name"`
		Components []struct {
			Name string `json:"name"`
			Kind string `json:"kind"`
		} `json:"components"`
		Environments []struct {
			Name   string `json:"name"`
			Region string `json:"region"`
		} `json:"environments"`
	}
	_ = json.Unmarshal(content, &file)
	for _, c := range file.Components {
		if c.Kind == "service" {
			services = append(services, c.Name)
		}
	}
	slices.Sort(services)
	for _, e := range file.Environments {
		if e.Name == environment {
			return file.Name, e.Region, services, true
		}
	}
	return file.Name, "", services, false
}

func (c *connections) initializeTask() task.Kind {
	file := task.Need{Vendor: "github"}
	needs := []task.Need{file, {Vendor: "gcp"}, {Vendor: "gcp", Write: true}}
	return task.Kind{Needs: needs, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in initializeInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("initializing takes the repository, the project, the environment and what the project file says of it")
		}
		services := slices.Clone(in.Services)
		slices.Sort(services)
		switch {
		case !accountName.MatchString(in.Owner) || !repositoryName.MatchString(in.Name) || in.Name == "." || in.Name == "..":
			return task.Plan{}, errors.New("not a repository at GitHub")
		case !shortName.MatchString(in.Project) || !shortName.MatchString(in.Environment) || len(in.Project)+len(in.Environment) > 17:
			return task.Plan{}, errors.New("not the short names of a project and of an environment")
		case !regionName.MatchString(in.Region):
			return task.Plan{}, errors.New("not a region of the cloud")
		case !boxSuffix.MatchString(in.Suffix):
			return task.Plan{}, errors.New("initializing takes the 4 characters that end the name of the box")
		case len(services) > initializeServices:
			return task.Plan{}, errors.New("too many services for one environment")
		}
		for i, s := range services {
			if !shortName.MatchString(s) || (i > 0 && services[i-1] == s) {
				return task.Plan{}, errors.New("not the names of the services of a project")
			}
		}
		full := in.Owner + "/" + in.Name
		box := environmentBox(in.Project, in.Environment, in.Suffix)
		labels := map[string]string{cloud.LabelManaged: "true", cloud.LabelProject: in.Project, cloud.LabelEnvironment: in.Environment}
		where := "Google Cloud · " + in.Region
		link := "/console/projects/" + in.Project + "/" + in.Environment

		// The screens write the environment and the project beside the name.
		plan := task.Plan{Name: "Initialize", Project: in.Project, Environment: in.Environment}
		plan.Before = []task.Line{
			{What: "Folder " + in.Project + ": holds the boxes of this project. Created only if it is not there yet", Where: "Google Cloud"},
			{What: "Box " + box + ": holds everything of this environment", Where: "Google Cloud"},
			{What: "Image registry " + in.Project + ": where the versions of this environment are kept. Born empty", Where: where},
		}
		for _, s := range services {
			plan.Before = append(plan.Before, task.Line{
				What:  "Service " + in.Project + "-" + s + ": closed, asleep while nobody calls it, running the vendor's sample page until the project publishes its first version",
				Where: where})
		}
		plan.Before = append(plan.Before,
			task.Line{What: "Trust in GitHub: lets in the repository " + full + " alone, and only from its main line. No key is stored anywhere", Where: "Google Cloud"},
			task.Line{What: "Account " + publisherName + ": what the automation of the project acts as. It may only write to this registry and put a version to run in these services",
				Where: "Google Cloud"})
		plan.Cost = "No cost"
		plan.CostNote = "A folder, a box and an identity cost nothing. The registry is born empty, and the first 0.5 GB kept are free. " +
			"A service that sleeps costs nothing; the sample page is called by nobody, since the service is closed."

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
				switch {
				case got == nil:
					return task.Result{}, &family.Error{Kind: family.NotFound, Detail: "there is no project file in " + full}
				case len(project.Check(got.Content)) > 0:
					return task.Result{}, &family.Error{Kind: family.Refused, Detail: "the project file is not valid; an environment is initialized from a valid one"}
				}
				name, region, has, there := asInFile(got.Content, in.Environment)
				switch {
				case name != in.Project:
					return task.Result{}, &family.Error{Kind: family.Refused, Detail: full + " is not the repository of the project " + in.Project}
				case !there:
					return task.Result{}, &family.Error{Kind: family.Refused, Detail: "the project file has no environment " + in.Environment + " any more; nothing was created"}
				case region != in.Region || !slices.Equal(has, services):
					return task.Result{}, &family.Error{Kind: family.Refused,
						Detail: "the project file changed since this was shown: the region or the services are no longer the same. Nothing was created; start again from the environment"}
				}
				// Who the vendor of the repository says it is, by number: a name
				// can be taken by someone else, a number cannot (docs/facts.md).
				repo, err := c.GitHub.Repository(ctx, read.Token, in.Owner, in.Name)
				switch {
				case err != nil:
					return task.Result{}, err
				case repo == nil || repo.ID == "" || repo.OwnerID == "" || !branchName.MatchString(repo.MainLine):
					return task.Result{}, &family.Error{Kind: family.Unavailable, Detail: "GitHub did not say the numbers and the main line of " + full + "; nothing was created"}
				}
				run.SetNote("repository", repo.ID)
				run.SetNote("owner", repo.OwnerID)
				run.SetNote("main line", repo.MainLine)
				return task.Result{}, nil
			}},
			c.cloudStep("Read where the console's box sits and who pays for it", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					if c.OwnBox == nil {
						return false, nil, errors.New("the console does not know its own box here: it creates a box only where it runs in the cloud")
					}
					boxes, err := c.GCP.Boxes(ctx, read)
					if err != nil {
						return false, nil, err
					}
					for _, b := range boxes {
						if b.Managed && b.ID != box && b.Labels[cloud.LabelProject] == in.Project && b.Labels[cloud.LabelEnvironment] == in.Environment {
							return false, nil, &family.Error{Kind: family.Refused,
								Detail: "this environment is already in the cloud, in the box " + b.ID + "; nothing was created"}
						}
					}
					own, err := c.OwnBox(ctx)
					if err != nil {
						return false, nil, errors.New("the console could not find its own box: " + err.Error())
					}
					place, err := g.Place(ctx, write, own)
					if err != nil {
						return false, nil, err
					}
					switch {
					case place.Payer == "":
						return false, nil, errors.New("nobody pays for the console's own box, so nobody would pay for this one; nothing was created")
					case place.Organization == "":
						return false, nil, errors.New("the console's box is in no organization: the folder of a project sits right under one; nothing was created")
					}
					folder, err := g.Folder(ctx, write, place.Organization, in.Project)
					if err != nil {
						return false, nil, err
					}
					if folder == "" {
						may, err := g.MayMakeFolders(ctx, write, place.Organization)
						if err != nil {
							return false, nil, err
						}
						if !may {
							return false, nil, &family.Error{Kind: family.Refused, Detail: "your account may not create a folder in the organization yet. " +
								"Give it the role \"Folder Creator\" in the organization, then continue; nothing was created"}
						}
					}
					run.SetNote("organization", place.Organization)
					run.SetNote("payer", place.Payer)
					return true, nil, nil
				}),
			c.cloudStep("Create the folder "+in.Project+", if it is not there", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					folder, asked, err := g.EnsureFolder(ctx, write, run.Note("organization"), in.Project, run.Note("folder asked") != "")
					if asked {
						run.SetNote("folder asked", "yes")
					}
					if err != nil || folder == "" {
						return false, nil, err
					}
					run.SetNote("folder", folder)
					if run.Note("folder asked") == "" {
						return true, nil, nil
					}
					return true, []task.Item{{Name: in.Project, Kind: "folder"}}, nil
				}),
			c.cloudStep("Create the box "+box, waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					_, ready, asked, err := g.EnsureBox(ctx, write, gcp.NewBox{ID: box, Name: in.Project + " " + in.Environment,
						Parent: run.Note("folder"), Payer: run.Note("payer"), Labels: labels}, run.Note("box asked") != "")
					if asked {
						run.SetNote("box asked", "yes")
					}
					return ready, []task.Item{{Name: box, Kind: "box"}}, err
				}),
			c.cloudStep("Switch on the services of the vendor the environment uses", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					ready, err := g.EnsureServices(ctx, write, box, gcp.EnvironmentServices())
					return ready, nil, err
				}),
			c.cloudStep("Create the image registry "+in.Project, waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					ready, err := g.EnsureRegistry(ctx, write, gcp.Registry{Box: box, Name: in.Project, Region: in.Region, Labels: labels})
					ready, err = patient(run, "the image registry "+in.Project, ready, err)
					return ready, []task.Item{{Name: in.Project, Kind: cloud.ImageRegistry}}, err
				}),
		}
		for _, s := range services {
			name, of := in.Project+"-"+s, map[string]string{cloud.LabelComponent: s}
			for k, v := range labels {
				of[k] = v
			}
			plan.Steps = append(plan.Steps, c.cloudStep("Create the service "+name+", closed", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					ready, err := g.EnsureService(ctx, write, gcp.Program{Box: box, Name: name, Region: in.Region, Image: gcp.Placeholder, Labels: of})
					ready, err = patient(run, "the service "+name, ready, err)
					return ready, []task.Item{{Name: name, Kind: cloud.Service}}, err
				}))
		}
		mark := cloud.Mark(labels)
		plan.Steps = append(plan.Steps,
			c.cloudStep("Let the repository "+full+" in: only it, only from its main line", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					pool, ready, err := g.EnsureTrust(ctx, write, gcp.Trust{Box: box, Pool: trustPool, Provider: trustProvider, Issuer: githubIssuer, Mark: mark,
						Mapping: map[string]string{"google.subject": "assertion.sub", "attribute.repository_id": "assertion.repository_id"},
						Condition: "assertion.repository_id == '" + run.Note("repository") + "' && assertion.repository_owner_id == '" + run.Note("owner") +
							"' && assertion.ref == 'refs/heads/" + run.Note("main line") + "'"})
					if ready {
						run.SetNote("pool", pool)
					}
					ready, err = patient(run, "the trust in the repository", ready, err)
					return ready, []task.Item{{Name: trustPool, Kind: "trust"}}, err
				}),
			c.cloudStep("Create the account "+publisherName+", which may only publish here", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					runs := make([]string, len(services))
					for i, s := range services {
						runs[i] = in.Project + "-" + s
					}
					ready, err := g.EnsurePublisher(ctx, write, gcp.Publisher{Box: box, Name: publisherName, Region: in.Region, Registry: in.Project, Services: runs, Mark: mark,
						Member: "principalSet://iam.googleapis.com/" + run.Note("pool") + "/attribute.repository_id/" + run.Note("repository")})
					ready, err = patient(run, "the account "+publisherName, ready, err)
					return ready, []task.Item{{Name: publisherName, Kind: "account"}}, err
				}))
		plan.Steps = append(plan.Steps, c.cloudStep("Read the environment back, as its screen will", waitShort,
			func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
				reading, err := c.GCP.Resources(ctx, read, box)
				if err != nil {
					return false, nil, err
				}
				seen := map[string]bool{}
				for _, res := range reading.Resources {
					if res.Managed && (res.Kind == cloud.Service || res.Kind == cloud.ImageRegistry) {
						seen[res.Kind+" "+res.Name] = true
					}
				}
				var lost []string
				if !seen[cloud.ImageRegistry+" "+in.Project] {
					lost = append(lost, "the image registry "+in.Project)
				}
				for _, s := range services {
					if !seen[cloud.Service+" "+in.Project+"-"+s] {
						lost = append(lost, "the service "+in.Project+"-"+s)
					}
				}
				if len(lost) > 0 {
					return false, nil, errors.New("read back, the box does not show " + strings.Join(lost, ", ") + " as managed")
				}
				return true, []task.Item{{Name: in.Environment, Kind: "environment", Link: link}}, nil
			}))
		return plan, nil
	}}
}

// InitializeReadyPath tells, before an environment is initialized, what
// only the operator can settle: whether the account may create the folder
// of the project, when it is not there yet.
const InitializeReadyPath = "/api/initialize/ready"

// initializeReady only reads. When the vendor does not say, the answer is
// "unknown" and the task finds out in its second step, before it makes
// anything.
func (c *connections) initializeReady(w http.ResponseWriter, r *http.Request) {
	access, err := c.gcp.use(w, r)
	if err != nil {
		c.gcp.refuse(w, r, err)
		return
	}
	answer := map[string]any{"folder": "unknown", "readAt": c.Now().UTC()}
	project := r.URL.Query().Get("project")
	if c.OwnBox != nil && shortName.MatchString(project) {
		if own, err := c.OwnBox(r.Context()); err == nil {
			if place, err := c.GCP.Above(r.Context(), access, own); err == nil && place.Organization != "" {
				if folder, err := c.GCP.Folder(r.Context(), access, place.Organization, project); err == nil && folder != "" {
					answer["folder"] = "yes"
				} else if err == nil {
					if may, err := c.GCP.MayMakeFolders(r.Context(), access, place.Organization); err == nil {
						answer["folder"] = map[bool]string{true: "yes", false: "no"}[may]
					}
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, answer)
}
