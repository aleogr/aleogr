package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/task"
)

// The shared platform (decisions 26, 27 and 62; docs/layout.md, "Shared
// platform"): one box per cloud that holds the shared database instance,
// the private network it sits in, its automatic shutdown, the backup
// bucket and the spending alert.
const (
	// platformKind creates it. turnKind turns its instance on or off.
	platformKind = "shared platform"
	turnKind     = "shared instance"
	// copyKind creates the nightly copy of its databases (decision 66).
	copyKind = "nightly copy"

	platformProject = "shared"
	platformRegion  = "us-central1"
	platformEngine  = "POSTGRES_16"
	platformSize    = "db-f1-micro"
	platformDiskGB  = 10
	platformNetwork = "aleogr-shared"
	platformRange   = "10.8.0.0/24"
	platformStop    = "aleogr-shared-stop"
	// Every day at 10 PM, São Paulo time: nights and weekends in one
	// schedule, whatever turned the instance on (platformstart.go).
	platformStopWhen = "0 22 * * *"
	platformZone     = "America/Sao_Paulo"
	platformKeepDays = 30
	// The nightly copy starts half an hour before the automatic shutdown.
	platformCopy     = "aleogr-shared-copy"
	platformCopyWhen = "30 21 * * *"

	// Prices of the vendor's list for us-central1, in millionths of a US
	// dollar, read on 2026-12-18 (docs/facts.md). The bill comes in the
	// currency of the billing account.
	priceInstanceHour = 10500   // db-f1-micro, while on
	priceDiskMonth    = 1700000 // 10 GB of SSD, always
	hoursInMonth      = 730
	pricesReadOn      = "Dec 18, 2026"

	waitShort = 5 * time.Second
	waitLong  = 20 * time.Second
)

var platformSuffix = regexp.MustCompile(`^[a-z0-9]{4}$`)

// platformInput is what the Shared platform screen sends.
type platformInput struct {
	// Suffix ends the name of the box (decision 21). The screen draws it,
	// so that the plan is the same each time it is asked again.
	Suffix string `json:"suffix"`
	// Alert is the amount a month the spending alert warns at, in the
	// currency of the bill.
	Alert int `json:"alert"`
}

func dollars(millionths int64) string {
	return "US$" + strconv.FormatFloat(float64(millionths)/1e6, 'f', 2, 64)
}

func platformLabels() map[string]string {
	return map[string]string{cloud.LabelManaged: "true", cloud.LabelProject: platformProject}
}

func instanceName() string { return "aleogr-shared-" + platformRegion }

// gcpAccess returns the two accesses a task of the cloud took.
func (c *connections) gcpAccess(run *task.Run) (read, write family.Access, err error) {
	if c.GCP == nil {
		return read, write, &family.Error{Kind: family.NotConnected, Detail: "the connection with Google Cloud is not configured"}
	}
	if read, err = run.Access(task.Need{Vendor: "gcp"}); err != nil {
		return
	}
	write, err = run.Access(task.Need{Vendor: "gcp", Write: true})
	return
}

// step wraps what a step of the cloud does: it is given the writer and the
// two accesses, and answers whether the thing is ready. Not ready: the
// step is called again after wait.
func (c *connections) cloudStep(name string, wait time.Duration,
	do func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error)) task.StepDef {
	return task.StepDef{Name: name, Vendor: "gcp", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
		read, write, err := c.gcpAccess(run)
		if err != nil {
			return task.Result{}, err
		}
		ready, made, err := do(ctx, run, c.GCP.Writer(), read, write)
		if err != nil {
			return task.Result{}, err
		}
		if !ready {
			return task.Result{Wait: wait}, nil
		}
		return task.Result{Made: made}, nil
	}}
}

// platformBox finds the box of the shared platform among the boxes the
// access sees: nil when there is none.
func (c *connections) platformBox(ctx context.Context, read family.Access) (*cloud.Box, error) {
	boxes, err := c.GCP.Boxes(ctx, read)
	if err != nil {
		return nil, err
	}
	for i, b := range boxes {
		if b.Managed && b.Labels[cloud.LabelProject] == platformProject {
			return &boxes[i], nil
		}
	}
	return nil, nil
}

