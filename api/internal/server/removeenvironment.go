package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aleogr/aleogr/api/internal/automation"
	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/door"
	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/repository"
	"github.com/aleogr/aleogr/api/internal/task"
)

// An environment is removed in two steps (docs/layout.md, "Removing"): it
// leaves the project file by a pull request, with the workflow that
// publishes to it; once that is merged, it leaves the cloud, its addresses
// and guest lists first and its box last (decision 75).
const (
	environmentOutKind    = "take environment out"
	environmentOutBranch  = "aleogr/no-environment-"
	removeEnvironmentKind = "remove environment"
	// keptDays is how long the vendor keeps a box marked for removal.
	keptDays = 30
	// copyServes is for how long a copy answers for the database: a task
	// that stopped and went on later than that does not erase it.
	copyServes = 24 * time.Hour
)

// withoutEnvironment returns the project file with one environment less.
// Everything else in the file stays byte for byte. The one another takes
// its versions from stays (decision 70).
func withoutEnvironment(file []byte, environment string) ([]byte, error) {
	start, end, environments, err := elements(file, "environments")
	if err != nil {
		return nil, errors.New("the project file cannot be read: " + err.Error())
	}
	at := -1
	for i, e := range environments {
		var has struct {
			Name     string `json:"name"`
			Versions struct {
				From string `json:"from"`
			} `json:"versions"`
		}
		_ = json.Unmarshal(e.raw, &has)
		if has.Name == environment {
			at = i
		} else if has.Versions.From == environment {
			return nil, errors.New(has.Name + " takes its versions from " + environment + ": remove " + has.Name + " first")
		}
	}
	if at < 0 {
		return nil, errors.New("the project no longer has the environment " + environment)
	}
	from, to := cut(start, end, environments, at)
	out := slices.Concat(file[:from], file[to:])
	if problems := project.Check(out); len(problems) > 0 {
		p := problems[0]
		return nil, errors.New("without the environment " + environment + " the project file would not be valid: " + p.Where + ": " + p.What)
	}
	return out, nil
}

// environmentInput names an environment of a project.
type environmentInput struct {
	Owner       string `json:"owner"`
	Name        string `json:"name"`
	Project     string `json:"project"`
	Environment string `json:"environment"`
}

func (in environmentInput) wrong() error {
	switch {
	case !accountName.MatchString(in.Owner) || !repositoryName.MatchString(in.Name) || in.Name == "." || in.Name == "..":
		return errors.New("not a repository at GitHub")
	case !shortName.MatchString(in.Project) || !shortName.MatchString(in.Environment) || in.Project == platformProject:
		return errors.New("not the short names of a project and of an environment")
	}
	return nil
}

func (c *connections) environmentOutTask() task.Kind {
	return task.Kind{Needs: proposalNeeds, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in environmentInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("an environment that leaves takes the repository, the project and its name")
		}
		if err := in.wrong(); err != nil {
			return task.Plan{}, err
		}
		publish := automation.PublishPath(in.Environment)
		return c.proposal(proposed{
			Owner: in.Owner, Name: in.Name, Project: in.Project, Environment: in.Environment,
			Branch: environmentOutBranch + in.Environment,
			Task:   "Take " + in.Environment + " out of the project file",
			Title:  "Take the environment " + in.Environment + " out of the project",
			Writes: "Take the environment " + in.Environment + " out of the project file (" + repository.ProjectFilePath + "), and the workflow that publishes to it, if there is one (" + publish + ")",
			Cloud: "Nothing changes in the cloud yet: " + in.Environment + " goes on running until the second step, after the merge. " +
				"Closing the pull request gives up",
			Merge: "An environment that stays and publishes by itself is published again, as by any merge",
			Text: "The console proposes to take the environment `" + in.Environment + "` out of `" + repository.ProjectFilePath + "`, with the workflow that publishes to it.\n\n" +
				"Nothing changes in the cloud by this. Once it is merged, no new version is published there, " +
				"and the console asks before it removes the environment from the cloud. Closing this pull request gives up.",
			Change: func(file []byte) ([]byte, error) { return withoutEnvironment(file, in.Environment) },
			Also: func(context.Context, *task.Run, string, []byte) ([]repository.File, error) {
				return []repository.File{{Path: publish, Gone: true}}, nil
			},
		}), nil
	}}
}

