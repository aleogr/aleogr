package server

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/task"
)

// What the removal of an environment does outside its box (decisions 74
// and 75): the last copy of its database, the database and its users, the
// shared network and the registries of the other environments.

// turnFor turns the shared instance on, or stops it, inside another task.
func (c *connections) turnFor(name string, on bool) task.StepDef {
	return c.cloudStep(name, waitLong, func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
		ready, err := g.Turn(ctx, write, run.Note("platform"), instanceName(), on)
		if on && ready && err == nil {
			// Right after the call the vendor says it is on, and it does not
			// answer yet (docs/facts.md).
			if _, err = g.DatabaseAccounts(ctx, write, run.Note("platform"), instanceName(), run.Note("platform")); err != nil && strings.Contains(err.Error(), "is not running") {
				ready, err = false, nil
			}
		}
		ready, err = patient(run, "the shared instance", ready, err)
		return ready, nil, err
	})
}

// copyStep makes a copy of one database in the backup bucket, under the
// name the nightly copies have: the screen of the platform shows it, and
// the bucket erases it with them.
func (c *connections) copyStep(database string) task.StepDef {
	return c.cloudStep("Copy the database "+database+" to the backup bucket", waitShort,
		func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
			if run.Note("copying") == "" {
				// Each copy has its own name: the vendor writes over none.
				zone, err := time.LoadLocation(platformZone)
				if err != nil {
					return false, nil, err
				}
				run.SetNote("copy", database+"/"+c.Now().In(zone).Format("2006-01-02-150405")+".sql.gz")
				run.SetNote("copied at", c.Now().UTC().Format(time.RFC3339))
			}
			done, err := g.CopyNow(ctx, write, gcp.CopyOf{Box: run.Note("platform"), Instance: instanceName(), Database: database,
				Bucket: run.Note("platform") + "-backups", Object: run.Note("copy")}, run.Note("copying"))
			run.SetNote("copying", done.Operation)
			if err != nil {
				return false, nil, err
			}
			ready, err := patient(run, "the copy of the database", done.Ready, nil)
			switch {
			case err != nil || !ready:
				return false, nil, err
			case done.None:
				return true, []task.Item{{Name: "There is no database " + database + " any more", Kind: "database"}}, nil
			}
			return true, []task.Item{{Name: run.Note("copy") + " (" + inBytes(done.Size) + ")", Kind: "copy"}}, nil
		})
}

func inBytes(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f kB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d bytes", n)
}

// following goes on with a removal the vendor does in its own time, and
// waits while the vendor says the thing is still in use. What it said is
// what is told when it never stops being.
func following(run *task.Run, what string, do func(asked string) (gcp.Left, error)) (bool, error) {
	left, err := do(run.Note("asked " + what))
	run.SetNote("asked "+what, left.Operation)
	if left.Why != "" {
		run.SetNote("why "+what, left.Why)
	}
	if err != nil {
		return false, err
	}
	ready, err := patient(run, what, left.Ready, nil)
	if why := run.Note("why " + what); err != nil && why != "" {
		return false, &family.Error{Kind: family.Refused, Detail: what + " did not happen: the vendor says " + why + ". Continue asks again"}
	}
	return ready, err
}

// leaveShared is what comes after the addresses and before the box: the
// programs, which hold the database and the network; the database; its
// users; and the lines that name the box in the boxes of others.
func (c *connections) leaveShared(projectName, environment string, has environmentHas) []task.StepDef {
	var steps []task.StepDef
	add := func(name string, wait time.Duration, do func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, error)) {
		steps = append(steps, c.cloudStep(name, wait, func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
			ready, err := do(ctx, run, g, read, write)
			return ready, nil, err
		}))
	}
	if has.Box == "" {
		return nil
	}
	if has.Uses {
		add("Remove the programs of "+environment+", which use the database and the network", waitShort,
			func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, error) {
				reading, err := c.GCP.Resources(ctx, read, has.Box)
				if err != nil {
					return false, err
				}
				gone := true
				for _, r := range reading.Resources {
					if r.Kind != cloud.Service && r.Kind != cloud.StaticSite && r.Kind != cloud.Job {
						continue
					}
					ready, err := g.RemoveProgram(ctx, write, gcp.Program{Box: has.Box, Name: r.Name, Region: r.Region, Labels: map[string]string{
						cloud.LabelManaged: "true", cloud.LabelProject: projectName, cloud.LabelEnvironment: environment}}, r.Kind == cloud.Job)
					if err != nil {
						return false, err
					}
					gone = gone && ready
				}
				return patient(run, "the removal of the programs", gone, nil)
			})
	}
	if has.Database != "" {
		add("Remove the database "+has.Database, waitShort,
			func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, error) {
				if made, err := time.Parse(time.RFC3339, run.Note("copied at")); err != nil || c.Now().Sub(made) > copyServes {
					return false, &family.Error{Kind: family.Refused, Detail: "the copy of the database is more than a day old, and what was written since is not in it; " +
						"the database was not erased. Give this task up and start the removal again: it makes a new copy"}
				}
				return following(run, "the removal of the database", func(asked string) (gcp.Left, error) {
					return g.RemoveDatabase(ctx, write, run.Note("platform"), instanceName(), has.Database, asked)
				})
			})
	}
	if has.Uses {
		add("Remove the users of the database", waitShort,
			func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, error) {
				account := run.Note("leaving")
				if account == "" {
					all, err := g.DatabaseAccounts(ctx, write, run.Note("platform"), instanceName(), has.Box)
					if err != nil {
						return false, err
					}
					if len(all) == 0 {
						return patient(run, "the removal of the users of the database", true, nil)
					}
					account = all[0]
				}
				ready, asked, err := g.LeaveDatabase(ctx, write, run.Note("platform"), instanceName(), account, run.Note("leaving by"))
				if err != nil {
					return false, err
				}
				if ready {
					// The next one, or the reading that none is left.
					account, asked = "", ""
				}
				run.SetNote("leaving", account)
				run.SetNote("leaving by", asked)
				return patient(run, "the removal of the users of the database", false, nil)
			})
	}
	if has.Stopped {
		steps = append(steps, c.turnFor("Stop the shared instance again", false))
	}
	// Also when nothing said that it is there: a removal that stopped before
	// this leaves a box on the network and nothing that shows it.
	add("Take the box off the shared network, if it is on it", waitLong,
		func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, error) {
			if run.Note("platform") == "" {
				return true, nil
			}
			return following(run, "the way out of the shared network", func(asked string) (gcp.Left, error) {
				return g.LeaveNetwork(ctx, write, gcp.Attached{Host: run.Note("platform"), Network: platformNetwork, Region: platformRegion,
					Box: has.Box, Number: run.Note("number")}, asked)
			})
		})
	if len(has.Others) > 0 {
		add("Take back what let "+environment+" read the images of the other environments, if something did", waitShort,
			func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, error) {
				boxes, err := c.GCP.Boxes(ctx, read)
				if err != nil {
					return false, err
				}
				for _, b := range boxes {
					if !b.Managed || b.Labels[cloud.LabelProject] != projectName || b.ID == has.Box {
						continue
					}
					there, err := c.GCP.Resources(ctx, read, b.ID)
					if err != nil {
						return false, err
					}
					for _, r := range there.Resources {
						if r.Kind != cloud.ImageRegistry || !r.Managed {
							continue
						}
						if err := g.RemoveReader(ctx, write, gcp.Image{Box: b.ID, Region: r.Region, Registry: r.Name}, run.Note("number")); err != nil {
							return false, err
						}
					}
				}
				return true, nil
			})
	}
	return steps
}
