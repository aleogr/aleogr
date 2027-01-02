package server

import (
	"context"
	"strconv"
	"strings"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/task"
)

// building is the box of an environment while a task makes things in it:
// the steps "Initialize" and "Apply the change" have in common. Each one
// finds what is there, and makes only what is missing.
type building struct {
	c                    *connections
	project, environment string
	box, region          string
	labels               map[string]string
	mark                 string
	// most is how many instances each service may have at once. Zero: the
	// project file sets no ceiling.
	most int
}

// of are the labels of what belongs to one component.
func (b building) of(component string) map[string]string {
	out := map[string]string{cloud.LabelComponent: component}
	for k, v := range b.labels {
		out[k] = v
	}
	return out
}

// named are the names, in the cloud, of components.
func (b building) named(components []string) []string {
	out := make([]string, len(components))
	for i, s := range components {
		out[i] = b.project + "-" + s
	}
	return out
}

// attached is the box on the network of the shared platform. What it needs
// is noted by the steps before.
func (b building) attached(run *task.Run) gcp.Attached {
	return gcp.Attached{Host: run.Note("platform"), Network: platformNetwork, Region: b.region, Box: b.box, Number: run.Note("number")}
}

// switchOn is the step that switches on what the environment uses.
func (b building) switchOn(schedules, network bool) task.StepDef {
	return b.c.cloudStep("Switch on the services of the vendor the environment uses", waitShort,
		func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
			ready, err := g.EnsureServices(ctx, write, b.box, gcp.EnvironmentServices(schedules, network))
			ready, err = patient(run, "the services of the vendor", ready, err)
			return ready, nil, err
		})
}

// program is the step that makes what runs a component, closed and holding
// the sample of the vendor.
func (b building) program(component, what string) task.StepDef {
	p := gcp.Program{Box: b.box, Name: b.project + "-" + component, Region: b.region, Image: gcp.Placeholder, Labels: b.of(component), Most: b.most}
	name := "Create the " + what + " " + p.Name + ", closed"
	if what == "job" {
		p.Image, name = gcp.PlaceholderJob, "Create the job "+p.Name+", not started"
	}
	return b.c.cloudStep(name, waitShort,
		func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
			make := g.EnsureService
			if what == "job" {
				make = g.EnsureJob
			}
			ready, err := make(ctx, write, p)
			ready, err = patient(run, "the "+what+" "+p.Name, ready, err)
			return ready, []task.Item{{Name: p.Name, Kind: what}}, err
		})
}

// countAgain is the step that stops when the schedules counted elsewhere
// are more than when the cost was shown, and that changes it. total is how
// many this environment will have.
func (b building) countAgain(elsewhere, total int) task.StepDef {
	return b.c.cloudStep("Count again the schedules that are there", waitShort,
		func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
			now, err := b.c.schedulesElsewhere(ctx, read, b.project, b.environment)
			switch {
			case err != nil:
				return false, nil, err
			case now > elsewhere && now+total > freeSchedules:
				return false, nil, &family.Error{Kind: family.Refused, Detail: "there are " + strconv.Itoa(now) + " schedules outside this environment now, and " +
					strconv.Itoa(elsewhere) + " were counted when the cost was shown. No schedule was made; start again from the environment to see the cost as it is"}
			}
			return true, nil, nil
		})
}

// starter is the step that makes what the schedules act as, and lets it
// start these jobs.
func (b building) starter(jobs []string) task.StepDef {
	return b.c.cloudStep("Create the account "+starterName+", which may only start the jobs of this environment", waitShort,
		func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
			ready, err := g.EnsureStarter(ctx, write, gcp.Starter{Box: b.box, Name: starterName, Region: b.region, Jobs: b.named(jobs), Mark: b.mark})
			ready, err = patient(run, "the account "+starterName, ready, err)
			return ready, []task.Item{{Name: starterName, Kind: "account"}}, err
		})
}

// schedule is the step that makes the schedule of a job, or changes its
// time.
func (b building) schedule(job, when string) task.StepDef {
	name := b.project + "-" + job
	return b.c.cloudStep("Schedule the job "+name+": "+when+", in UTC", waitShort,
		func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
			ready, err := g.EnsureSchedule(ctx, write, gcp.Schedule{Box: b.box, Region: b.region, Name: name, Job: name,
				Account: starterName, When: when, Zone: scheduleZone, Mark: cloud.Mark(b.of(job))})
			ready, err = patient(run, "the schedule "+name, ready, err)
			return ready, []task.Item{{Name: name, Kind: cloud.ScheduledJob}}, err
		})
}

