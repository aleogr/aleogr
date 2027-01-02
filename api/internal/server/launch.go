package server

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/repository"
	"github.com/aleogr/aleogr/api/internal/task"
)

// "Launch" (docs/layout.md, "Launching"): prd, open to anyone on the
// project's own domain, in five parts. This is the first: prd in the
// project file, by a pull request. Nothing is made in the cloud and nothing
// is charged by it, so what it will cost each month is shown here, before
// the first thing that costs.
const (
	launchKind   = "launch"
	launchedName = "prd"
	launchBranch = "aleogr/launch-prd"
	// consoleDomain holds only closed addresses (docs/naming.md): no project
	// is launched under it.
	consoleDomain = "aleogr.dev"
	// mostInstances is the highest ceiling a service takes (the schema of
	// the project file says the same).
	mostInstances = 3

	// What a service costs beyond the free amounts, in us-central1, in
	// millionths of a US dollar, read on 2027-01-02 (docs/facts.md). A
	// service of the console has one processor and half a GiB of memory.
	priceCPUSecond     = 24
	priceMemoryHalfGiB = 1.25
	secondsInMonth     = 30 * 24 * 60 * 60
	priceBusyMonth     = int64((priceCPUSecond + priceMemoryHalfGiB) * secondsInMonth)
	servicePricesRead  = "Jan 2, 2027"
)

var domainName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

// launchDomain tells whether a project may be launched on a domain: any but
// the console's own.
func launchDomain(domain string) bool {
	return domainName.MatchString(domain) && len(domain) <= 253 && domain != consoleDomain && !strings.HasSuffix(domain, "."+consoleDomain)
}

type launchInput struct {
	Owner   string `json:"owner"`
	Name    string `json:"name"`
	Project string `json:"project"`
	Region  string `json:"region"`
	// From names the environment prd receives its versions from.
	From   string `json:"from"`
	Domain string `json:"domain"`
	// Instances is how many each service may have at most (decision 77).
	Instances int `json:"instances"`
	// Services and Database are what the screen showed the cost of: the
	// task compares them with the project file.
	Services []string `json:"services"`
	Database bool     `json:"database"`
}

func atMost(instances int) string {
	if instances == 1 {
		return "1 instance at most"
	}
	return strconv.Itoa(instances) + " instances at most"
}

// launchCosts is what prd costs each month: a line for each thing, expected
// and at worst, and the total.
func launchCosts(in launchInput) []task.Line {
	most := atMost(in.Instances)
	about := func(millionths int64) string { return "About US$" + strconv.FormatInt((millionths+500000)/1000000, 10) }
	var lines []task.Line
	var expected, worst int64
	for _, s := range in.Services {
		busy := priceBusyMonth * int64(in.Instances)
		lines = append(lines, task.Line{What: "Service " + s + ": sleeps with no visits, " + most,
			Cost: "US$0.00, within the free amounts", Worst: about(busy) + ", busy day and night all month"})
		worst += busy
	}
	if in.Database {
		own := int64(priceInstanceHour)*hoursInMonth + priceDiskMonth
		lines = append(lines, task.Line{What: "Database: an instance of its own, always on",
			Cost: "About " + dollars(own) + ", disk of " + strconv.Itoa(platformDiskGB) + " GB included", Worst: "The same"})
		expected += own
		worst += own
	}
	total := dollars(expected)
	if expected > 0 {
		total = "About " + total
	}
	return append(lines,
		task.Line{What: "Domain, certificate and door", Cost: "US$0.00", Worst: "US$0.00: past 100,000 visits a day, all projects together, the door shows an error"},
		task.Line{What: "Total", Cost: total, Worst: about(worst) + ", plus US$0.19 for each GiB sent and US$0.40 for each million visits past the first 2 million"})
}

// asShown tells whether the project file still has the services and the
// database whose cost was shown.
func (in launchInput) asShown(file []byte) error {
	var has struct {
		Components []struct {
			Name string `json:"name"`
			Kind string `json:"kind"`
		} `json:"components"`
	}
	if json.Unmarshal(file, &has) != nil {
		return errors.New("the project file cannot be read")
	}
	var services []string
	for _, c := range has.Components {
		// A static site is a service too (decision 57).
		if c.Kind == "service" || c.Kind == "static" {
			services = append(services, c.Name)
		}
	}
	shown := slices.Clone(in.Services)
	slices.Sort(services)
	slices.Sort(shown)
	if !slices.Equal(services, shown) || hasDatabase(file) != in.Database {
		return errors.New("the project file changed since this was shown: what it has is not what was shown, and its cost may be another. Nothing was written; start again from the screen of the project")
	}
	return nil
}

