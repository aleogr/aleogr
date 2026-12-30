package server

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/aleogr/aleogr/api/internal/door"
	doorcf "github.com/aleogr/aleogr/api/internal/door/cloudflare"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strconv"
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
// with no stored key (part C), the address behind its door (part D), and
// each static site and each job (part E). A static site is a small service
// (decision 57); a job is made and not started. The schedule of a job and
// the database come with the next deliveries.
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

// What lets the door of an environment call its services (decisions 56
// and 65, docs/naming.md): the pool and its provider, and the account the
// door acts as.
const (
	doorPool     = "door"
	doorProvider = "access"
	doorAccount  = "aleogr-door"
)

// What starts the jobs of an environment at their time (docs/naming.md):
// the account the schedules act as. A schedule has the name of its job and
// tells its time in UTC (docs/project-config.md). The vendor charges each
// schedule past the third of the billing account (docs/facts.md).
const (
	starterName   = "aleogr-scheduler"
	scheduleZone  = "Etc/UTC"
	freeSchedules = 3
	priceSchedule = 100_000 // millionths of a dollar a month
)

// Five fields of a cron expression, as the project file takes them.
var cronWhen = regexp.MustCompile(`^[0-9A-Za-z*/,-]+( [0-9A-Za-z*/,-]+){4}$`)

// A branch name that may be written inside the condition of the trust.
var branchName = regexp.MustCompile(`^[A-Za-z0-9._/-]{1,100}$`)

// databaseVariables are the names a program that uses the database finds
// it by: where it is, its name, and the user the program signs in as.
// None is a secret (decision 67).
var databaseVariables = []string{"DATABASE_HOST", "DATABASE_NAME", "DATABASE_USER"}

// How many programs (services, static sites and jobs) one environment
// may bring.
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
	// Sites are the names of the components of kind static site: each is
	// a small service that hands out its files (decision 57).
	Sites []string `json:"sites,omitempty"`
	// Jobs are the names of the components of kind job.
	Jobs []string `json:"jobs,omitempty"`
	// Schedules tell when each job that starts by itself does, in UTC: the
	// name of the job and five cron fields. A job that only runs on demand
	// is absent.
	Schedules map[string]string `json:"schedules,omitempty"`
	// Elsewhere is how many schedules the screen counted outside this
	// environment, in every box the connection sees. Absent: not counted,
	// and the plan shows the most the schedules may cost.
	Elsewhere *int `json:"elsewhere,omitempty"`
	// Database names the services and the jobs that use the database of
	// the environment, when it lives in the shared instance (decision 67).
	// Absent: no database is made here.
	Database []string `json:"database,omitempty"`
	// Door says how each service or site is reached at the address of the
	// environment: "main" or "path". Absent: no address is made.
	Door map[string]string `json:"door,omitempty"`
	// Guest tells that the address of a first guest comes beside this
	// input. It says only that there is one, never who.
	Guest bool `json:"guest,omitempty"`
	// From names the environment this one receives its versions from, when
	// it receives them by promotion. The automation of the project never
	// publishes here, so nothing is made to let it in. Absent: the
	// environment takes the newest version by itself.
	From string `json:"from,omitempty"`
}

// at names the vendor a step is shown under, when it is not the one whose
// access it takes.
func at(vendor string, step task.StepDef) task.StepDef {
	step.Vendor = vendor
	return step
}

// leads lays out where the door of an environment leads: the service
// reached as "main" at the root, each one reached as "path" under its
// own name.
func leads(reach map[string]string) []struct{ Service, Path string } {
	var out []struct{ Service, Path string }
	for service, how := range reach {
		if how == "main" {
			out = append(out, struct{ Service, Path string }{service, "/"})
		} else {
			out = append(out, struct{ Service, Path string }{service, "/" + service})
		}
	}
	slices.SortFunc(out, func(a, b struct{ Service, Path string }) int { return strings.Compare(a.Path, b.Path) })
	return out
}

// environmentBox is the name of the box of an environment (docs/naming.md).
func environmentBox(project, environment, suffix string) string {
	return "aleogr-" + environment + "-" + project + "-" + suffix
}

// inFile is what "Initialize" builds on, read from a valid project file.
type inFile struct {
	Name, Region          string
	Services, Sites, Jobs []string
	// Reach is how each service or site is reached at the address of the
	// environment, when the environment is closed and under the console's
	// domain: only then does "Initialize" make its door. Otherwise nil.
	Reach map[string]string
	// Schedules: when each job that starts by itself does. A job that only
	// runs on demand is absent.
	Schedules map[string]string
	// Database: the services and the jobs that use the database of the
	// environment, when it lives in the shared instance. Otherwise nil.
	Database []string
	// There: the file has the environment.
	There bool
}