// database are the steps that make the database of the environment in the
// shared instance, and let the box reach it. The instance has to be on.
func (b building) database(database string) []task.StepDef {
	instance := instanceName()
	return []task.StepDef{
		b.c.cloudStep("Find the shared instance: it has to be on", waitShort,
			func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
				platform, err := b.c.platformBox(ctx, read)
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
		b.c.cloudStep("Let programs sign in to the shared instance as themselves, with no password", waitLong,
			func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
				ready, err := g.EnsureSignIn(ctx, write, run.Note("platform"), instance)
				return ready, nil, err
			}),
		b.c.cloudStep("Create the database "+database, waitShort,
			func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
				ready, err := g.EnsureDatabase(ctx, write, run.Note("platform"), instance, database)
				return ready, []task.Item{{Name: database, Kind: "database"}}, err
			}),
		b.c.cloudStep("Attach the box to the private network of the shared platform", waitShort,
			func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
				ready, err := g.EnsureAttached(ctx, write, b.attached(run))
				ready, err = patient(run, "the private network", ready, err)
				return ready, nil, err
			}),
	}
}

// uses are the steps that let a program into the database as itself, and
// tell it where the database is.
func (b building) uses(component string, job bool, database string) []task.StepDef {
	name, instance := b.project+"-"+component, instanceName()
	account := name + "@" + b.box + ".iam.gserviceaccount.com"
	return []task.StepDef{
		b.c.cloudStep("Let "+name+" into the database as itself", waitShort,
			func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
				ready, err := g.EnsureDatabaseUser(ctx, write, run.Note("platform"), instance, account)
				return ready, []task.Item{{Name: name, Kind: "database user"}}, err
			}),
		b.c.cloudStep("Plug "+name+" into the network and tell it where the database is", waitShort,
			func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
				ready, err := g.EnsurePlugged(ctx, write, gcp.Plugged{Box: b.box, Name: name, Region: b.region, Job: job, To: b.attached(run),
					Variables: map[string]string{databaseVariables[0]: run.Note("database host"), databaseVariables[1]: database,
						databaseVariables[2]: strings.TrimSuffix(account, ".gserviceaccount.com")}})
				ready, err = patient(run, name+" plugged into the network", ready, err)
				return ready, nil, err
			}),
	}
}

// repository is the step that lets the automation of the repository in. The
// step that read the project file noted who the repository is.
func (b building) repository(full string) task.StepDef {
	return b.c.cloudStep("Let the repository "+full+" in: only it, only from its main line", waitShort,
		func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
			pool, ready, err := g.EnsureTrust(ctx, write, gcp.Trust{Box: b.box, Pool: trustPool, Provider: trustProvider, Issuer: githubIssuer, Mark: b.mark,
				Mapping: map[string]string{"google.subject": "assertion.sub", "attribute.repository_id": "assertion.repository_id"},
				Condition: "assertion.repository_id == '" + run.Note("repository") + "' && assertion.repository_owner_id == '" + run.Note("owner") +
					"' && assertion.ref == 'refs/heads/" + run.Note("main line") + "'"})
			if ready {
				run.SetNote("pool", pool)
			}
			ready, err = patient(run, "the trust in the repository", ready, err)
			return ready, []task.Item{{Name: trustPool, Kind: "trust"}}, err
		})
}

// publisher is the step that makes what the automation acts as, and lets it
// publish these programs.
func (b building) publisher(runs, jobs []string) task.StepDef {
	return b.c.cloudStep("Create the account "+publisherName+", which may only publish here", waitShort,
		func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
			ready, err := g.EnsurePublisher(ctx, write, gcp.Publisher{Box: b.box, Name: publisherName, Region: b.region, Registry: b.project,
				Services: b.named(runs), Jobs: b.named(jobs), Mark: b.mark,
				Member: "principalSet://iam.googleapis.com/" + run.Note("pool") + "/attribute.repository_id/" + run.Note("repository")})
			ready, err = patient(run, "the account "+publisherName, ready, err)
			return ready, []task.Item{{Name: publisherName, Kind: "account"}}, err
		})
}

// caller is the step that makes what the door acts as, and lets it call
// the services the door leads to.
func (b building) caller(at doorway, reach map[string]string) task.StepDef {
	return b.c.cloudStep("Create the account "+doorAccount+", which may only call the services of this environment", waitShort,
		func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
			lets, err := at.trust(ctx, run)
			if err != nil {
				return false, nil, err
			}
			pool, ready, err := g.EnsureTrust(ctx, write, lets)
			if err != nil || !ready {
				return false, nil, err
			}
			calls := []string{}
			for _, l := range leads(reach) {
				calls = append(calls, b.project+"-"+l.Service)
			}
			ready, err = g.EnsureCaller(ctx, write, gcp.Caller{Box: b.box, Name: doorAccount, Region: b.region, Services: calls, Mark: b.mark,
				Member: "principalSet://iam.googleapis.com/" + pool + "/*"})
			ready, err = patient(run, "the account "+doorAccount, ready, err)
			return ready, []task.Item{{Name: doorAccount, Kind: "account"}}, err
		})
}