func (c *connections) launchTask() task.Kind {
	return task.Kind{Needs: proposalNeeds, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in launchInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("a launch takes the repository, the project, the domain, the region, where the versions come from and how many instances")
		}
		switch {
		case !accountName.MatchString(in.Owner) || !repositoryName.MatchString(in.Name) || in.Name == "." || in.Name == "..":
			return task.Plan{}, errors.New("not a repository at GitHub")
		case !shortName.MatchString(in.Project):
			return task.Plan{}, errors.New("not the short name of a project")
		case in.Region != platformRegion:
			return task.Plan{}, errors.New("the console knows only the prices of " + platformRegion + ", and nothing is launched without its cost shown")
		case in.From == launchedName:
			return task.Plan{}, errors.New("an environment does not receive versions from itself")
		case !shortName.MatchString(in.From):
			return task.Plan{}, errors.New("not the name of the environment the versions come from")
		case !domainName.MatchString(in.Domain) || len(in.Domain) > 253:
			return task.Plan{}, errors.New("not a domain")
		case !launchDomain(in.Domain):
			return task.Plan{}, errors.New("nothing is open to anyone under the console's domain: a project is launched on its own")
		case in.Instances < 1 || in.Instances > mostInstances:
			return task.Plan{}, errors.New("each service has from 1 to 3 instances at most")
		case len(in.Services) == 0:
			return task.Plan{}, errors.New("the project has no service to open: only jobs")
		}
		for _, s := range in.Services {
			if !shortName.MatchString(s) {
				return task.Plan{}, errors.New("not the name of a service")
			}
		}
		most := "each service with " + atMost(in.Instances)
		said := "on " + in.Domain + ", in " + in.Region + "; it receives a version only when you promote one from " + in.From + ", and each asks for a yes of its own; " + most
		if in.Database {
			said += "; with a database instance of its own, born empty"
		}
		return c.proposal(proposed{
			Owner: in.Owner, Name: in.Name, Project: in.Project, Environment: launchedName,
			Branch: launchBranch,
			Task:   "Launch: prd in the project file",
			Title:  "Launch: add the environment prd",
			Writes: "Write the environment prd in the project file (" + repository.ProjectFilePath + "): " + said,
			After:  "the next parts of the launch do that, after the merge, and nobody outside sees it before the last one",
			Text: "The console proposes the first part of the launch of this project: the environment `prd`, written in `" + repository.ProjectFilePath + "`, " + said + ".\n\n" +
				"Nothing is made in the cloud by this and nothing is charged. Once it is merged, \"Launch\", on the screen of the project, shows the next parts; `prd` is open to anyone only after the last one.",
			Monthly:     launchCosts(in),
			MonthlyNote: "Prices of the vendor's list for " + platformRegion + ", read on " + servicePricesRead + ". The bill comes in the currency of who pays",
			Check: func(ctx context.Context, _ *task.Run) error {
				zones, err := c.otherDomains(ctx)
				if err != nil {
					return err
				}
				for _, z := range zones {
					if z.Name == in.Domain {
						if !z.Active {
							return &family.Error{Kind: family.Refused, Detail: in.Domain + " is not active at Cloudflare yet: it does not answer for it"}
						}
						return nil
					}
				}
				return &family.Error{Kind: family.Refused, Detail: "the access of the console at Cloudflare does not reach " + in.Domain}
			},
			Change: func(file []byte) ([]byte, error) {
				if err := in.asShown(file); err != nil {
					return nil, err
				}
				var database any
				if in.Database {
					database = map[string]string{"instance": "own"}
				}
				return putEnvironment(file, environmentEntry{Name: launchedName, Region: in.Region, Versions: promotedFrom{"promoted", in.From, true},
					Database: database, Access: "open", Instances: in.Instances,
					Address: struct {
						Kind   string            `json:"kind"`
						Domain string            `json:"domain"`
						DNS    map[string]string `json:"dns"`
					}{"own", in.Domain, map[string]string{"provider": "cloudflare"}}, Tenants: []any{}})
			},
		}), nil
	}}
}