// asInFile reads, from a valid project file, what "Initialize" builds on.
func asInFile(content []byte, environment string) inFile {
	var file struct {
		Name       string `json:"name"`
		Components []struct {
			Name     string  `json:"name"`
			Kind     string  `json:"kind"`
			Address  string  `json:"address"`
			Schedule *string `json:"schedule"`
			Database string  `json:"database"`
		} `json:"components"`
		Environments []struct {
			Name    string `json:"name"`
			Region  string `json:"region"`
			Access  string `json:"access"`
			Address struct {
				Kind string `json:"kind"`
			} `json:"address"`
			Database *struct {
				Instance string `json:"instance"`
			} `json:"database"`
		} `json:"environments"`
	}
	_ = json.Unmarshal(content, &file)
	out := inFile{Name: file.Name}
	reached := map[string]string{}
	var using []string
	for _, c := range file.Components {
		if (c.Kind == "service" || c.Kind == "job") && c.Database == "project" {
			using = append(using, c.Name)
		}
		switch c.Kind {
		case "service":
			out.Services = append(out.Services, c.Name)
		case "static":
			out.Sites = append(out.Sites, c.Name)
		case "job":
			out.Jobs = append(out.Jobs, c.Name)
			if c.Schedule != nil && *c.Schedule != "" {
				if out.Schedules == nil {
					out.Schedules = map[string]string{}
				}
				out.Schedules[c.Name] = *c.Schedule
			}
			continue
		default:
			continue
		}
		if c.Address == "main" || c.Address == "path" {
			reached[c.Name] = c.Address
		}
	}
	slices.Sort(out.Services)
	slices.Sort(out.Sites)
	slices.Sort(out.Jobs)
	slices.Sort(using)
	for _, e := range file.Environments {
		if e.Name == environment {
			if e.Database != nil && e.Database.Instance == "shared" && len(using) > 0 {
				out.Database = using
			}
			if e.Access == "closed" && e.Address.Kind == "aleogr" && len(reached) > 0 {
				out.Reach = reached
			}
			out.Region, out.There = e.Region, true
			return out
		}
	}
	return out
}

