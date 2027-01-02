package server

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/door"
	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/task"
)

// "Apply the change" (docs/layout.md, "Changing"): an environment that is
// in the cloud and is not as the project file says any more is made so.
// Only what differs is done. What only the code or the launch changes, the
// version of Go and whether a component is public, is not told here.
const applyChangeKind = "apply change"

// change is one thing the file says and the cloud does not have that way.
type change struct {
	// What is a program that is not there, a schedule, a path of the
	// address, whether anyone may call it, the use of the database, or the
	// clean alias, which is of the environment and of no component.
	What      string `json:"what"`
	Component string `json:"component"`
	// Kind is what runs the component: service, static site or job.
	Kind string `json:"kind,omitempty"`
	// Now is as the cloud has it, and After as the file says. Empty: not
	// there. A schedule tells its time and a path itself; the use of the
	// database and being open to anyone are "yes"; the clean alias, the
	// environment it opens.
	Now   string `json:"now,omitempty"`
	After string `json:"after,omitempty"`
}

// environmentChanges is everything that differs in one environment, as it
// is shown before the task and as the task finds it again. Box empty: the
// environment is not in the cloud, and "Initialize" makes it.
type environmentChanges struct {
	Box     string   `json:"box,omitempty"`
	Region  string   `json:"region,omitempty"`
	From    string   `json:"from,omitempty"` // where its versions are promoted from
	Changes []change `json:"changes"`
	// Instances is how many a new service may have at once. Absent: the
	// file sets no ceiling.
	Instances int `json:"instances,omitempty"`
	// Door is where the address leads once the change is made, and Tenants
	// whose addresses follow it. Only when a path changes.
	Door    map[string]string `json:"door,omitempty"`
	Tenants []string          `json:"tenants,omitempty"`
	// Domain is the project's own, when the address is there and not under
	// the console's.
	Domain string `json:"domain,omitempty"`
	// Kept is how many schedules of the environment stay, and Elsewhere how
	// many there are outside it: what the cost of a new one depends on.
	// Only when there is a new one.
	Kept      int  `json:"kept,omitempty"`
	Elsewhere *int `json:"elsewhere,omitempty"`
}

// same compares two readings. What is elsewhere is counted again apart.
func (e environmentChanges) same(other environmentChanges) bool {
	e.Elsewhere, other.Elsewhere = nil, nil
	a, _ := json.Marshal(e)
	b, _ := json.Marshal(other)
	return bytes.Equal(a, b)
}

func (e environmentChanges) some(has func(change) bool) bool {
	return slices.ContainsFunc(e.Changes, has)
}

func newSchedule(c change) bool { return c.What == "schedule" && c.Now == "" }
func intoDatabase(c change) bool {
	return c.What == "database" && c.After != ""
}

