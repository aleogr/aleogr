package server

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/door"
	doorcf "github.com/aleogr/aleogr/api/internal/door/cloudflare"
	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/task"
)

// The last part of a launch opens the address of the project to anyone, and
// "Close", on the screen of the environment, puts its guest list in front
// again (docs/layout.md, "Launching"; decision 77). The list is kept while
// the address is open.
const (
	openKind  = "open environment"
	closeKind = "close environment"
)

// opening is what there is at the address before it opens, as it is shown.
type opening struct {
	Guests int `json:"guests"`
	// Records is how many others the domain has, made outside the console.
	Records int `json:"records"`
	// Alias is the environment the clean alias points to now. Empty: none.
	Alias string `json:"alias,omitempty"`
}

type openInput struct {
	ownAddressInput
	Services  []string `json:"services"`
	Instances int      `json:"instances"`
	Has       opening  `json:"has"`
}

func (in openInput) wrong() error {
	if err := in.ownAddressInput.wrong(); err != nil {
		return err
	}
	if in.Instances < 1 || in.Instances > mostInstances {
		return errors.New("each service has from 1 to 3 instances at most")
	}
	if len(in.Services) == 0 || len(in.Services) > initializeServices {
		return errors.New("not the services whose cost was shown")
	}
	for _, s := range in.Services {
		if !shortName.MatchString(s) {
			return errors.New("not the name of a service")
		}
	}
	for s := range in.Door {
		if !slices.Contains(in.Services, s) {
			return errors.New("the address leads to a service whose cost was not shown")
		}
	}
	if in.Has.Guests < 0 || in.Has.Records < 0 || (in.Has.Alias != "" && (!shortName.MatchString(in.Has.Alias) || in.Has.Alias == in.Environment)) {
		return errors.New("not what there is at an address")
	}
	return nil
}

// openAt tells whether the door of an environment answers anyone at an
// address.
func (c *connections) openAt(ctx context.Context, name, address string) (bool, error) {
	doors, err := c.Door.Doors(ctx)
	return slices.ContainsFunc(doors, func(d doorcf.Standing) bool { return d.Name == name && d.Address == address && !d.Closed }), err
}

// aliasAway tells whether the clean alias sends the visitor to the domain
// of the project.
func (c *connections) aliasAway(ctx context.Context, projectName string) (bool, error) {
	domain, err := c.Door.Domain(ctx)
	if err != nil {
		return false, err
	}
	doors, err := c.Door.Doors(ctx)
	return slices.ContainsFunc(doors, func(d doorcf.Standing) bool {
		return d.Project == projectName && d.Address == projectName+"."+domain && d.To != ""
	}), err
}

// aliasPoints names the environment the clean alias points to. Empty: none,
// or it already sends the visitor to the domain.
func (c *connections) aliasPoints(ctx context.Context, projectName string) (string, error) {
	if away, err := c.aliasAway(ctx, projectName); err != nil || away {
		return "", err
	}
	at, err := c.Door.AliasAt(ctx, projectName)
	if err != nil {
		return "", err
	}
	for _, environment := range slices.Sorted(maps.Keys(at)) {
		return environment, nil
	}
	return "", nil
}

// OpeningPath answers what there is at the address of a launch before it
// opens, for the page that opens it. It only reads.
const OpeningPath = "/api/opening"

func (c *connections) opening(w http.ResponseWriter, r *http.Request) {
	if !c.guestsAble(w) {
		return
	}
	q := r.URL.Query()
	project, environment, domain := q.Get("project"), q.Get("environment"), q.Get("domain")
	if !shortName.MatchString(project) || !shortName.MatchString(environment) || project == platformProject || !launchDomain(domain) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not valid", "detail": "not a project, its environment and its domain"})
		return
	}
	var has opening
	on, err := c.Door.GuestsOf(r.Context(), door.Name(project, environment))
	if err == nil {
		has.Guests = len(on.Guests)
		has.Alias, err = c.aliasPoints(r.Context(), project)
	}
	if err == nil {
		records, failed := c.recordsOf(r.Context(), domain)
		_, has.Records, _ = otherRecords(domain, records)
		err = failed
	}
	if err != nil {
		refuseLeft(w, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Has    opening   `json:"has"`
		ReadAt time.Time `json:"readAt"`
	}{has, c.Now().UTC()})
}

// answersStep is a step that changes whether a service answers anyone.
func (c *connections) answersStep(name, what string, do func(ctx context.Context, g *gcp.GCP, write family.Access) (bool, error)) task.StepDef {
	return c.cloudStep(name, waitShort, func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
		ready, err := do(ctx, g, write)
		ready, err = patient(run, what, ready, err)
		return ready, nil, err
	})
}