// tenantHas is what a tenant has at the door of its environment.
type tenantHas struct {
	Name   string `json:"name"`
	Stands bool   `json:"stands"` // its address answers
	List   bool   `json:"list"`
	Guests int    `json:"guests"` // on its own list
}

// environmentHas is what an environment has in the cloud, as it is shown
// before the removal and as the task finds it again. No guest is named.
type environmentHas struct {
	Box      string `json:"box"` // empty: there is none
	Services int    `json:"services"`
	Jobs     int    `json:"jobs"`
	Stands   bool   `json:"stands"` // its address answers
	List     bool   `json:"list"`
	Guests   int    `json:"guests"`
	Alias    bool   `json:"alias,omitempty"` // the clean alias answers at its door
	// Domain is the project's own, while it answers at the door.
	Domain  string      `json:"domain,omitempty"`
	Tenants []tenantHas `json:"tenants"`
	Others  []string    `json:"others"` // the other environments of the project in the cloud
	// Database is its database in the shared instance; empty: there is none.
	// Uses: something of it signs in to that instance. Stopped: the instance
	// is, and has to be turned on for the copy, which costs.
	Database string `json:"database"`
	Uses     bool   `json:"uses"`
	Stopped  bool   `json:"stopped"`
}

func (h environmentHas) equal(o environmentHas) bool {
	return h.Box == o.Box && h.Services == o.Services && h.Jobs == o.Jobs && h.Stands == o.Stands && h.Alias == o.Alias && h.Domain == o.Domain && h.List == o.List && h.Guests == o.Guests &&
		h.Database == o.Database && h.Uses == o.Uses && h.Stopped == o.Stopped &&
		slices.Equal(h.Tenants, o.Tenants) && slices.Equal(h.Others, o.Others)
}

func (h environmentHas) none() bool {
	return h.Box == "" && !h.Stands && !h.Alias && h.Domain == "" && !h.List && len(h.Tenants) == 0
}

// inTheWay is one thing that prevents a removal: what, why, and either what
// to do, its page at the vendor or the environment to remove first.
type inTheWay struct {
	What        string `json:"what"`
	Why         string `json:"why"`
	Do          string `json:"do,omitempty"`
	Link        string `json:"link,omitempty"`
	Environment string `json:"environment,omitempty"`
}

type environmentStanding struct {
	Has environmentHas `json:"has"`
	Way []inTheWay     `json:"way"`
	// Link is the page of the box at the vendor. Network: the one the vendor
	// makes by itself is there and goes along (decision 72). Unseen: what
	// some region did not answer, where the environment has nothing.
	Link    string   `json:"link"`
	Network bool     `json:"network"`
	Unseen  []string `json:"unseen"`
	// off: the shared instance is stopped, and what is in it is not read.
	off bool
}

// databaseName is the name the database of an environment was born with
// (docs/naming.md): its own, by the end of the name of its box.
func databaseName(projectName, environment, box string) string {
	return strings.ReplaceAll(projectName+"_"+environment+"_"+box[strings.LastIndex(box, "-")+1:], "-", "_")
}