func (c *connections) platformTask() task.Kind {
	needs := []task.Need{{Vendor: "gcp"}, {Vendor: "gcp", Write: true}}
	return task.Kind{Needs: needs, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in platformInput
		if err := json.Unmarshal(raw, &in); err != nil || !platformSuffix.MatchString(in.Suffix) {
			return task.Plan{}, errors.New("the shared platform takes the 4 characters that end the name of its box")
		}
		if in.Alert < 1 || in.Alert > 100000 {
			return task.Plan{}, errors.New("the spending alert takes an amount a month, from 1 to 100000")
		}
		box := "aleogr-shared-" + in.Suffix
		bucket := box + "-backups"
		labels := platformLabels()
		mark := cloud.Mark(labels)
		network := gcp.Network{Box: box, Name: platformNetwork, Region: platformRegion, Range: platformRange, Mark: mark}
		on := int64(priceInstanceHour) * hoursInMonth

		plan := task.Plan{Name: "Create the shared platform", Project: platformProject}
		plan.Before = []task.Line{
			{What: "Box " + box + ": holds everything below", Where: "Google Cloud"},
			{What: "Private network " + platformNetwork + ": so the instance needs no public address", Where: platformRegion},
			{What: "Database instance " + instanceName() + ": PostgreSQL 16, smallest size, no public address, born on", Where: platformRegion,
				Cost: dollars(on) + " a month while on (" + fmt.Sprintf("US$%.4f", float64(priceInstanceHour)/1e6) + " an hour)"},
			{What: "Its disk, " + strconv.Itoa(platformDiskGB) + " GB", Where: platformRegion, Cost: dollars(priceDiskMonth) + " a month, always"},
			{What: "Automatic shutdown " + platformStop + ": stops the instance every day at 10:00 PM, São Paulo time", Where: platformRegion},
			{What: "Backup bucket " + bucket + ": erases what is older than " + strconv.Itoa(platformKeepDays) + " days", Where: platformRegion},
			{What: "Spending alert: warns at " + strconv.Itoa(in.Alert) + " a month, in the currency of the bill; it does not cut the spending", Where: "Billing account"},
		}
		plan.Cost = dollars(priceDiskMonth) + " a month stopped, " + dollars(on+priceDiskMonth) + " always on"
		plan.CostNote = "Prices of the vendor's list, read on " + pricesReadOn + ". The bill comes in the currency of who pays."
		plan.Steps = []task.StepDef{
			c.cloudStep("Read where the console's box sits and who pays for it", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					if c.OwnBox == nil {
						return false, nil, errors.New("the console does not know its own box here: it creates a box only where it runs in the cloud")
					}
					there, err := c.platformBox(ctx, read)
					if err != nil {
						return false, nil, err
					}
					if there != nil && there.ID != box {
						return false, nil, &family.Error{Kind: family.Refused, Detail: "the shared platform already exists, in the box " + there.ID + "; nothing was created"}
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
						return false, nil, errors.New("the console's box is in no organization: a network is shared only between boxes of one; nothing was created")
					}
					may, err := g.MayShare(ctx, write, place.Organization)
					if err != nil {
						return false, nil, err
					}
					if !may {
						return false, nil, &family.Error{Kind: family.Refused, Detail: "your account may not share a network between boxes yet. " +
							"Give it the role \"Compute Shared VPC Admin\" in the organization, then continue; nothing was created"}
					}
					run.SetNote("parent", place.Parent)
					run.SetNote("payer", place.Payer)
					return true, nil, nil
				}),
			c.cloudStep("Create the box "+box, waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					number, ready, asked, err := g.EnsureBox(ctx, write, gcp.NewBox{ID: box, Name: platformProject,
						Parent: run.Note("parent"), Payer: run.Note("payer"), Labels: labels}, run.Note("box asked") != "")
					if asked {
						run.SetNote("box asked", "yes")
					}
					if ready {
						run.SetNote("number", number)
					}
					return ready, []task.Item{{Name: box, Kind: "box"}}, err
				}),
			c.cloudStep("Switch on the services of the vendor the platform uses", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					ready, err := g.EnsureServices(ctx, write, box, gcp.Services())
					ready, err = patient(run, "the services of the vendor", ready, err)
					return ready, nil, err
				}),
			c.cloudStep("Create the private network "+platformNetwork, waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					ready, err := g.EnsureNetwork(ctx, write, network)
					ready, err = patient(run, "the private network", ready, err)
					return ready, []task.Item{{Name: platformNetwork, Kind: cloud.PrivateNetwork}}, err
				}),
			c.cloudStep("Let the network reach the vendor's databases", waitLong,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					ready, err := g.EnsureDatabaseReach(ctx, write, network, run.Note("number"))
					ready, err = patient(run, "the reach of the network", ready, err)
					return ready, nil, err
				}),
			c.cloudStep("Make the network shareable with other boxes", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					ready, err := g.EnsureShared(ctx, write, box)
					ready, err = patient(run, "the sharing of the network", ready, err)
					return ready, nil, err
				}),
			c.cloudStep("Create the database instance "+instanceName(), waitLong,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					ready, err := g.EnsureInstance(ctx, write, gcp.Instance{Box: box, Name: instanceName(), Region: platformRegion,
						Engine: platformEngine, Size: platformSize, DiskGB: platformDiskGB, Network: platformNetwork, Labels: labels})
					ready, err = patient(run, "the database instance", ready, err)
					return ready, []task.Item{{Name: instanceName(), Kind: cloud.DatabaseInstance}}, err
				}),
			c.cloudStep("Create the automatic shutdown "+platformStop, waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					ready, err := g.EnsureShutdown(ctx, write, gcp.Shutdown{Box: box, Region: platformRegion, Name: platformStop,
						Instance: instanceName(), When: platformStopWhen, Zone: platformZone, Mark: mark})
					ready, err = patient(run, "the automatic shutdown", ready, err)
					return ready, []task.Item{{Name: platformStop, Kind: cloud.ScheduledJob}}, err
				}),
			c.cloudStep("Create the backup bucket "+bucket, waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					ready, err := g.EnsureBucket(ctx, write, gcp.Bucket{Box: box, Name: bucket, Region: platformRegion, Days: platformKeepDays, Labels: labels})
					ready, err = patient(run, "the backup bucket", ready, err)
					return ready, []task.Item{{Name: bucket, Kind: cloud.StorageBucket}}, err
				}),
			c.cloudStep("Create the spending alert", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					ready, err := g.EnsureAlert(ctx, write, gcp.Alert{Payer: run.Note("payer"), Box: box, Number: run.Note("number"), Name: box, Amount: in.Alert})
					ready, err = patient(run, "the spending alert", ready, err)
					return ready, []task.Item{{Name: box, Kind: "spending alert"}}, err
				}),
			c.cloudStep("Read the platform back, as its screen will", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					instance, err := c.sharedInstance(ctx, read, box)
					if err != nil {
						return false, nil, err
					}
					if instance.Fields["address"] != "private" {
						return false, nil, errors.New("the instance read back does not have only a private address")
					}
					return true, []task.Item{{Name: "Shared platform", Kind: "platform", Link: "/console/platform"}}, nil
				}),
		}
		return plan, nil
	}}
}

