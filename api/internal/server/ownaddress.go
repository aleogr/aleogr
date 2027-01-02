package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/dns"
	"github.com/aleogr/aleogr/api/internal/door"
	doorcf "github.com/aleogr/aleogr/api/internal/door/cloudflare"
	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/project"
	"github.com/aleogr/aleogr/api/internal/task"
)

// ownAddressKind makes the address of an environment on the project's own
// domain: the fourth part of a launch (docs/layout.md, "Launching"). It is
// born closed, with nobody on its guest list, for the operator to see it
// there before anyone. The records of the domain made outside the console,
// e-mail above all, are read before and after and have to be equal.
const ownAddressKind = "make own address"

type ownAddressInput struct {
	environmentInput
	Domain string `json:"domain"`
	// Door says how each service or site is reached at the domain, as it was
	// shown: the task compares it with the project file.
	Door map[string]string `json:"door"`
}

func (in ownAddressInput) wrong() error {
	if err := in.environmentInput.wrong(); err != nil {
		return err
	}
	mains := 0
	for component, how := range in.Door {
		if !shortName.MatchString(component) || (how != "main" && how != "path") {
			return errors.New("the address leads only to services and static sites, as \"main\" or as \"path\"")
		}
		if how == "main" {
			mains++
		}
	}
	switch {
	case !launchDomain(in.Domain):
		return errors.New("not the domain of a project: the console's own is not one")
	case len(in.Door) == 0 || len(in.Door) > initializeServices || mains > 1:
		return errors.New("the address leads to at least one service, and to one alone as \"main\"")
	}
	return nil
}

// otherRecords tells the records of a domain apart: what answers at the
// domain itself, which is what a door changes there, and a mark of all the
// others. The mark says whether two readings are equal and nothing of what
// is in them.
func otherRecords(domain string, records []dns.Record) (answers bool, count int, mark string) {
	var lines []string
	for _, r := range records {
		if isAddress(r.Type) && strings.EqualFold(strings.TrimSuffix(r.Name, "."), domain) {
			answers = true
			continue
		}
		var more struct {
			Priority any `json:"priority"`
		}
		_ = json.Unmarshal(r.Properties, &more)
		line, _ := json.Marshal([]any{r.ID, r.Type, r.Name, r.Content, r.TTL, r.Proxied, more.Priority})
		lines = append(lines, string(line))
	}
	slices.Sort(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return answers, len(lines), hex.EncodeToString(sum[:])
}

func (c *connections) recordsOf(ctx context.Context, domain string) ([]dns.Record, error) {
	if c.cloudflare == nil || !c.cloudflare.reader.Configured() {
		return nil, &family.Error{Kind: family.NotConnected, Detail: "the connection with Cloudflare is not configured"}
	}
	return c.cloudflare.reader.RecordsOf(ctx, domain)
}

// readAgain is the step that compares the project file with what was shown
// of the address. also compares what else the task showed of it.
func (in ownAddressInput) readAgain(c *connections, no func(string) error, also func(file []byte, said inFile) error) task.StepDef {
	return task.StepDef{Name: "Read the project file again", Vendor: "github", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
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
			return task.Result{}, no("there is no project file in " + in.Owner + "/" + in.Name)
		}
		if len(project.Check(got.Content)) > 0 {
			return task.Result{}, no("the project file is not valid")
		}
		said := asInFile(got.Content, in.Environment)
		switch {
		case said.Name != in.Project:
			return task.Result{}, no(in.Owner + "/" + in.Name + " is not the repository of the project " + in.Project)
		case !said.There:
			return task.Result{}, no("the project file has no environment " + in.Environment)
		case said.Domain != in.Domain:
			return task.Result{}, no("the project file changed since this was shown: the domain of " + in.Environment + " is no longer the same")
		case !maps.Equal(said.Reached, in.Door):
			return task.Result{}, no("the project file changed since this was shown: the address no longer leads to the same services and static sites")
		}
		if also != nil {
			if err := also(got.Content, said); err != nil {
				return task.Result{}, err
			}
		}
		run.SetNote("region", said.Region)
		return task.Result{}, nil
	}}
}

// find is the step that finds the box of the environment, and notes it.
func (in environmentInput) find(c *connections, no func(string) error) task.StepDef {
	return c.cloudStep("Find "+in.Environment+" in the cloud", waitShort,
		func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
			boxes, err := c.GCP.Boxes(ctx, read)
			if err != nil {
				return false, nil, err
			}
			var found []string
			for _, b := range boxes {
				if b.Managed && b.Labels[cloud.LabelProject] == in.Project && b.Labels[cloud.LabelEnvironment] == in.Environment {
					found = append(found, b.ID)
				}
			}
			if len(found) != 1 {
				return false, nil, no("there are " + strconv.Itoa(len(found)) + " boxes of " + in.Environment + " in the cloud, and this is done where there is one")
			}
			run.SetNote("box", found[0])
			return true, nil, nil
		})
}