// environmentStands reads what an environment has in the cloud and what
// prevents its removal.
func (c *connections) environmentStands(ctx context.Context, read family.Access, projectName, environment string) (environmentStanding, error) {
	out := environmentStanding{Has: environmentHas{Tenants: []tenantHas{}, Others: []string{}}, Way: []inTheWay{}, Unseen: []string{}}
	boxes, err := c.GCP.Boxes(ctx, read)
	if err != nil {
		return out, err
	}
	var own, platform *cloud.Box
	var others []cloud.Box
	for i, b := range boxes {
		switch {
		case !b.Managed:
		case b.Labels[cloud.LabelProject] == platformProject:
			platform = &boxes[i]
		case b.Labels[cloud.LabelProject] != projectName:
		case b.Labels[cloud.LabelEnvironment] != environment:
			others = append(others, b)
			out.Has.Others = append(out.Has.Others, b.Labels[cloud.LabelEnvironment])
		case own != nil:
			return out, &family.Error{Kind: family.Refused, Detail: "there is more than one box of " + environment + " in the cloud; nothing was removed"}
		default:
			own = &boxes[i]
		}
	}
	slices.Sort(out.Has.Others)
	if own != nil {
		out.Has.Box, out.Link = own.ID, own.Link
		if err := c.inBox(ctx, read, projectName, environment, own.ID, &out); err != nil {
			return out, err
		}
		for _, b := range others {
			there, err := c.GCP.Resources(ctx, read, b.ID)
			if err != nil {
				return out, err
			}
			name := b.Labels[cloud.LabelEnvironment]
			for _, n := range there.NotRead {
				if n.Kind != gcp.TurnedOff && n.Kind != gcp.SomeRegions && slices.Contains([]string{"Cloud Run services", "Cloud Run jobs"}, n.What) {
					return out, &family.Error{Kind: family.Unavailable, Detail: "in " + name + ", " + n.What + " could not be read (" + n.Why + "), and whether it runs what is kept in " + environment + " is not known"}
				}
			}
			// A promoted version runs from the registry it came from
			// (docs/facts.md).
			if slices.ContainsFunc(there.Resources, func(r cloud.Resource) bool {
				image, _ := r.Fields["version"].(string)
				return strings.Contains(image, "/"+own.ID+"/")
			}) {
				out.Way = append(out.Way, inTheWay{What: "Environment " + name, Why: "It runs versions kept in the box of " + environment, Environment: name})
			}
		}
		if platform != nil {
			if err := c.inShared(ctx, read, platform.ID, databaseName(projectName, environment, own.ID), &out); err != nil {
				return out, err
			}
		}
	}
	if !c.Door.Configured() {
		return out, nil
	}
	return out, c.atDoor(ctx, projectName, environment, &out)
}

// inShared reads what an environment has in the shared instance. While
// the instance is stopped the vendor does not say: a program that knows a
// database tells that there is one.
func (c *connections) inShared(ctx context.Context, read family.Access, platform, name string, out *environmentStanding) error {
	unknown := func(why string) error {
		return &family.Error{Kind: family.Unavailable, Detail: "what is in the shared instance could not be read (" + why + "), and whether there is a database to copy is not known"}
	}
	reading, err := c.GCP.Resources(ctx, read, platform)
	if err != nil {
		return err
	}
	for _, n := range reading.NotRead {
		if n.What == "Cloud SQL instances" && n.Kind != gcp.TurnedOff {
			return unknown(n.Why)
		}
	}
	for _, r := range reading.Resources {
		if r.Kind != cloud.DatabaseInstance || !r.Managed || r.Name != instanceName() {
			continue
		}
		if r.Fields["on"] != true {
			out.off = true
			if out.Has.Uses {
				out.Has.Database, out.Has.Stopped = name, true
			}
			return nil
		}
		databases, known := r.Fields["databases"].([]string)
		users, _ := r.Fields["databaseUsers"].([]string)
		if !known {
			return unknown("it is on and does not answer; if it was just turned on, it does in some minutes")
		}
		if slices.Contains(databases, name) {
			out.Has.Database, out.Has.Uses = name, true
		}
		if slices.ContainsFunc(users, func(u string) bool { return strings.HasSuffix(u, "@"+out.Has.Box+".iam") }) {
			out.Has.Uses = true
		}
	}
	return nil
}