// changesIn compares what a valid project file says of an environment with
// what is in the cloud. It only reads.
func (c *connections) changesIn(ctx context.Context, read family.Access, file []byte, environment string) (environmentChanges, error) {
	out := environmentChanges{Changes: []change{}}
	said := asInFile(file, environment)
	if !said.There {
		return out, &family.Error{Kind: family.NotFound, Detail: "the project file has no environment " + environment}
	}
	boxes, err := c.GCP.Boxes(ctx, read)
	if err != nil {
		return out, err
	}
	for _, b := range boxes {
		if b.Managed && b.Labels[cloud.LabelProject] == said.Name && b.Labels[cloud.LabelEnvironment] == environment {
			out.Box = b.ID
		}
	}
	if out.Box == "" {
		return out, nil
	}
	out.Region, out.From, out.Instances = said.Region, said.From, said.Instances
	reading, err := c.GCP.Resources(ctx, read, out.Box)
	if err == nil {
		err = programsRead(reading, environment, "whether it is as the project file says")
	}
	if err != nil {
		return out, err
	}
	name := func(component string) string { return said.Name + "-" + component }
	there := func(kind, component string) *cloud.Resource {
		for i, r := range reading.Resources {
			if r.Managed && r.Kind == kind && r.Name == name(component) && r.Region == said.Region {
				return &reading.Resources[i]
			}
		}
		return nil
	}
	programs := []change{}
	for _, s := range said.Services {
		programs = append(programs, change{What: "program", Component: s, Kind: "service"})
	}
	for _, s := range said.Sites {
		programs = append(programs, change{What: "program", Component: s, Kind: "static site"})
	}
	for _, s := range said.Jobs {
		programs = append(programs, change{What: "program", Component: s, Kind: "job"})
	}
	slices.SortFunc(programs, func(a, b change) int { return strings.Compare(a.Component, b.Component) })

	scheduled := 0
	for _, p := range programs {
		kind := cloud.Service
		if p.Kind == "job" {
			kind = cloud.Job
		}
		runs := there(kind, p.Component)
		if runs == nil {
			out.Changes = append(out.Changes, p)
		}
		uses, will := "", ""
		if runs != nil {
			if variables, _ := runs.Fields["variables"].([]string); slices.Contains(variables, databaseVariables[2]) {
				uses = "yes"
			}
		}
		if slices.Contains(said.Database, p.Component) {
			will = "yes"
		}
		if uses != will {
			out.Changes = append(out.Changes, change{What: "database", Component: p.Component, Kind: p.Kind, Now: uses, After: will})
		}
		if p.Kind != "job" {
			continue
		}
		now := ""
		if s := there(cloud.ScheduledJob, p.Component); s != nil {
			now, _ = s.Fields["when"].(string)
		}
		after := said.Schedules[p.Component]
		if now != after {
			out.Changes = append(out.Changes, change{What: "schedule", Component: p.Component, Now: now, After: after})
		}
		if now != "" && after != "" {
			scheduled++
		}
	}
	if out.some(newSchedule) {
		out.Kept = scheduled
		if n, err := c.schedulesElsewhere(ctx, read, said.Name, environment); err == nil {
			out.Elsewhere = &n
		}
	}

	// On the project's own domain a launch makes the door, and the paths
	// follow the file from then on.
	reach := said.Reach
	if reach == nil {
		reach = said.Reached
	}
	if reach == nil || !c.Door.Configured() {
		return out, nil
	}
	leadsTo, err := c.Door.Leads(ctx, door.Name(said.Name, environment))
	if err != nil {
		return out, err
	}
	if len(leadsTo) == 0 {
		// No door yet: "Initialize again" makes it, with its guest list.
		return out, nil
	}
	now := map[string]string{} // the path of each component the door leads to
	for _, l := range leadsTo {
		for _, r := range reading.Resources {
			if addresses, _ := r.Fields["addresses"].([]string); r.Managed && r.Kind == cloud.Service && slices.Contains(addresses, l.Origin) {
				now[strings.TrimPrefix(r.Name, said.Name+"-")] = l.Path
			}
		}
	}
	after := map[string]string{}
	for _, l := range leads(reach) {
		after[l.Service] = l.Path
	}
	changed := false
	for _, p := range programs {
		if p.Kind != "job" && now[p.Component] != after[p.Component] {
			out.Changes = append(out.Changes, change{What: "path", Component: p.Component, Now: now[p.Component], After: after[p.Component]})
			changed = true
		}
	}
	if said.Domain != "" {
		// Open to anyone, the services the address leads to are open too, and
		// the others are not (decision 77).
		open, err := c.openAt(ctx, door.Name(said.Name, environment), said.Domain)
		if err != nil {
			return out, err
		}
		for _, p := range programs {
			if !open || p.Kind == "job" {
				continue
			}
			is, will := "", ""
			if runs := there(cloud.Service, p.Component); runs != nil && runs.Fields["access"] == "open" {
				is = "yes"
			}
			if after[p.Component] != "" {
				will = "yes"
			}
			if is != will {
				out.Changes = append(out.Changes, change{What: "open", Component: p.Component, Kind: p.Kind, Now: is, After: will})
			}
		}
	} else {
		if err := c.aliasChange(ctx, said, environment, &out); err != nil {
			return out, err
		}
	}
	if !changed {
		return out, nil
	}
	out.Door, out.Tenants, out.Domain = reach, said.Tenants, said.Domain
	// A component that is on its way out of the cloud goes on answering
	// until it is removed, unless another takes its place.
	for component, path := range now {
		known := slices.ContainsFunc(programs, func(p change) bool { return p.Component == component })
		taken := slices.ContainsFunc(programs, func(p change) bool { return after[p.Component] == path })
		if !known && !taken && shortName.MatchString(component) {
			out.Door[component] = map[bool]string{true: "main", false: "path"}[path == "/"]
		}
	}
	return out, nil
}