func (c *connections) initializeTask() task.Kind {
	file := task.Need{Vendor: "github"}
	needs := []task.Need{file, {Vendor: "gcp"}, {Vendor: "gcp", Write: true}}
	return task.Kind{Needs: needs, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in initializeInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("initializing takes the repository, the project, the environment and what the project file says of it")
		}
		services, sites, jobs := slices.Clone(in.Services), slices.Clone(in.Sites), slices.Clone(in.Jobs)
		slices.Sort(services)
		slices.Sort(sites)
		slices.Sort(jobs)
		// Everything that runs as a service, and every program: a name
		// is of one alone.
		runs := slices.Sorted(slices.Values(slices.Concat(services, sites)))
		programs := slices.Sorted(slices.Values(slices.Concat(runs, jobs)))
		switch {
		case !accountName.MatchString(in.Owner) || !repositoryName.MatchString(in.Name) || in.Name == "." || in.Name == "..":
			return task.Plan{}, errors.New("not a repository at GitHub")
		case !shortName.MatchString(in.Project) || !shortName.MatchString(in.Environment) || len(in.Project)+len(in.Environment) > 17:
			return task.Plan{}, errors.New("not the short names of a project and of an environment")
		case !regionName.MatchString(in.Region):
			return task.Plan{}, errors.New("not a region of the cloud")
		case !boxSuffix.MatchString(in.Suffix):
			return task.Plan{}, errors.New("initializing takes the 4 characters that end the name of the box")
		case len(programs) > initializeServices:
			return task.Plan{}, errors.New("too many services, static sites and jobs for one environment")
		}
		for i, s := range programs {
			if !shortName.MatchString(s) || (i > 0 && programs[i-1] == s) {
				return task.Plan{}, errors.New("not the names of the services, static sites and jobs of a project")
			}
		}
		for j, when := range in.Schedules {
			if !slices.Contains(jobs, j) || !cronWhen.MatchString(when) || len(when) > 100 {
				return task.Plan{}, errors.New("a schedule is of a job of the environment and tells five cron fields")
			}
		}
		if in.Elsewhere != nil && (*in.Elsewhere < 0 || *in.Elsewhere > 10000) {
			return task.Plan{}, errors.New("not a count of schedules")
		}
		scheduled := slices.Sorted(maps.Keys(in.Schedules))
		using := slices.Clone(in.Database)
		slices.Sort(using)
		box := environmentBox(in.Project, in.Environment, in.Suffix)
		for i, s := range using {
			if !(slices.Contains(services, s) || slices.Contains(jobs, s)) || (i > 0 && using[i-1] == s) {
				return task.Plan{}, errors.New("the database is used by services and jobs of the environment")
			}
			// The vendor takes at most 63 characters for the name of a user.
			if len(in.Project+"-"+s+"@"+box+".iam") > 63 {
				return task.Plan{}, errors.New("the names of the project, the environment and " + s + " are too long together for a user of the database")
			}
		}
		if in.Database != nil && len(using) == 0 {
			return task.Plan{}, errors.New("a database is made for at least one service or job that uses it")
		}
		// The network of the shared platform has a place in one region
		// only: a program plugs in from the same region (docs/facts.md).
		if len(using) > 0 && in.Region != platformRegion {
			return task.Plan{}, errors.New("the shared instance is reached only from " + platformRegion + " for now; this environment is in " + in.Region)
		}
		database := in.Project + "_" + in.Environment + "_" + in.Suffix
		mains := 0
		for s, how := range in.Door {
			if !slices.Contains(runs, s) || (how != "main" && how != "path") {
				return task.Plan{}, errors.New("the address leads only to services and static sites of the environment, as \"main\" or as \"path\"")
			}
			if how == "main" {
				mains++
			}
		}
		if mains > 1 || (in.Door != nil && len(in.Door) == 0) {
			return task.Plan{}, errors.New("the address leads to at least one service, and to one alone as \"main\"")
		}
		// The door is made only where the console can make one: with the
		// second token of Cloudflare in place.
		withDoor := len(in.Door) > 0 && c.Door.Configured()
		if in.Guest && !withDoor {
			return task.Plan{}, errors.New("a first guest goes on the guest list of an address, and this environment gets none here")
		}
		doorName := door.Name(in.Project, in.Environment)
		short := in.Project + "-" + in.Environment
		full := in.Owner + "/" + in.Name
		labels := map[string]string{cloud.LabelManaged: "true", cloud.LabelProject: in.Project, cloud.LabelEnvironment: in.Environment}
		where := "Google Cloud · " + in.Region
		link := "/console/projects/" + in.Project + "/" + in.Environment

		// The screens write the environment and the project beside the name.
		plan := task.Plan{Name: "Initialize", Project: in.Project, Environment: in.Environment}
		// What ends the sample: the automation, or a promotion.
		until := "the project publishes its first version"
		if in.From != "" {
			until = "a version is promoted from " + in.From
		}
		plan.Before = []task.Line{
			{What: "Folder " + in.Project + ": holds the boxes of this project. Created only if it is not there yet", Where: "Google Cloud"},
			{What: "Box " + box + ": holds everything of this environment", Where: "Google Cloud"},
		}
		// A promoted version stays in the registry it came from (decision 68).
		if in.From == "" {
			plan.Before = append(plan.Before,
				task.Line{What: "Image registry " + in.Project + ": where the versions of this environment are kept. Born empty", Where: where})
		}
		for _, s := range services {
			plan.Before = append(plan.Before, task.Line{
				What:  "Service " + in.Project + "-" + s + ": closed, asleep while nobody calls it, running the vendor's sample page until " + until,
				Where: where})
		}
		for _, s := range sites {
			plan.Before = append(plan.Before, task.Line{
				What:  "Static site " + in.Project + "-" + s + ": a small service that hands out the files of the site. Closed, asleep while nobody calls it, showing the vendor's sample page until " + until,
				Where: where})
		}
		for _, j := range jobs {
			starts := "It only runs when someone starts it"
			if in.Schedules[j] != "" {
				starts = "Its schedule starts it"
			}
			plan.Before = append(plan.Before, task.Line{
				What:  "Job " + in.Project + "-" + j + ": a program that runs, ends and stops. It is made and not started here, holding the vendor's sample until " + until + ". " + starts,
				Where: where})
		}
		// Each schedule past the third of the billing account is charged,
		// running or not: the ones counted elsewhere come first.
		paid := 0
		for i, j := range scheduled {
			line := task.Line{What: "Schedule " + in.Project + "-" + j + ": starts the job by itself at " + in.Schedules[j] + ", in UTC", Where: where}
			switch {
			case in.Elsewhere == nil:
				paid++
				line.Cost = "Up to " + dollars(priceSchedule) + " a month"
			case *in.Elsewhere+i+1 > freeSchedules:
				paid++
				line.Cost = dollars(priceSchedule) + " a month"
			}
			plan.Before = append(plan.Before, line)
		}
		if len(scheduled) > 0 {
			plan.Before = append(plan.Before, task.Line{
				What: "Account " + starterName + ": what the schedules act as. It may only start the jobs of this environment", Where: "Google Cloud"})
		}
		if len(using) > 0 {
			shared := "Shared platform · " + platformRegion
			plan.Before = append(plan.Before,
				task.Line{What: "Database " + database + ": in the shared instance " + instanceName() + ". Born empty", Where: shared},
				task.Line{What: "Signing in by identity: switched on in the shared instance, if it is not yet. The instance may restart for it", Where: shared},
				task.Line{What: "Private network " + platformNetwork + ": this box is attached to it, so that its programs reach the database with no public address", Where: shared})
			for _, s := range using {
				plan.Before = append(plan.Before, task.Line{
					What: "Database user of " + in.Project + "-" + s + ": the identity it runs as. No password exists, so none is stored anywhere. " +
						"It is plugged into the network and told where the database is (" + strings.Join(databaseVariables, ", ") + ")",
					Where: shared})
			}
		}
		publishes := "put a version to run in these services"
		if len(jobs) > 0 {
			publishes += " and jobs"
		}
		if in.From == "" {
			plan.Before = append(plan.Before,
				task.Line{What: "Trust in GitHub: lets in the repository " + full + " alone, and only from its main line. No key is stored anywhere", Where: "Google Cloud"},
				task.Line{What: "Account " + publisherName + ": what the automation of the project acts as. It may only write to this registry and " + publishes,
					Where: "Google Cloud"})
		}
		plan.Cost = "No cost"
		plan.CostNote = "A folder, a box and an identity cost nothing. "
		if in.From == "" {
			plan.CostNote += "The registry is born empty, and the first 0.5 GB kept are free. "
		}
		plan.CostNote += "A service that sleeps costs nothing; the sample page is called by nobody, since the service is closed."
		if len(sites) > 0 {
			plan.CostNote += " A static site is one more such service."
		}
		if len(jobs) > 0 {
			plan.CostNote += " A job costs nothing while it is not running, and within the free amounts of the month when it runs."
		}
		if len(scheduled) > 0 {
			rule := " The vendor gives " + strconv.Itoa(freeSchedules) + " schedules free to a billing account and charges " +
				dollars(priceSchedule) + " a month for each one more, running or not."
			switch {
			case in.Elsewhere == nil:
				plan.Cost = "Up to " + dollars(int64(paid)*priceSchedule) + " a month"
				plan.CostNote += rule + " The schedules that are there could not be counted, so this is the most these may cost."
			case paid > 0:
				plan.Cost = dollars(int64(paid)*priceSchedule) + " a month"
				plan.CostNote += rule + " " + counted(*in.Elsewhere) + " outside this environment, in every box this connection sees."
			default:
				plan.CostNote += rule + " " + counted(*in.Elsewhere) + " outside this environment, in every box this connection sees, so " +
					map[bool]string{true: "this one is", false: "these are"}[len(scheduled) == 1] + " within the free ones."
			}
		}
		if len(using) > 0 {
			plan.CostNote += " The database is one more in the shared instance and adds nothing to what the instance costs. " +
				"The instance has to be on for it to be made, and is charged by the hour while on, as the Shared platform screen shows."
		}
		if withDoor {
			to := []string{}
			for _, l := range leads(in.Door) {
				to = append(to, l.Path+" to "+in.Project+"-"+l.Service)
			}
			plan.Before = append(plan.Before,
				task.Line{What: "Address " + short + ", under the console's domain: closed, with a guest list " +
					map[bool]string{true: "that has the guest named above on it", false: "born with nobody on it"}[in.Guest], Where: "Cloudflare"},
				task.Line{What: "Door " + doorName + ": receives who the guest list lets in and leads " + strings.Join(to, ", "), Where: "Cloudflare"},
				task.Line{What: "Trust in the guest list: lets in only who signed in at this address. No key is stored anywhere", Where: "Google Cloud"},
				task.Line{What: "Account " + doorAccount + ": what the door acts as. It may only call the services of this environment", Where: "Google Cloud"})
			plan.CostNote += " The address, its guest list and its door are within what Cloudflare gives for free."
			plan.Also = []task.Need{{Vendor: "cloudflare", Write: true}}
			plan.Guest = in.Guest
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
				switch {
				case got == nil:
					return task.Result{}, &family.Error{Kind: family.NotFound, Detail: "there is no project file in " + full}
				case len(project.Check(got.Content)) > 0:
					return task.Result{}, &family.Error{Kind: family.Refused, Detail: "the project file is not valid; an environment is initialized from a valid one"}
				}
				said := asInFile(got.Content, in.Environment)
				switch {
				case said.Name != in.Project:
					return task.Result{}, &family.Error{Kind: family.Refused, Detail: full + " is not the repository of the project " + in.Project}
				case !said.There:
					return task.Result{}, &family.Error{Kind: family.Refused, Detail: "the project file has no environment " + in.Environment + " any more; nothing was created"}
				case said.Region != in.Region || !slices.Equal(said.Services, services) || !slices.Equal(said.Sites, sites) || !slices.Equal(said.Jobs, jobs) ||
					!(len(said.Schedules) == 0 && len(in.Schedules) == 0 || maps.Equal(said.Schedules, in.Schedules)) || !slices.Equal(said.Database, using):
					return task.Result{}, &family.Error{Kind: family.Refused,
						Detail: "the project file changed since this was shown: the region, the services, the static sites, the jobs, their schedules or who uses the database are no longer the same. Nothing was created; start again from the environment"}
				case in.Door != nil && !maps.Equal(said.Reach, in.Door):
					return task.Result{}, &family.Error{Kind: family.Refused,
						Detail: "the project file changed since this was shown: the address of the environment no longer leads to the same services and static sites. Nothing was created; start again from the environment"}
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
					number, ready, asked, err := g.EnsureBox(ctx, write, gcp.NewBox{ID: box, Name: in.Project + " " + in.Environment,
						Parent: run.Note("folder"), Payer: run.Note("payer"), Labels: labels}, run.Note("box asked") != "")
					if asked {
						run.SetNote("box asked", "yes")
					}
					if number != "" {
						run.SetNote("number", number)
					}
					return ready, []task.Item{{Name: box, Kind: "box"}}, err
				}),
			c.cloudStep("Switch on the services of the vendor the environment uses", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					ready, err := g.EnsureServices(ctx, write, box, gcp.EnvironmentServices(len(scheduled) > 0, len(using) > 0))
					return ready, nil, err
				}),
		}
		if in.From == "" {
			plan.Steps = append(plan.Steps, c.cloudStep("Create the image registry "+in.Project, waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					ready, err := g.EnsureRegistry(ctx, write, gcp.Registry{Box: box, Name: in.Project, Region: in.Region, Labels: labels})
					ready, err = patient(run, "the image registry "+in.Project, ready, err)
					return ready, []task.Item{{Name: in.Project, Kind: cloud.ImageRegistry}}, err
				}))
		}
		for _, s := range runs {
			name, of := in.Project+"-"+s, map[string]string{cloud.LabelComponent: s}
			for k, v := range labels {
				of[k] = v
			}
			what := "service"
			if slices.Contains(sites, s) {
				what = "static site"
			}
			plan.Steps = append(plan.Steps, c.cloudStep("Create the "+what+" "+name+", closed", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					ready, err := g.EnsureService(ctx, write, gcp.Program{Box: box, Name: name, Region: in.Region, Image: gcp.Placeholder, Labels: of})
					ready, err = patient(run, "the "+what+" "+name, ready, err)
					return ready, []task.Item{{Name: name, Kind: what}}, err
				}))
		}
		for _, j := range jobs {
			name, of := in.Project+"-"+j, map[string]string{cloud.LabelComponent: j}
			for k, v := range labels {
				of[k] = v
			}
			plan.Steps = append(plan.Steps, c.cloudStep("Create the job "+name+", not started", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					ready, err := g.EnsureJob(ctx, write, gcp.Program{Box: box, Name: name, Region: in.Region, Image: gcp.PlaceholderJob, Labels: of})
					ready, err = patient(run, "the job "+name, ready, err)
					return ready, []task.Item{{Name: name, Kind: cloud.Job}}, err
				}))
		}
		mark := cloud.Mark(labels)
		if len(scheduled) > 0 {
			names := make([]string, len(scheduled))
			for i, j := range scheduled {
				names[i] = in.Project + "-" + j
			}
			if in.Elsewhere != nil {
				plan.Steps = append(plan.Steps, c.cloudStep("Count again the schedules that are there", waitShort,
					func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
						now, err := c.schedulesElsewhere(ctx, read, in.Project, in.Environment)
						switch {
						case err != nil:
							return false, nil, err
						case now > *in.Elsewhere && now+len(scheduled) > freeSchedules:
							return false, nil, &family.Error{Kind: family.Refused, Detail: "there are " + strconv.Itoa(now) + " schedules outside this environment now, and " +
								strconv.Itoa(*in.Elsewhere) + " were counted when the cost was shown. No schedule was made; start again from the environment to see the cost as it is"}
						}
						return true, nil, nil
					}))
			}
			plan.Steps = append(plan.Steps, c.cloudStep("Create the account "+starterName+", which may only start the jobs of this environment", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					ready, err := g.EnsureStarter(ctx, write, gcp.Starter{Box: box, Name: starterName, Region: in.Region, Jobs: names, Mark: mark})
					ready, err = patient(run, "the account "+starterName, ready, err)
					return ready, []task.Item{{Name: starterName, Kind: "account"}}, err
				}))
			for _, j := range scheduled {
				name, when := in.Project+"-"+j, in.Schedules[j]
				of := map[string]string{cloud.LabelComponent: j}
				for k, v := range labels {
					of[k] = v
				}
				plan.Steps = append(plan.Steps, c.cloudStep("Schedule the job "+name+": "+when+", in UTC", waitShort,
					func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
						ready, err := g.EnsureSchedule(ctx, write, gcp.Schedule{Box: box, Region: in.Region, Name: name, Job: name,
							Account: starterName, When: when, Zone: scheduleZone, Mark: cloud.Mark(of)})
						ready, err = patient(run, "the schedule "+name, ready, err)
						return ready, []task.Item{{Name: name, Kind: cloud.ScheduledJob}}, err
					}))
			}
		}
		if len(using) > 0 {
			instance := instanceName()
			attached := func(run *task.Run) gcp.Attached {
				return gcp.Attached{Host: run.Note("platform"), Network: platformNetwork, Region: in.Region, Box: box, Number: run.Note("number")}
			}
			plan.Steps = append(plan.Steps,
				c.cloudStep("Find the shared instance: it has to be on", waitShort,
					func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
						platform, err := c.platformBox(ctx, read)
						if err != nil {
							return false, nil, err
						}
						if platform == nil {
							return false, nil, &family.Error{Kind: family.Refused,
								Detail: "there is no shared platform yet. Create it on the Shared platform screen, then continue this task"}
						}
						address, stopped, state, err := g.InstanceAddress(ctx, read, platform.ID, instance)
						switch {
						case err != nil:
							return false, nil, err
						case stopped:
							return false, nil, &family.Error{Kind: family.Refused,
								Detail: "the shared instance is stopped, and a database is made only while it is on. Turn it on on the Shared platform screen, then continue this task"}
						case state != "RUNNABLE":
							// Turned on a moment ago: the vendor is still bringing it up.
							ready, err := patient(run, "the shared instance (the vendor says "+state+")", false, nil)
							return ready, nil, err
						case address == "":
							return false, nil, &family.Error{Kind: family.Unavailable, Detail: "the vendor did not say the private address of the shared instance"}
						}
						run.SetNote("platform", platform.ID)
						run.SetNote("database host", address)
						return true, nil, nil
					}),
				c.cloudStep("Let programs sign in to the shared instance as themselves, with no password", waitLong,
					func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
						ready, err := g.EnsureSignIn(ctx, write, run.Note("platform"), instance)
						return ready, nil, err
					}),
				c.cloudStep("Create the database "+database, waitShort,
					func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
						ready, err := g.EnsureDatabase(ctx, write, run.Note("platform"), instance, database)
						return ready, []task.Item{{Name: database, Kind: "database"}}, err
					}),
				c.cloudStep("Attach the box to the private network of the shared platform", waitShort,
					func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
						ready, err := g.EnsureAttached(ctx, write, attached(run))
						ready, err = patient(run, "the private network", ready, err)
						return ready, nil, err
					}))
			for _, s := range using {
				name, job := in.Project+"-"+s, slices.Contains(jobs, s)
				account := name + "@" + box + ".iam.gserviceaccount.com"
				plan.Steps = append(plan.Steps,
					c.cloudStep("Let "+name+" into the database as itself", waitShort,
						func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
							ready, err := g.EnsureDatabaseUser(ctx, write, run.Note("platform"), instance, account)
							return ready, []task.Item{{Name: name, Kind: "database user"}}, err
						}),
					c.cloudStep("Plug "+name+" into the network and tell it where the database is", waitShort,
						func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
							ready, err := g.EnsurePlugged(ctx, write, gcp.Plugged{Box: box, Name: name, Region: in.Region, Job: job, To: attached(run),
								Variables: map[string]string{databaseVariables[0]: run.Note("database host"), databaseVariables[1]: database,
									databaseVariables[2]: strings.TrimSuffix(account, ".gserviceaccount.com")}})
							ready, err = patient(run, name+" plugged into the network", ready, err)
							return ready, nil, err
						}))
			}
		}
		if in.From == "" {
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
						named := func(of []string) []string {
							out := make([]string, len(of))
							for i, s := range of {
								out[i] = in.Project + "-" + s
							}
							return out
						}
						ready, err := g.EnsurePublisher(ctx, write, gcp.Publisher{Box: box, Name: publisherName, Region: in.Region, Registry: in.Project,
							Services: named(runs), Jobs: named(jobs), Mark: mark,
							Member: "principalSet://iam.googleapis.com/" + run.Note("pool") + "/attribute.repository_id/" + run.Note("repository")})
						ready, err = patient(run, "the account "+publisherName, ready, err)
						return ready, []task.Item{{Name: publisherName, Kind: "account"}}, err
					}))
		}
		if withDoor {
			// What the guest list signs its tokens for and where the guests
			// sign in are read again by each step that uses them: they are
			// kept nowhere.
			closed := func(ctx context.Context) (address, audience, team string, made bool, err error) {
				domain, err := c.Door.Domain(ctx)
				if err != nil {
					return "", "", "", false, err
				}
				address = short + "." + domain
				list, err := c.Door.EnsureList(ctx, doorName, address)
				if err != nil {
					return "", "", "", false, err
				}
				team, err = c.Door.Team(ctx)
				return address, list.Audience, team, list.Made, err
			}
			trust := func(audience, team string) gcp.Trust {
				return gcp.Trust{Box: box, Pool: doorPool, Provider: doorProvider, Issuer: "https://" + team, Mark: mark,
					Title: "The guest list of the address", Audiences: []string{audience},
					Mapping: map[string]string{"google.subject": "assertion.sub"}}
			}
			plan.Steps = append(plan.Steps,
				task.StepDef{Name: "Close the address " + short + ": only who is on its guest list opens it", Vendor: "cloudflare",
					Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
						address, _, _, _, err := closed(ctx)
						if err != nil {
							return task.Result{}, err
						}
						return task.Result{Made: []task.Item{{Name: address, Kind: "guest list"}}}, nil
					}},
			)
			if in.Guest {
				plan.Steps = append(plan.Steps, task.StepDef{Name: "Put the first guest on the list", Vendor: "cloudflare",
					Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
						guest, err := run.Access(task.TheGuest)
						if err != nil || guest.Token == "" {
							// It is forgotten when a task stops: one that
							// continues no longer has it.
							return task.Result{}, &family.Error{Kind: family.Refused, Detail: "the guest named at the start was forgotten when the task stopped, " +
								"as it should be. Use \"Initialize again\" on the environment and name the guest there: it creates only what is missing"}
						}
						if err := c.Door.EnsureGuest(ctx, doorName, guest.Token); err != nil {
							return task.Result{}, err
						}
						return task.Result{Made: []task.Item{{Name: "one guest", Kind: "guest"}}}, nil
					}})
			}
			plan.Steps = append(plan.Steps,
				c.cloudStep("Let in who the guest list lets in, and nobody else", waitShort,
					func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
						_, audience, team, _, err := closed(ctx)
						if err != nil {
							return false, nil, err
						}
						_, ready, err := g.EnsureTrust(ctx, write, trust(audience, team))
						ready, err = patient(run, "the trust in the guest list", ready, err)
						return ready, []task.Item{{Name: doorPool, Kind: "trust"}}, err
					}),
				c.cloudStep("Create the account "+doorAccount+", which may only call the services of this environment", waitShort,
					func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
						_, audience, team, _, err := closed(ctx)
						if err != nil {
							return false, nil, err
						}
						pool, ready, err := g.EnsureTrust(ctx, write, trust(audience, team))
						if err != nil || !ready {
							return false, nil, err
						}
						calls := []string{}
						for _, l := range leads(in.Door) {
							calls = append(calls, in.Project+"-"+l.Service)
						}
						ready, err = g.EnsureCaller(ctx, write, gcp.Caller{Box: box, Name: doorAccount, Region: in.Region, Services: calls, Mark: mark,
							Member: "principalSet://iam.googleapis.com/" + pool + "/*"})
						ready, err = patient(run, "the account "+doorAccount, ready, err)
						return ready, []task.Item{{Name: doorAccount, Kind: "account"}}, err
					}),
				at("cloudflare", c.cloudStep("Open the door "+doorName+" at the address", waitShort,
					func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
						address, audience, team, _, err := closed(ctx)
						if err != nil {
							return false, nil, err
						}
						pool, ready, err := g.EnsureTrust(ctx, write, trust(audience, team))
						if err != nil || !ready {
							return false, nil, err
						}
						var routes []door.Route
						for _, l := range leads(in.Door) {
							origin, err := g.ServiceAddress(ctx, write, box, in.Region, in.Project+"-"+l.Service)
							if err != nil {
								return false, nil, err
							}
							routes = append(routes, door.Route{Path: l.Path, Origin: origin})
						}
						err = c.Door.EnsureDoor(ctx, doorcf.Door{Name: doorName, Routes: door.Routes{address: routes},
							Provider: "//iam.googleapis.com/" + pool + "/providers/" + doorProvider,
							Account:  doorAccount + "@" + box + ".iam.gserviceaccount.com"})
						if err != nil {
							return false, nil, err
						}
						return true, []task.Item{{Name: doorName, Kind: "door"}, {Name: address, Kind: "address"}}, nil
					})))
		}
		plan.Steps = append(plan.Steps, c.cloudStep("Read the environment back, as its screen will", waitShort,
			func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
				reading, err := c.GCP.Resources(ctx, read, box)
				if err != nil {
					return false, nil, err
				}
				seen := map[string]bool{}
				for _, res := range reading.Resources {
					if res.Managed && (res.Kind == cloud.Service || res.Kind == cloud.Job || res.Kind == cloud.ImageRegistry || res.Kind == cloud.ScheduledJob) {
						seen[res.Kind+" "+res.Name] = true
					}
				}
				var lost []string
				if in.From == "" && !seen[cloud.ImageRegistry+" "+in.Project] {
					lost = append(lost, "the image registry "+in.Project)
				}
				for _, s := range runs {
					if !seen[cloud.Service+" "+in.Project+"-"+s] {
						lost = append(lost, "the service "+in.Project+"-"+s)
					}
				}
				for _, j := range jobs {
					if !seen[cloud.Job+" "+in.Project+"-"+j] {
						lost = append(lost, "the job "+in.Project+"-"+j)
					}
				}
				for _, j := range scheduled {
					if !seen[cloud.ScheduledJob+" "+in.Project+"-"+j] {
						lost = append(lost, "the schedule "+in.Project+"-"+j)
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

// counted says how many schedules were counted, in a sentence.
func counted(n int) string {
	if n == 1 {
		return "1 was counted"
	}
	return strconv.Itoa(n) + " were counted"
}

// schedulesElsewhere counts the schedules in every box the access sees,
// except the ones of this environment: the vendor charges by how many the
// billing account has (docs/facts.md).
func (c *connections) schedulesElsewhere(ctx context.Context, access family.Access, project, environment string) (int, error) {
	boxes, err := c.GCP.Boxes(ctx, access)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, b := range boxes {
		all, err := c.GCP.Schedules(ctx, access, b.ID)
		if err != nil {
			return 0, err
		}
		for _, s := range all {
			if cloud.Managed(s.Labels) && s.Labels[cloud.LabelProject] == project && s.Labels[cloud.LabelEnvironment] == environment {
				continue
			}
			n++
		}
	}
	return n, nil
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
	// How many schedules there are outside the environment, when asked:
	// what the cost of one more depends on. Not said when not counted.
	if environment := r.URL.Query().Get("environment"); shortName.MatchString(project) && shortName.MatchString(environment) {
		if n, err := c.schedulesElsewhere(r.Context(), access, project, environment); err == nil {
			answer["schedules"] = n
		}
	}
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