// inBox reads what is in the box of an environment.
func (c *connections) inBox(ctx context.Context, read family.Access, projectName, environment, box string, out *environmentStanding) error {
	reading, err := c.GCP.Resources(ctx, read, box)
	if err != nil {
		return err
	}
	used := map[string]bool{}
	for _, r := range reading.Resources {
		used[r.Region] = true
	}
	for _, n := range reading.NotRead {
		switch {
		case n.Kind == gcp.TurnedOff || n.Kind == gcp.NotAsked:
		case n.Kind == gcp.SomeRegions && !slices.ContainsFunc(strings.Split(n.Why, ", "), func(region string) bool { return used[region] }):
			out.Unseen = append(out.Unseen, n.What+" in "+n.Why)
		default:
			return &family.Error{Kind: family.Unavailable, Detail: "in " + environment + ", " + n.What + " could not be read (" + n.Why + "), and what is there is not known"}
		}
	}
	for _, r := range reading.Resources {
		if r.Kind == cloud.PrivateNetwork && r.Name == "default" && !r.Managed {
			out.Network = true
			continue
		}
		what := r.VendorKind
		if what == "" {
			what = r.Kind
		}
		if !r.Managed || r.Labels[cloud.LabelProject] != projectName || r.Labels[cloud.LabelEnvironment] != environment {
			out.Way = append(out.Way, inTheWay{What: what + " " + r.Name + ", in the box of " + environment,
				Why: "The console did not make it, so it does not remove it", Link: r.Link})
			continue
		}
		switch r.Kind {
		case cloud.Service, cloud.StaticSite:
			out.Has.Services++
		case cloud.Job:
			out.Has.Jobs++
		case cloud.DatabaseInstance:
			out.Way = append(out.Way, inTheWay{What: "Database instance " + r.Name, Why: "The console does not remove an instance of its own yet: it copies what is in it first",
				Do: "Nothing for now: it comes with a later version of the console"})
		}
		if variables, _ := r.Fields["variables"].([]string); slices.Contains(variables, "DATABASE_USER") {
			out.Has.Uses = true
		}
	}
	return nil
}

// atDoor reads the addresses and the guest lists of an environment and of
// its tenants.
func (c *connections) atDoor(ctx context.Context, projectName, environment string, out *environmentStanding) error {
	name := door.Name(projectName, environment)
	domain, err := c.Door.Domain(ctx)
	if err != nil {
		return err
	}
	doors, err := c.Door.Doors(ctx)
	if err != nil {
		return err
	}
	lists, err := c.Door.Signed(ctx, name)
	if err != nil {
		return err
	}
	tenants := map[string]*tenantHas{}
	of := func(tenant string) *tenantHas {
		if tenants[tenant] == nil {
			tenants[tenant] = &tenantHas{Name: tenant}
		}
		return tenants[tenant]
	}
	main := projectName + "-" + environment + "." + domain
	for _, d := range doors {
		if d.Name != name {
			continue
		}
		tenant, is := strings.CutSuffix(d.Address, "-"+main)
		switch {
		case d.Address == main:
			out.Has.Stands = true
		case d.Own && out.Has.Domain == "":
			out.Has.Domain = d.Address
		case d.Address == projectName+"."+domain:
			out.Has.Alias = true
		case is && shortName.MatchString(tenant):
			of(tenant).Stands = true
		default:
			out.Way = append(out.Way, inTheWay{What: "Address " + d.Address, Why: "It was given to the door of " + environment + " at Cloudflare, and not by the console",
				Do: "Take it off the Worker " + name + " at Cloudflare"})
		}
	}
	for list := range lists {
		on, err := c.Door.GuestsOf(ctx, list)
		if err != nil {
			return err
		}
		at := main
		if list == name {
			out.Has.List, out.Has.Guests = true, len(on.Guests)
			if out.Has.Domain != "" {
				at = out.Has.Domain
			}
		} else {
			tenant := of(strings.TrimPrefix(list, name+"-"))
			tenant.List, tenant.Guests = true, len(on.Guests)
			at = tenant.Name + "-" + main
		}
		if on.Others > 0 {
			out.Way = append(out.Way, inTheWay{What: "Guest list of " + at, Why: "Something else lets people in there, made at Cloudflare and not by the console",
				Do: "Take it away at Cloudflare"})
		}
	}
	for _, t := range tenants {
		out.Has.Tenants = append(out.Has.Tenants, *t)
	}
	slices.SortFunc(out.Has.Tenants, func(a, b tenantHas) int { return strings.Compare(a.Name, b.Name) })
	return nil
}

// EnvironmentLeftPath answers what an environment has in the cloud and what
// prevents its removal, for the page that removes it.
const EnvironmentLeftPath = "/api/removals/environment"