// fileOf reads the project file of a repository, when it is valid and of
// this project.
func (c *connections) fileOf(ctx context.Context, token, owner, name, projectName string) ([]byte, error) {
	full := owner + "/" + name
	got, err := c.GitHub.ProjectFile(ctx, token, owner, name)
	switch {
	case err != nil:
		return nil, err
	case got == nil:
		return nil, &family.Error{Kind: family.NotFound, Detail: "there is no project file in " + full}
	case len(project.Check(got.Content)) > 0:
		return nil, &family.Error{Kind: family.Refused, Detail: "the project file is not valid"}
	case asInFile(got.Content, "").Name != projectName:
		return nil, &family.Error{Kind: family.Refused, Detail: full + " is not the repository of the project " + projectName}
	}
	return got.Content, nil
}

// ChangesPath answers what the file says and the cloud does not have that
// way, for the screen of an environment and the page that applies it.
const ChangesPath = "/api/changes"

func (c *connections) changes(w http.ResponseWriter, r *http.Request) {
	files, err := c.github.use(w, r)
	if err != nil {
		c.github.refuse(w, r, err)
		return
	}
	access, err := c.gcp.use(w, r)
	if err != nil {
		c.gcp.refuse(w, r, err)
		return
	}
	q := r.URL.Query()
	in := environmentInput{Owner: q.Get("owner"), Name: q.Get("name"), Project: q.Get("project"), Environment: q.Get("environment")}
	if err := in.wrong(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not valid", "detail": err.Error()})
		return
	}
	file, err := c.fileOf(r.Context(), files.Token, in.Owner, in.Name, in.Project)
	var has environmentChanges
	if err == nil {
		has, err = c.changesIn(r.Context(), access, file, in.Environment)
	}
	if err != nil {
		refuseLeft(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"has": has, "readAt": c.Now().UTC()})
}

// wrong tells what of the changes cannot be as the console shows them.
func (e environmentChanges) wrong(projectName, environment string) error {
	start := environmentBox(projectName, environment, "")
	if !regionName.MatchString(e.Region) || !strings.HasPrefix(e.Box, start) || !boxSuffix.MatchString(strings.TrimPrefix(e.Box, start)) ||
		(e.From != "" && !shortName.MatchString(e.From)) || e.Kept < 0 || e.Kept > initializeServices || len(e.Changes) > 5*initializeServices+1 ||
		(e.Elsewhere != nil && (*e.Elsewhere < 0 || *e.Elsewhere > 10000)) || len(e.Tenants) > maxTenants ||
		e.Instances < 0 || e.Instances > mostInstances {
		return errors.New("not an environment that is in the cloud")
	}
	if len(e.Changes) == 0 {
		return errors.New("there is nothing to apply: the cloud is as the project file says")
	}
	path := func(p, component string) bool { return p == "" || p == "/" || p == "/"+component }
	when := func(s string) bool { return s == "" || (cronWhen.MatchString(s) && len(s) <= 100) }
	yes := func(s string) bool { return s == "" || s == "yes" }
	kinds := []string{"service", "static site", "job"}
	for _, c := range e.Changes {
		ok := shortName.MatchString(c.Component)
		switch c.What {
		case "program":
			ok = ok && slices.Contains(kinds, c.Kind) && c.Now == "" && c.After == ""
		case "database":
			ok = ok && (c.Kind == "service" || c.Kind == "job") && yes(c.Now) && yes(c.After) && c.Now != c.After &&
				(c.After == "" || e.Region == platformRegion)
		case "open":
			ok = ok && (c.Kind == "service" || c.Kind == "static site") && yes(c.Now) && yes(c.After) && c.Now != c.After && (c.After == "" || e.Instances > 0)
		case "schedule":
			ok = ok && when(c.After) && len(c.Now) <= 100 && c.Now != c.After
		case "path":
			ok = ok && path(c.Now, c.Component) && path(c.After, c.Component) && c.Now != c.After && len(e.Door) > 0
		case "alias":
			ok = c.Component == "" && c.Kind == "" && (c.Now == environment && c.After == "" ||
				c.After == environment && c.Now != environment && (c.Now == "" || shortName.MatchString(c.Now)))
		default:
			ok = false
		}
		if !ok {
			return errors.New("not a change the console makes in an environment")
		}
	}
	for component, how := range e.Door {
		if !shortName.MatchString(component) || (how != "main" && how != "path") {
			return errors.New("not where an address leads")
		}
	}
	if e.Domain != "" && !launchDomain(e.Domain) {
		return errors.New("not the domain of a project")
	}
	for _, tenant := range e.Tenants {
		if !shortName.MatchString(tenant) {
			return errors.New("not the names of the tenants of an environment")
		}
	}
	return nil
}