// recordsBefore is the step that reads the records of the domain before
// anything changes there. What already answers at the domain has to be this
// door.
func (in ownAddressInput) recordsBefore(c *connections, no func(string) error) task.StepDef {
	return task.StepDef{Name: "Read the other records of " + in.Domain + ", before", Vendor: "cloudflare", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
		records, err := c.recordsOf(ctx, in.Domain)
		if err != nil {
			return task.Result{}, err
		}
		answers, count, mark := otherRecords(in.Domain, records)
		if answers {
			doors, err := c.Door.Doors(ctx)
			if err != nil {
				return task.Result{}, err
			}
			if !slices.ContainsFunc(doors, func(d doorcf.Standing) bool {
				return d.Name == door.Name(in.Project, in.Environment) && d.Address == in.Domain
			}) {
				return task.Result{}, no("something already answers at " + in.Domain + ", and it was not made by the console for " + in.Environment +
					": the console does not take its place. Take that record off at Cloudflare first, if nothing uses it")
			}
		}
		run.SetNote("records", strconv.Itoa(count))
		run.SetNote("records mark", mark)
		return task.Result{}, nil
	}}
}

// recordsAgain is the step that reads them after, equal. now says how the
// address is then.
func (in ownAddressInput) recordsAgain(c *connections, now string) task.StepDef {
	return task.StepDef{Name: "Read the other records of " + in.Domain + " again: equal to before", Vendor: "cloudflare", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
		records, err := c.recordsOf(ctx, in.Domain)
		if err != nil {
			return task.Result{}, err
		}
		if _, count, mark := otherRecords(in.Domain, records); mark != run.Note("records mark") {
			return task.Result{}, errors.New("the other records of " + in.Domain + " are not the same as before: " + run.Note("records") + " then and " + strconv.Itoa(count) +
				" now. The console changed none of them; look at them at Cloudflare. " + now)
		}
		return task.Result{Made: []task.Item{{Name: in.Environment, Kind: "environment", Link: "/console/projects/" + in.Project + "/" + in.Environment}}}, nil
	}}
}

func (c *connections) ownAddressTask() task.Kind {
	needs := []task.Need{readsGitHub, {Vendor: "gcp"}, {Vendor: "gcp", Write: true}, {Vendor: "cloudflare", Write: true}}
	return task.Kind{Needs: needs, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in ownAddressInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("an address takes the repository, the project, the environment, the domain and where it leads")
		}
		if err := in.wrong(); err != nil {
			return task.Plan{}, err
		}
		doorName := door.Name(in.Project, in.Environment)
		labels := map[string]string{cloud.LabelManaged: "true", cloud.LabelProject: in.Project, cloud.LabelEnvironment: in.Environment}
		at := doorway{c: c, project: in.Project, environment: in.Environment, own: in.Domain, mark: cloud.Mark(labels),
			box:    func(run *task.Run) string { return run.Note("box") },
			region: func(run *task.Run) string { return run.Note("region") }}
		no := func(why string) error {
			return &family.Error{Kind: family.Refused, Detail: why + "; nothing was created"}
		}
		to := []string{}
		for _, l := range leads(in.Door) {
			to = append(to, l.Path+" to "+in.Project+"-"+l.Service)
		}

		plan := task.Plan{Name: "Make the address", Project: in.Project, Environment: in.Environment, Cost: "No cost",
			CostNote: "The address, its certificate, its guest list and its door are within what Cloudflare gives for free. No program is created"}
		plan.Before = []task.Line{
			{What: "Address " + in.Domain + ": closed, with a guest list born with nobody on it. Nobody opens it until you put someone there", Where: "Cloudflare"},
			{What: "Door " + doorName + ": receives who the guest list lets in and leads " + strings.Join(to, ", "), Where: "Cloudflare"},
			{What: "Trust in the guest list: lets in only who signed in at this address. No key is stored anywhere", Where: "Google Cloud"},
			{What: "Account " + doorAccount + ": what the door acts as. It may only call the services of this environment", Where: "Google Cloud"},
		}

		// The box is found while the task runs: what it takes is made then.
		call := func(run *task.Run) task.StepDef {
			return building{c: c, project: in.Project, environment: in.Environment, box: run.Note("box"), region: run.Note("region"), labels: labels, mark: at.mark}.caller(at, in.Door)
		}
		caller := building{c: c}.caller(at, in.Door)
		caller.Do = func(ctx context.Context, run *task.Run) (task.Result, error) { return call(run).Do(ctx, run) }

		plan.Steps = []task.StepDef{
			in.readAgain(c, no, nil),
			in.find(c, no),
			in.recordsBefore(c, no),
			{Name: "Close the address " + in.Domain + ": only who is on its guest list opens it", Vendor: "cloudflare", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
				if _, err := at.close(ctx); err != nil {
					return task.Result{}, err
				}
				return task.Result{Made: []task.Item{{Name: in.Domain, Kind: "guest list"}}}, nil
			}},
			at.letIn("Let in who the guest list lets in, and nobody else"),
			caller,
			at.open("Open the door "+doorName+" at the address", func(*task.Run) map[string]string { return in.Door }),
			{Name: "Read the address back, closed", Vendor: "cloudflare", Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
				doors, err := c.Door.Doors(ctx)
				if err != nil {
					return task.Result{}, err
				}
				if !slices.ContainsFunc(doors, func(d doorcf.Standing) bool { return d.Name == doorName && d.Address == in.Domain && d.Closed }) {
					return task.Result{}, errors.New("read back, " + in.Domain + " does not show at the door, closed")
				}
				return task.Result{}, nil
			}},
			in.recordsAgain(c, "The address is made and is closed"),
		}
		return plan, nil
	}}
}