func (c *connections) environmentLeft(w http.ResponseWriter, r *http.Request) {
	access, err := c.gcp.use(w, r)
	if err != nil {
		c.gcp.refuse(w, r, err)
		return
	}
	project, environment := r.URL.Query().Get("project"), r.URL.Query().Get("environment")
	if !shortName.MatchString(project) || !shortName.MatchString(environment) || project == platformProject {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not valid", "detail": "not the short names of a project and of an environment"})
		return
	}
	standing, err := c.environmentStands(r.Context(), access, project, environment)
	if err != nil {
		refuseLeft(w, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		environmentStanding
		ReadAt time.Time `json:"readAt"`
	}{standing, c.Now().UTC()})
}

// count writes how many there are of something, in the singular and plural.
func count(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}

// addressLeaves is the line of an address and its guest list.
func addressLeaves(at, tenant string, stands, list bool, guests int, back string) task.Line {
	on := "nobody on it"
	if guests > 0 {
		on = count(guests, "guest", "guests")
	}
	of := ""
	if tenant != "" {
		of = ", of the tenant " + tenant
	}
	line := task.Line{Where: "Cloudflare", Back: back}
	switch {
	case stands && list:
		line.What = "Address " + at + of + ", and its guest list (" + on + ")"
	case stands:
		line.What = "Address " + at + of
	default:
		line.What = "The guest list of " + at + of + " (" + on + "). The address no longer answers"
	}
	return line
}