func (c *connections) applyChangeTask() task.Kind {
	needs := []task.Need{readsGitHub, {Vendor: "gcp"}, {Vendor: "gcp", Write: true}}
	return task.Kind{Needs: needs, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in struct {
			environmentInput
			Has environmentChanges `json:"has"`
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("applying a change takes the repository, the project, the environment and what was shown of it")
		}
		if err := in.wrong(); err != nil {
			return task.Plan{}, err
		}
		has := in.Has
		if err := has.wrong(in.Project, in.Environment); err != nil {
			return task.Plan{}, err
		}
		short, full := in.Project+"-"+in.Environment, in.Owner+"/"+in.Name
		answers := cmp.Or(has.Domain, short)
		database := strings.ReplaceAll(short, "-", "_") + "_" + strings.TrimPrefix(has.Box, environmentBox(in.Project, in.Environment, ""))
		labels := map[string]string{cloud.LabelManaged: "true", cloud.LabelProject: in.Project, cloud.LabelEnvironment: in.Environment}
		at := building{c: c, project: in.Project, environment: in.Environment, box: has.Box, region: has.Region, labels: labels, mark: cloud.Mark(labels), most: has.Instances}
		where := "Google Cloud · " + has.Region

		// Each part has its lines before the start and its steps, in the
		// order they are done: what runs, the database, the schedules, and
		// the address last, once there is something to lead to.
		plan := task.Plan{Name: "Apply the change", Project: in.Project, Environment: in.Environment, Cost: "No cost"}
		say := func(what, where, cost string) {
			plan.Before = append(plan.Before, task.Line{What: what, Where: where, Cost: cost})
		}
		var programs, enters, leaves, times, opens, moves, shuts, alias []task.StepDef
		var runs, jobs, starts []string
		paid, new := 0, 0
		until := "the project publishes its first version"
		if has.From != "" {
			until = "a version is promoted from " + has.From
		}
		for _, ch := range has.Changes {
			name := in.Project + "-" + ch.Component
			switch ch.What {
			case "program":
				programs = append(programs, at.program(ch.Component, ch.Kind))
				if ch.Kind == "job" {
					jobs = append(jobs, ch.Component)
					say("Job "+name+": made and not started, holding the vendor's sample until "+until, where, "")
				} else {
					runs = append(runs, ch.Component)
					say(strings.ToUpper(ch.Kind[:1])+ch.Kind[1:]+" "+name+": closed, asleep while nobody calls it, showing the vendor's sample page until "+until, where, "")
				}
			case "database":
				if ch.After != "" {
					enters = append(enters, at.uses(ch.Component, ch.Kind == "job", database)...)
					say("Database "+database+": "+name+" signs in to it as itself, with no password, and is told where it is ("+strings.Join(databaseVariables, ", ")+"). The database is made, if it is not there yet",
						"Shared platform · "+platformRegion, "")
				} else {
					leaves = append(leaves, at.leavesDatabase(ch.Component, ch.Kind == "job")...)
					say("Database "+database+": what lets "+name+" in is taken out, and "+name+" is no longer told where it is; the data stays. Its code must not ask for the database any more",
						"Shared platform · "+platformRegion, "")
				}
			case "schedule":
				switch {
				case ch.After == "":
					times = append(times, at.unscheduled(ch.Component))
					say("Schedule "+name+", "+ch.Now+": taken out. The job stays, and runs only when someone starts it", where, "")
				default:
					starts = append(starts, ch.Component)
					times = append(times, at.schedule(ch.Component, ch.After))
					if ch.Now != "" {
						say("Schedule "+name+": from "+ch.Now+" to "+ch.After+", in UTC", where, "")
						continue
					}
					new++
					cost := ""
					if has.Elsewhere == nil {
						cost = "Up to " + dollars(priceSchedule) + " a month"
					} else if *has.Elsewhere+has.Kept+new > freeSchedules {
						cost = dollars(priceSchedule) + " a month"
					}
					if cost != "" {
						paid++
					}
					say("Schedule "+name+": starts the job by itself at "+ch.After+", in UTC", where, cost)
				}
			case "path":
				line := "Address " + answers + ": "
				if ch.Now != "" {
					line += ch.Now + " no longer leads to " + name
				}
				if ch.Now != "" && ch.After != "" {
					line += ", and "
				}
				if ch.After != "" {
					line += ch.After + " leads to " + name
				}
				say(line, "Cloudflare", "")
			case "open":
				program := gcp.Placed{Box: has.Box, Region: has.Region, Name: name}
				if ch.After == "" {
					shuts = append(shuts, c.answersStep("Close "+name+": it is no longer at an address open to anyone", "the closed service "+name,
						func(ctx context.Context, g *gcp.GCP, write family.Access) (bool, error) {
							return g.EnsureClosed(ctx, write, program)
						}))
					say(strings.ToUpper(ch.Kind[:1])+ch.Kind[1:]+" "+name+": refuses again who has no pass", where, "")
					continue
				}
				opens = append(opens, c.answersStep("Let anyone call "+name+", with "+atMost(has.Instances), "the open service "+name,
					func(ctx context.Context, g *gcp.GCP, write family.Access) (bool, error) {
						return g.EnsureOpen(ctx, write, program, has.Instances)
					}))
				say(strings.ToUpper(ch.Kind[:1])+ch.Kind[1:]+" "+name+": answers anyone, as the address it is at, with "+atMost(has.Instances), where,
					"US$0.00 expected, about US$"+strconv.FormatInt((priceBusyMonth*int64(has.Instances)+500000)/1000000, 10)+" a month at worst")
			case "alias":
				if ch.Now != "" {
					alias = append(alias, c.aliasStep("Take the address "+in.Project+" off the door of "+ch.Now, func(ctx context.Context) error {
						return c.Door.RemoveAlias(ctx, door.Name(in.Project, ch.Now))
					}))
				}
				if ch.After == "" {
					say("Address "+in.Project+", the clean alias: no longer answers. "+in.Environment+" stays as it is, at its own address", "Cloudflare", "")
					continue
				}
				alias = append(alias, c.aliasStep("Stand the address "+in.Project+" at the door of "+ch.After+", behind its guest list", func(ctx context.Context) error {
					return c.Door.EnsureAlias(ctx, door.Name(in.Project, ch.After))
				}))
				line := "Address " + in.Project + ", the clean alias: opens " + ch.After + ", closed by the same guest list"
				if ch.Now != "" {
					line += "; until now it opened " + ch.Now + ", and for a moment it does not answer"
				}
				say(line, "Cloudflare", "")
			}
		}
		if paid > 0 {
			plan.Cost = dollars(int64(paid)*priceSchedule) + " a month"
			if has.Elsewhere == nil {
				plan.Cost = "Up to " + plan.Cost
			}
			plan.CostNote = "The vendor gives " + strconv.Itoa(freeSchedules) + " schedules free to a billing account and charges " +
				dollars(priceSchedule) + " a month for each one more, running or not. "
		}
		if len(opens) > 0 {
			worst := "US$0.00 expected, up to about US$" + strconv.FormatInt((int64(len(opens))*priceBusyMonth*int64(has.Instances)+500000)/1000000, 10) + " a month for what opens"
			if paid > 0 {
				plan.Cost += ", and " + worst
			} else {
				plan.Cost = worst
			}
			plan.CostNote += "At worst is every instance busy day and night all month, by the prices of the vendor's list read on " + servicePricesRead + ". "
		}
		if len(programs) > 0 {
			plan.CostNote += "What sleeps or does not run costs nothing. "
		}
		if len(enters) > 0 {
			plan.CostNote += "The shared instance has to be on for a program to enter the database, and is charged by the hour while on, as the Shared platform screen shows. "
		}
		plan.CostNote = strings.TrimSpace(plan.CostNote)

		plan.Steps = []task.StepDef{c.cloudStep("Read again what the project file says and what is in the cloud", waitShort,
			func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
				files, err := run.Access(readsGitHub)
				if err != nil {
					return false, nil, err
				}
				file, err := c.fileOf(ctx, files.Token, in.Owner, in.Name, in.Project)
				if err != nil {
					return false, nil, err
				}
				now, err := c.changesIn(ctx, read, file, in.Environment)
				if err != nil {
					return false, nil, err
				}
				if !now.same(has) {
					return false, nil, &family.Error{Kind: family.Refused,
						Detail: "what differs between the project file and the cloud is no longer the same as it was shown. Nothing was done; open the page again"}
				}
				if has.From == "" && len(programs) > 0 {
					repo, err := c.GitHub.Repository(ctx, files.Token, in.Owner, in.Name)
					switch {
					case err != nil:
						return false, nil, err
					case repo == nil || repo.ID == "" || repo.OwnerID == "" || !branchName.MatchString(repo.MainLine):
						return false, nil, &family.Error{Kind: family.Unavailable, Detail: "GitHub did not say the numbers and the main line of " + full + "; nothing was done"}
					}
					run.SetNote("repository", repo.ID)
					run.SetNote("owner", repo.OwnerID)
					run.SetNote("main line", repo.MainLine)
				}
				if len(enters) > 0 {
					place, err := g.Above(ctx, write, has.Box)
					if err != nil {
						return false, nil, err
					}
					run.SetNote("number", place.Number)
				}
				if len(leaves) > 0 {
					platform, err := c.platformBox(ctx, read)
					if err != nil {
						return false, nil, err
					}
					if platform != nil {
						run.SetNote("platform", platform.ID)
					}
				}
				return true, nil, nil
			})}
		add := func(steps ...task.StepDef) { plan.Steps = append(plan.Steps, steps...) }
		if len(programs)+len(enters)+len(starts) > 0 {
			add(at.switchOn(len(starts) > 0, len(enters) > 0))
		}
		if len(enters) > 0 {
			// The instance may be off: that is known before anything is made.
			add(at.database(database)...)
		}
		add(programs...)
		add(enters...)
		add(leaves...)
		if new > 0 && has.Elsewhere != nil {
			add(at.countAgain(*has.Elsewhere, has.Kept+new))
		}
		if len(starts) > 0 {
			add(at.starter(starts))
		}
		add(times...)
		if has.From == "" && len(programs) > 0 {
			add(at.repository(full), at.publisher(runs, jobs))
		}
		if has.Door != nil || len(alias) > 0 {
			plan.Also = []task.Need{{Vendor: "cloudflare", Write: true}}
		}
		if has.Door != nil {
			address := doorway{c: c, project: in.Project, environment: in.Environment, tenants: has.Tenants, own: has.Domain, mark: at.mark,
				box:    func(*task.Run) string { return has.Box },
				region: func(*task.Run) string { return has.Region }}
			moves = append(moves, at.caller(address, has.Door),
				address.open("Lead the address "+answers+" to where the project file says", func(*task.Run) map[string]string { return has.Door }))
		}
		add(opens...)
		add(moves...)
		add(shuts...)
		add(alias...)
		add(c.cloudStep("Read back that the cloud is as the project file says", waitShort,
			func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
				files, err := run.Access(readsGitHub)
				if err != nil {
					return false, nil, err
				}
				file, err := c.fileOf(ctx, files.Token, in.Owner, in.Name, in.Project)
				if err != nil {
					return false, nil, err
				}
				now, err := c.changesIn(ctx, read, file, in.Environment)
				if err != nil {
					return false, nil, err
				}
				// Only what this task changed: the file may ask for more by now.
				left := now.some(func(n change) bool { return slices.Contains(has.Changes, n) })
				ready, err := patient(run, "the change, read back,", !left, nil)
				return ready, []task.Item{{Name: in.Environment, Kind: "environment", Link: "/console/projects/" + in.Project + "/" + in.Environment}}, err
			}))
		return plan, nil
	}}
}