// sharedInstance reads the instance of the platform in its box, with the
// access that reads.
func (c *connections) sharedInstance(ctx context.Context, read family.Access, box string) (cloud.Resource, error) {
	reading, err := c.GCP.Resources(ctx, read, box)
	if err != nil {
		return cloud.Resource{}, err
	}
	for _, res := range reading.Resources {
		if res.Kind == cloud.DatabaseInstance && res.Managed && res.Name == instanceName() {
			return res, nil
		}
	}
	return cloud.Resource{}, &family.Error{Kind: family.NotFound, Detail: "the shared database instance is not in the box " + box + ", or does not show to the access that reads"}
}

// turnInput is what "Turn on" and "Stop" send.
type turnInput struct {
	On bool `json:"on"`
	// Hours is for how long it will be on, as the screen worked out: until
	// the next automatic shutdown. Only for the amount shown.
	Hours float64 `json:"hours"`
}

func (c *connections) turnTask() task.Kind {
	needs := []task.Need{{Vendor: "gcp"}, {Vendor: "gcp", Write: true}}
	return task.Kind{Needs: needs, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in turnInput
		if err := json.Unmarshal(raw, &in); err != nil || in.Hours < 0 || in.Hours > 24 {
			return task.Plan{}, errors.New("turning the instance takes on or off, and for how many hours")
		}
		plan := task.Plan{Name: "Stop the shared instance", Project: platformProject}
		line := task.Line{What: "Stop the database instance " + instanceName() + ": the environments that use it go offline", Where: "Google Cloud · " + platformRegion}
		did := "Stop the instance"
		if in.On {
			plan.Name, did = "Turn the shared instance on", "Turn the instance on"
			line.What = "Turn the database instance " + instanceName() + " on. It stops by itself at 10:00 PM, São Paulo time"
			line.Cost = fmt.Sprintf("US$%.4f an hour while it is on: about %s until it stops", float64(priceInstanceHour)/1e6,
				dollars(int64(float64(priceInstanceHour)*in.Hours)))
		}
		plan.Before = []task.Line{line}
		if in.On {
			plan.Cost = fmt.Sprintf("US$%.4f an hour", float64(priceInstanceHour)/1e6)
			plan.CostNote = "Price of the vendor's list, read on " + pricesReadOn + ". The bill comes in the currency of who pays."
		}
		plan.Steps = []task.StepDef{
			c.cloudStep("Find the shared platform", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					box, err := c.platformBox(ctx, read)
					if err != nil {
						return false, nil, err
					}
					if box == nil {
						return false, nil, &family.Error{Kind: family.NotFound, Detail: "the shared platform was not created yet"}
					}
					if _, err := c.sharedInstance(ctx, read, box.ID); err != nil {
						return false, nil, err
					}
					run.SetNote("box", box.ID)
					return true, nil, nil
				}),
			c.cloudStep(did, waitLong,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					ready, err := g.Turn(ctx, write, run.Note("box"), instanceName(), in.On)
					return ready, nil, err
				}),
			c.cloudStep("Read the instance back", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					instance, err := c.sharedInstance(ctx, read, run.Note("box"))
					if err != nil {
						return false, nil, err
					}
					if instance.Fields["on"] != in.On {
						return false, nil, errors.New("the instance read back is not as it was asked to be")
					}
					return true, []task.Item{{Name: "Shared platform", Kind: "platform", Link: "/console/platform"}}, nil
				}),
		}
		return plan, nil
	}}
}