func (c *connections) removeEnvironmentTask() task.Kind {
	needs := []task.Need{readsGitHub, {Vendor: "gcp"}, {Vendor: "gcp", Write: true}}
	return task.Kind{Needs: needs, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in struct {
			environmentInput
			Has environmentHas `json:"has"`
		}
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("a removal takes the repository, the project, the environment and what was shown of it in the cloud")
		}
		if err := in.wrong(); err != nil {
			return task.Plan{}, err
		}
		has := in.Has
		not := errors.New("not what an environment has in the cloud")
		if has.none() || has.Services < 0 || has.Jobs < 0 || has.Guests < 0 {
			return task.Plan{}, not
		}
		if end, is := strings.CutPrefix(has.Box, environmentBox(in.Project, in.Environment, "")); has.Box != "" && (!is || !boxSuffix.MatchString(end)) {
			return task.Plan{}, not
		}
		if (has.Database != "" && (has.Box == "" || !has.Uses || has.Database != databaseName(in.Project, in.Environment, has.Box))) ||
			(has.Stopped && has.Database == "") || (has.Uses && has.Box == "") {
			return task.Plan{}, not
		}
		if has.Domain != "" && !launchDomain(has.Domain) {
			return task.Plan{}, not
		}
		for _, t := range has.Tenants {
			if !shortName.MatchString(t.Name) || t.Guests < 0 {
				return task.Plan{}, not
			}
		}
		for _, o := range has.Others {
			if !shortName.MatchString(o) {
				return task.Plan{}, not
			}
		}
		full, short, doorName := in.Owner+"/"+in.Name, in.Project+"-"+in.Environment, door.Name(in.Project, in.Environment)
		labels := map[string]string{cloud.LabelManaged: "true", cloud.LabelProject: in.Project, cloud.LabelEnvironment: in.Environment}
		no := func(why string) error {
			return &family.Error{Kind: family.Refused, Detail: why + "; nothing was removed"}
		}

		plan := task.Plan{Name: "Remove " + in.Environment, Project: in.Project, Environment: in.Environment, Cost: "No cost"}
		if c.Door.Configured() {
			plan.Also = []task.Need{{Vendor: "cloudflare", Write: true}}
		}
		switch {
		case has.Domain != "":
			plan.Before = append(plan.Before, addressLeaves(has.Domain, "", true, has.List, has.Guests,
				"No. Made again with a new launch. The other records of the domain stay as they are"))
		case has.Stands || has.List:
			line := addressLeaves(short+", under the console's domain", "", has.Stands, has.List, has.Guests, "No. Made again with a new environment, with nobody on the list")
			plan.Before = append(plan.Before, line)
		}
		if has.Alias {
			line := task.Line{What: "Address " + in.Project + ", the clean alias, which opens " + in.Environment, Where: "Cloudflare",
				Back: "No. Made again when another environment is marked for it"}
			if has.Domain != "" {
				line.What = "Address " + in.Project + ", the clean alias, which sends the visitor to " + has.Domain
			}
			plan.Before = append(plan.Before, line)
		}
		for _, t := range has.Tenants {
			plan.Before = append(plan.Before, addressLeaves(t.Name+"-"+short, t.Name, t.Stands, t.List, t.Guests, "No"))
		}
		until := c.Now().UTC().AddDate(0, 0, keptDays).Format("2 January 2006")
		copied := c.Now().UTC().AddDate(0, 0, platformKeepDays).Format("2 January 2006")
		if has.Database != "" {
			plan.Before = append(plan.Before, task.Line{What: "Database " + has.Database + " and its users", Where: "Google Cloud", Back: "From the last copy, until " + copied})
		}
		if has.Stopped {
			plan.Cost = "About " + dollars(priceInstanceHour)
			plan.CostNote = "The shared instance is stopped, and the last copy needs it on: about " + dollars(priceInstanceHour) + ". It is stopped again when the task ends. " +
				"If the task stops in the middle, the instance stops by itself at 10:00 PM, São Paulo time"
		}
		if has.Box != "" {
			inside := count(has.Services, "service", "services") + " and " + count(has.Jobs, "job", "jobs")
			plan.Before = append(plan.Before, task.Line{What: "Box " + has.Box + ", with everything in it: " + inside, Where: "Google Cloud",
				Back: "Until " + until + ", at Google. Files may go sooner"})
			if len(has.Others) == 0 {
				plan.Before = append(plan.Before, task.Line{What: "The folder " + in.Project + ", if nothing else is in it", Where: "Google Cloud", Back: "Until " + until + ", at Google"})
			}
		}
		plan.Stays = append(plan.Stays, task.Line{What: "The code, in " + full, Where: "GitHub", Until: "Always"})
		if has.Database != "" {
			plan.Stays = append(plan.Stays, task.Line{What: "The last copy of the database, made at the start of this task", Where: "Google Cloud", Until: copied})
		}
		for _, o := range has.Others {
			plan.Stays = append(plan.Stays, task.Line{What: o + ", as it is", Where: "Google Cloud"})
		}

		atDoor := func(name string, do func(ctx context.Context) error) {
			plan.Steps = append(plan.Steps, task.StepDef{Name: name, Vendor: "cloudflare", Do: func(ctx context.Context, _ *task.Run) (task.Result, error) {
				return task.Result{}, do(ctx)
			}})
		}
		detach := func(at string) {
			atDoor("Take the address "+at+" off the door", func(ctx context.Context) error {
				if at == has.Domain {
					return c.Door.Detach(ctx, doorName, at)
				}
				domain, err := c.Door.Domain(ctx)
				if err != nil {
					return err
				}
				return c.Door.Detach(ctx, doorName, at+"."+domain)
			})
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
				if got == nil {
					return task.Result{}, no("there is no project file in " + full)
				}
				said := asInFile(got.Content, in.Environment)
				switch {
				case len(project.Check(got.Content)) > 0:
					return task.Result{}, no("the project file is not valid")
				case said.Name != in.Project:
					return task.Result{}, no(full + " is not the repository of the project " + in.Project)
				case said.There:
					return task.Result{}, no(in.Environment + " is still in the project file: it leaves the file first, and the cloud after")
				}
				return task.Result{}, nil
			}},
			c.cloudStep("Read again what "+in.Environment+" has in the cloud", waitShort,
				func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
					now, err := c.environmentStands(ctx, read, in.Project, in.Environment)
					if err != nil {
						return false, nil, err
					}
					// A box is let into the shared network only for a database: it
					// says so even when the instance is stopped. Reading it takes the
					// access to write.
					if now.Has.Box != "" {
						platform, err := c.platformBox(ctx, read)
						if err != nil {
							return false, nil, err
						}
						if platform != nil {
							attached, err := g.IsAttached(ctx, write, platform.ID, now.Has.Box)
							if err != nil {
								return false, nil, err
							}
							if attached && now.off && now.Has.Database == "" {
								return false, nil, no(in.Environment + " is on the shared network, so it may have a database, and the shared instance is stopped and does not say. " +
									"Turn it on on the Shared platform screen, then open the page again")
							}
							run.SetNote("platform", platform.ID)
						}
					}
					if len(now.Way) > 0 {
						w := now.Way[0]
						return false, nil, no("in the way: " + w.What + ". " + w.Why)
					}
					if !now.Has.equal(has) {
						return false, nil, no("what " + in.Environment + " has in the cloud is no longer the same as it was shown; open the page again")
					}
					if has.Box != "" {
						place, err := g.Above(ctx, write, has.Box)
						if err != nil {
							return false, nil, err
						}
						run.SetNote("folder", place.Parent)
						run.SetNote("number", place.Number)
					}
					return true, nil, nil
				}),
		}
		// The copy comes before anything is touched: when it fails, nothing was
		// (decision 75).
		if has.Stopped {
			plan.Steps = append(plan.Steps, c.turnFor("Turn the shared instance on, for the copy", true))
		}
		if has.Database != "" {
			plan.Steps = append(plan.Steps, c.copyStep(has.Database))
		}
		// The addresses stop answering before the lists that close them go.
		for _, t := range has.Tenants {
			if t.Stands {
				detach(t.Name + "-" + short)
			}
		}
		if has.Alias {
			detach(in.Project)
		}
		if has.Stands {
			detach(short)
		}
		if has.Domain != "" {
			detach(has.Domain)
		}
		for _, t := range has.Tenants {
			if t.List {
				atDoor("Sign out the guests of "+t.Name+" and erase its guest list", func(ctx context.Context) error {
					return c.Door.RemoveTenantList(ctx, doorName, t.Name)
				})
			}
		}
		if has.List {
			atDoor("Sign out the guests of "+in.Environment+" and erase its guest list", func(ctx context.Context) error { return c.Door.RemoveList(ctx, doorName) })
		}
		if c.Door.Configured() {
			// Also when no address was left: a removal that stopped before this
			// leaves a door that nothing shows.
			atDoor("Erase the door "+doorName, func(ctx context.Context) error { return c.Door.RemoveDoor(ctx, doorName) })
		}
		plan.Steps = append(plan.Steps, c.leaveShared(in.Project, in.Environment, has)...)
		if has.Box != "" {
			plan.Steps = append(plan.Steps,
				c.cloudStep("Mark the box "+has.Box+" for removal", waitShort,
					func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
						ready, err := g.RemoveBox(ctx, write, has.Box, labels)
						ready, err = patient(run, "the removal of the box", ready, err)
						return ready, nil, err
					}),
				c.cloudStep("Remove the folder "+in.Project+", if nothing is left in it", waitShort,
					func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
						kept, err := g.RemoveFolder(ctx, write, run.Note("folder"), in.Project)
						if err != nil || !kept {
							return err == nil, nil, err
						}
						why := "something else is in it"
						if len(has.Others) > 0 {
							why = "it has the other environments of " + in.Project
						}
						return true, []task.Item{{Name: "It stays: " + why, Kind: "folder"}}, nil
					}))
		}
		plan.Steps = append(plan.Steps, c.cloudStep("Read back that nothing is left", waitShort,
			func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
				// The list of the boxes is behind what was done (docs/facts.md):
				// while it still has the box, nothing inside answers any more.
				boxes, err := c.GCP.Boxes(ctx, read)
				if err != nil {
					return false, nil, err
				}
				gone := has.Box == "" || !slices.ContainsFunc(boxes, func(b cloud.Box) bool { return b.ID == has.Box })
				if gone {
					left, err := c.environmentStands(ctx, read, in.Project, in.Environment)
					if err != nil {
						return false, nil, err
					}
					gone = left.Has.none()
				}
				ready, err := patient(run, "the reading of what was removed", gone, nil)
				return ready, nil, err
			}))
		return plan, nil
	}}
}