func (c *connections) openTask() task.Kind {
	needs := []task.Need{readsGitHub, {Vendor: "gcp"}, {Vendor: "gcp", Write: true}, {Vendor: "cloudflare", Write: true}}
	return task.Kind{Needs: needs, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in openInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("opening takes the repository, the project, the environment, the domain, where it leads, the services and what was shown of it")
		}
		if err := in.wrong(); err != nil {
			return task.Plan{}, err
		}
		doorName := door.Name(in.Project, in.Environment)
		no := func(why string) error {
			return &family.Error{Kind: family.Refused, Detail: why + "; nothing was opened"}
		}
		costs := launchInput{Services: in.Services, Instances: in.Instances}
		where := "Google Cloud"

		plan := task.Plan{Name: "Open to everyone", Project: in.Project, Environment: in.Environment,
			Monthly:  launchCosts(costs),
			CostNote: "Prices of the vendor's list for " + platformRegion + ", read on " + servicePricesRead + ". The bill comes in the currency of who pays"}
		points := "Points to no environment"
		if in.Has.Alias != "" {
			points = "Opens " + in.Has.Alias + ", for its guests"
		}
		now := "Nobody: its guest list is empty"
		if in.Has.Guests > 0 {
			now = count(in.Has.Guests, "guest", "guests")
		}
		plan.Before = []task.Line{{What: "Who opens " + in.Domain, Where: "Cloudflare", Now: now, After: "Anyone"}}
		for _, l := range leads(in.Door) {
			plan.Before = append(plan.Before, task.Line{What: "The service " + in.Project + "-" + l.Service + ", at its own address at Google", Where: where,
				Now: "Refuses who has no pass", After: "Answers anyone too"})
		}
		plan.Before = append(plan.Before, task.Line{What: in.Project + "." + consoleDomain, Where: "Cloudflare", Now: points, After: "Sends the visitor to " + in.Domain})
		plan.Stays = []task.Line{
			{What: "The other records of " + in.Domain + ": " + strconv.Itoa(in.Has.Records) + ", e-mail among them, if it has any. They are read before and after, and have to be equal", Where: "Cloudflare"},
			{What: "The guest list of " + in.Domain + ": kept as it is, for when you close the address again", Where: "Cloudflare"},
			{What: "The other environments of " + in.Project + ": closed, only guests", Where: "Cloudflare"},
		}

		plan.Steps = []task.StepDef{
			in.readAgain(c, no, func(file []byte, said inFile) error {
				if said.Instances != in.Instances {
					return no("the project file changed since this was shown: how many instances each service may have is no longer the same")
				}
				if said.OwnDatabase {
					return no("the project uses a database instance of its own, which the console does not make yet")
				}
				// A database instance of its own is refused above: the one the
				// project has costs nothing here.
				shown := costs
				shown.Database = hasDatabase(file)
				return shown.asShown(file)
			}),
			in.find(c, no),
			c.cloudStep("See that each service runs a version of the project, with "+atMost(in.Instances), waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					for _, s := range in.Services {
						name := in.Project + "-" + s
						runs, err := g.Runs(ctx, write, gcp.Placed{Box: run.Note("box"), Region: run.Note("region"), Name: name})
						switch {
						case err != nil:
							return false, nil, err
						case runs.Image == gcp.Placeholder:
							return false, nil, no(name + " still shows the vendor's sample page: promote a version to " + in.Environment + " first")
						case runs.Most != in.Instances:
							has := "no ceiling of instances"
							if runs.Most > 0 {
								has = "a ceiling of " + strconv.Itoa(runs.Most)
							}
							return false, nil, no(name + " has " + has + " in the cloud, and the cost was shown with " + strconv.Itoa(in.Instances) +
								". \"Initialize again\", on the environment, puts the ceiling of the project file")
						}
					}
					return true, nil, nil
				}),
			in.recordsBefore(c, no),
			{Name: "See that the address stands, and where " + in.Project + "." + consoleDomain + " leads", Vendor: "cloudflare", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
				doors, err := c.Door.Doors(ctx)
				if err != nil {
					return task.Result{}, err
				}
				if !slices.ContainsFunc(doors, func(d doorcf.Standing) bool { return d.Name == doorName && d.Address == in.Domain }) {
					return task.Result{}, no(in.Domain + " does not stand at the door of " + in.Environment + ": make the address first, in the launch")
				}
				if away, err := c.aliasAway(ctx, in.Project); err != nil || away {
					return task.Result{}, err
				}
				points, err := c.aliasPoints(ctx, in.Project)
				if err != nil {
					return task.Result{}, err
				}
				if points != in.Has.Alias {
					return task.Result{}, no("the clean alias points to " + cmp.Or(points, "no environment") + " now, and not to what was shown")
				}
				return task.Result{}, nil
			}},
		}
		for _, l := range leads(in.Door) {
			name := in.Project + "-" + l.Service
			plan.Steps = append(plan.Steps, c.cloudStep("Let anyone call "+name+", with "+atMost(in.Instances), waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					ready, err := g.EnsureOpen(ctx, write, gcp.Placed{Box: run.Note("box"), Region: run.Note("region"), Name: name}, in.Instances)
					ready, err = patient(run, "the open service "+name, ready, err)
					return ready, []task.Item{{Name: name + ", open to anyone", Kind: "service"}}, err
				}))
		}
		if in.Has.Alias != "" {
			plan.Steps = append(plan.Steps, c.aliasStep("Take the address "+in.Project+" off the door of "+in.Has.Alias, func(ctx context.Context) error {
				return c.Door.RemoveAlias(ctx, door.Name(in.Project, in.Has.Alias))
			}))
		}
		plan.Steps = append(plan.Steps,
			task.StepDef{Name: "Open " + in.Domain + " to anyone; its guest list is kept", Vendor: "cloudflare", Do: func(ctx context.Context, _ *task.Run) (task.Result, error) {
				return task.Result{Made: []task.Item{{Name: in.Domain + ", open to anyone", Kind: "address"}}}, c.Door.Open(ctx, doorName, in.Domain)
			}},
			c.aliasStep("Send the visitor of "+in.Project+"."+consoleDomain+" to "+in.Domain, func(ctx context.Context) error {
				return c.Door.Redirect(ctx, doorName, in.Domain)
			}),
			task.StepDef{Name: "Read the address back, open", Vendor: "cloudflare", Do: func(ctx context.Context, _ *task.Run) (task.Result, error) {
				open, err := c.openAt(ctx, doorName, in.Domain)
				if err == nil && !open {
					err = errors.New("read back, " + in.Domain + " does not show open to anyone")
				}
				return task.Result{}, err
			}},
			in.recordsAgain(c, "The address is open"),
		)
		return plan, nil
	}}
}