// aliasChange compares where the clean alias is with what the file says.
func (c *connections) aliasChange(ctx context.Context, said inFile, environment string, out *environmentChanges) error {
	alias, err := c.Door.AliasAt(ctx, said.Name)
	if err != nil {
		return err
	}
	// While the project is open at its own domain the alias sends the visitor
	// there (decision 78): it is of no environment.
	if away, err := c.aliasAway(ctx, said.Name); err != nil || away {
		return err
	}
	if whole, here := alias[environment]; here && !said.Alias {
		out.Changes = append(out.Changes, change{What: "alias", Now: environment})
	} else if said.Alias && (!whole || len(alias) > 1) {
		other := ""
		for _, at := range slices.Sorted(maps.Keys(alias)) {
			if at != environment {
				other = at
				break
			}
		}
		out.Changes = append(out.Changes, change{What: "alias", Now: other, After: environment})
	}
	return nil
}

// aliasStep is a step about the clean alias, at the door alone.
func (c *connections) aliasStep(name string, do func(ctx context.Context) error) task.StepDef {
	return task.StepDef{Name: name, Vendor: "cloudflare", Do: func(ctx context.Context, _ *task.Run) (task.Result, error) {
		return task.Result{}, do(ctx)
	}}
}

// unscheduled is the step that takes out the schedule of a job.
func (b building) unscheduled(job string) task.StepDef {
	p := gcp.Program{Box: b.box, Name: b.project + "-" + job, Region: b.region, Labels: b.of(job)}
	return b.c.cloudStep("Take out the schedule "+p.Name+"; the job stays", waitShort,
		func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
			ready, err := g.RemoveSchedule(ctx, write, p)
			ready, err = patient(run, "the removal of the schedule "+p.Name, ready, err)
			return ready, nil, err
		})
}

// leavesDatabase are the steps that take a program off the database. With
// the shared instance stopped its user stays there, and nobody signs in
// with it.
func (b building) leavesDatabase(component string, job bool) []task.StepDef {
	name := b.project + "-" + component
	variables := map[string]string{}
	for _, v := range databaseVariables {
		variables[v] = ""
	}
	return []task.StepDef{
		b.c.cloudStep("Unplug "+name+" from the network of the database", waitShort,
			func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
				ready, err := g.EnsureUnplugged(ctx, write, gcp.Plugged{Box: b.box, Name: name, Region: b.region, Job: job, Variables: variables})
				ready, err = patient(run, name+" without the network", ready, err)
				return ready, nil, err
			}),
		b.c.cloudStep("Take back what let "+name+" into the database; the data stays", waitShort,
			func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
				if run.Note("platform") == "" {
					return true, nil, nil
				}
				note := "leaving " + component
				ready, asked, err := g.LeaveDatabase(ctx, write, run.Note("platform"), instanceName(), name+"@"+b.box+".iam.gserviceaccount.com", run.Note(note))
				run.SetNote(note, asked)
				ready, err = patient(run, "the way out of the database", ready, err)
				return ready, nil, err
			}),
	}
}