// copyTask creates the nightly copy: the account that copies, the
// workflow that goes through the databases and the schedule that starts it.
// It takes nothing: there is one platform and one way of copying.
func (c *connections) copyTask() task.Kind {
	needs := []task.Need{{Vendor: "gcp"}, {Vendor: "gcp", Write: true}}
	return task.Kind{Needs: needs, Plan: func(json.RawMessage) (task.Plan, error) {
		labels := platformLabels()
		plan := task.Plan{Name: "Create the nightly copy", Project: platformProject}
		plan.Before = []task.Line{
			{What: "Account " + platformCopy + ": may read the instance, list its databases and ask for a copy of each; nothing else", Where: "Google Cloud"},
			{What: "The instance may write to the backup bucket, and neither read nor erase there", Where: platformRegion},
			{What: "Workflow " + platformCopy + ": one copy of each database to the backup bucket, one after the other; with the instance stopped it copies nothing",
				Where: platformRegion, Cost: "Free up to 5,000 steps a month; a night takes about 5 for each database"},
			{What: "Schedule " + platformCopy + ": starts the workflow every day at 9:30 PM, São Paulo time, half an hour before the automatic shutdown",
				Where: platformRegion, Cost: "Free while the billing account has at most 3 schedules; beyond that, US$0.10 a month each"},
		}
		plan.CostNote = "Prices of the vendor's list, read on Dec 19, 2026. The copies are erased from the bucket after " +
			strconv.Itoa(platformKeepDays) + " days; the bucket is free up to 5 GB."
		plan.Steps = []task.StepDef{
			c.cloudStep("Find the shared platform", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					box, err := c.platformBox(ctx, read)
					if err != nil {
						return false, nil, err
					}
					if box == nil {
						return false, nil, &family.Error{Kind: family.NotFound, Detail: "the shared platform was not created yet"}
					}
					if _, err := c.sharedInstance(ctx, read, box.ID); err != nil {
						return false, nil, err
					}
					run.SetNote("box", box.ID)
					return true, nil, nil
				}),
			c.cloudStep("Switch on the services of the vendor the copy uses", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					ready, err := g.EnsureServices(ctx, write, run.Note("box"), gcp.CopyServices())
					return ready, nil, err
				}),
			c.cloudStep("Create the nightly copy "+platformCopy, waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					box := run.Note("box")
					ready, err := g.EnsureCopy(ctx, write, gcp.Copy{Box: box, Region: platformRegion, Name: platformCopy, Instance: instanceName(),
						Bucket: box + "-backups", When: platformCopyWhen, Zone: platformZone, Mark: cloud.Mark(labels), Labels: labels})
					return ready, []task.Item{{Name: platformCopy, Kind: cloud.ScheduledJob}}, err
				}),
			c.cloudStep("Read the schedule back, as its screen will", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					reading, err := c.GCP.Resources(ctx, read, run.Note("box"))
					if err != nil {
						return false, nil, err
					}
					for _, res := range reading.Resources {
						if res.Kind == cloud.ScheduledJob && res.Managed && res.Name == platformCopy {
							return true, []task.Item{{Name: "Shared platform", Kind: "platform", Link: "/console/platform"}}, nil
						}
					}
					return false, nil, nil
				}),
		}
		return plan, nil
	}}
}

// PlatformReadyPath tells, before the platform is created, what only the
// operator can settle: whether the account may share a network.
const PlatformReadyPath = "/api/platform/ready"

// platformReady only reads. When the vendor does not say, the answer is
// "unknown" and the task finds out in its first step, before it makes
// anything.
func (c *connections) platformReady(w http.ResponseWriter, r *http.Request) {
	access, err := c.gcp.use(w, r)
	if err != nil {
		c.gcp.refuse(w, r, err)
		return
	}
	answer := map[string]any{"share": "unknown", "exists": false, "readAt": c.Now().UTC()}
	if box, err := c.platformBox(r.Context(), access); err == nil && box != nil {
		answer["exists"] = true
	}
	if c.OwnBox != nil {
		if own, err := c.OwnBox(r.Context()); err == nil {
			if place, err := c.GCP.Above(r.Context(), access, own); err == nil && place.Organization != "" {
				if may, err := c.GCP.MayShare(r.Context(), access, place.Organization); err == nil {
					answer["share"] = map[bool]string{true: "yes", false: "no"}[may]
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, answer)
}