func (c *connections) closeTask() task.Kind {
	needs := []task.Need{{Vendor: "gcp"}, {Vendor: "gcp", Write: true}, {Vendor: "cloudflare", Write: true}}
	return task.Kind{Needs: needs, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in struct {
			environmentInput
			Domain string `json:"domain"`
			// Alias: the clean alias sends the visitor to the domain.
			Alias bool `json:"alias"`
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("closing takes the repository, the project, the environment and the domain")
		}
		if err := in.wrong(); err != nil {
			return task.Plan{}, err
		}
		if !launchDomain(in.Domain) {
			return task.Plan{}, errors.New("not the domain of a project: the console's own is not one")
		}
		doorName := door.Name(in.Project, in.Environment)
		plan := task.Plan{Name: "Close", Project: in.Project, Environment: in.Environment, Cost: "No cost"}
		plan.Before = []task.Line{
			{What: "Who opens " + in.Domain, Where: "Cloudflare", Now: "Anyone", After: "Only who is on its guest list"},
			{What: "The services of " + in.Environment + ", at their own addresses at Google", Where: "Google Cloud", Now: "Answer anyone", After: "Refuse who has no pass"},
		}
		if in.Alias {
			plan.Before = append(plan.Before, task.Line{What: in.Project + "." + consoleDomain, Where: "Cloudflare", Now: "Sends the visitor to " + in.Domain, After: "Does not answer"})
		}
		plan.Stays = []task.Line{
			{What: "The guest list of " + in.Domain + ", with who is on it", Where: "Cloudflare"},
			{What: "The address " + in.Domain + ", its certificate and the other records of the domain", Where: "Cloudflare"},
			{What: "The services of " + in.Environment + " and the version they run", Where: "Google Cloud"},
		}
		plan.Steps = []task.StepDef{
			// The address first: from here on nobody else enters by it.
			{Name: "Put the guest list in front of " + in.Domain + " again", Vendor: "cloudflare", Do: func(ctx context.Context, _ *task.Run) (task.Result, error) {
				return task.Result{Made: []task.Item{{Name: in.Domain + ", closed", Kind: "address"}}}, c.Door.Shut(ctx, doorName, in.Domain)
			}},
			in.find(c, func(why string) error {
				return &family.Error{Kind: family.Refused, Detail: why + ". The address is closed already; the services still answer at their own addresses at Google"}
			}),
			c.cloudStep("Make the services check again who calls them", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					box := run.Note("box")
					reading, err := c.GCP.Resources(ctx, read, box)
					if err == nil {
						err = programsRead(reading, in.Environment, "which services answer anyone")
					}
					if err != nil {
						return false, nil, err
					}
					ready := true
					for _, r := range reading.Resources {
						if !r.Managed || r.Kind != cloud.Service || !strings.HasPrefix(r.Name, in.Project+"-") {
							continue
						}
						done, err := g.EnsureClosed(ctx, write, gcp.Placed{Box: box, Region: r.Region, Name: r.Name})
						if err != nil {
							return false, nil, err
						}
						ready = ready && done
					}
					ready, err = patient(run, "the closed services", ready, nil)
					return ready, nil, err
				}),
			{Name: "Read the address back, closed", Vendor: "cloudflare", Do: func(ctx context.Context, _ *task.Run) (task.Result, error) {
				open, err := c.openAt(ctx, doorName, in.Domain)
				if err == nil && open {
					err = errors.New("read back, " + in.Domain + " still shows open to anyone")
				}
				return task.Result{Made: []task.Item{{Name: in.Environment, Kind: "environment", Link: "/console/projects/" + in.Project + "/" + in.Environment}}}, err
			}},
		}
		return plan, nil
	}}
}
