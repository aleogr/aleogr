package server

import (
	"context"
	"net/http"
	"sort"
	"time"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/family"
)

// CostsPath answers what each environment and the shared platform spent.
const CostsPath = CloudPath + "/costs"

// The vendor counts late and promises nothing (docs/facts.md); the screen
// says so beside every amount.
const costsDelay = "The vendor counts costs about a day late, sometimes more. The amounts are what it had counted up to the time said here. A month is counted as the vendor's own report counts it, by the time of the usage in the vendor's time zone; the invoice may differ."

// costReader is the declared ability of the cloud family to read costs.
type costReader interface {
	CanReadCosts() bool
	// The zone in which the vendor's own report turns the month.
	CostsZone() *time.Location
	Costs(ctx context.Context, access family.Access, from, to time.Time) (cloud.Costs, error)
}

// money is an amount in one currency, in millionths.
type money struct {
	Currency string `json:"currency"`
	Gross    int64  `json:"gross"`
	Credits  int64  `json:"credits"`
	Net      int64  `json:"net"`
}

// purse adds amounts up, each currency apart.
type purse map[string]*money

func (p purse) add(c cloud.Cost) {
	m := p[c.Currency]
	if m == nil {
		m = &money{Currency: c.Currency}
		p[c.Currency] = m
	}
	m.Gross, m.Credits, m.Net = m.Gross+c.Gross, m.Credits+c.Credits, m.Net+c.Net
}

func (p purse) list() []money {
	all := make([]money, 0, len(p))
	for _, m := range p {
		all = append(all, *m)
	}
	sort.Slice(all, func(a, b int) bool { return all[a].Currency < all[b].Currency })
	return all
}

// boxCost is what one box spent.
type boxCost struct {
	Box   string  `json:"box"` // the vendor's identifier; empty: not tied to a box
	Name  string  `json:"name,omitempty"`
	Link  string  `json:"link,omitempty"`
	Costs []money `json:"costs"`
}

type environmentCost struct {
	Name string `json:"name"`
	boxCost
}

type projectCost struct {
	Name         string            `json:"name"`
	Environments []environmentCost `json:"environments"`
	Total        []money           `json:"total"`
}

type costsAnswer struct {
	// Able is false when the vendor's representative cannot read costs;
	// Why then says what is missing, and nothing else comes.
	Able bool   `json:"able"`
	Why  string `json:"why,omitempty"`

	From *time.Time `json:"from,omitempty"`
	To   *time.Time `json:"to,omitempty"` // not included
	// The time zone in which the month starts and ends: the vendor's.
	Zone         string     `json:"zone,omitempty"`
	CountedUntil *time.Time `json:"countedUntil,omitempty"`
	// LastCounted: up to when the vendor has counted, in any month. A
	// month that ends after it is not whole yet.
	LastCounted *time.Time `json:"lastCounted,omitempty"`
	Delay       string     `json:"delay,omitempty"`

	Projects []projectCost `json:"projects,omitzero"`
	// Platform is the shared platform: a cost of its own, not split among
	// the projects (decision 48).
	Platform []boxCost `json:"platform,omitzero"`
	// Mislabelled: boxes with the mark of the console that do not say
	// which project and environment they are.
	Mislabelled []boxCost `json:"mislabelled,omitzero"`
	NotManaged  []boxCost `json:"notManaged,omitzero"`
	// Other: costs of boxes the account does not see any more, and costs
	// not tied to a box.
	Other []boxCost `json:"other,omitzero"`
	Total []money   `json:"total,omitzero"`

	ReadAt time.Time `json:"readAt"`
}

// costs reads what was spent in a month (the current one, or ?month=YYYY-MM)
// and groups it as the cloud is grouped.
func (c *connections) costs(w http.ResponseWriter, r *http.Request) {
	now := c.Now().UTC()
	reader, ok := any(c.GCP).(costReader)
	if c.GCP == nil || !ok || !reader.CanReadCosts() {
		writeJSON(w, http.StatusOK, costsAnswer{ReadAt: now,
			Why: "The billing export is not turned on at the vendor, or the console was not told where it is. Without it there is no cost to read."})
		return
	}
	// A month starts and ends when the vendor's own report says it does,
	// so that the screen and that report show the same amounts.
	zone := reader.CostsZone()
	there := now.In(zone)
	from := time.Date(there.Year(), there.Month(), 1, 0, 0, 0, 0, zone)
	if asked := r.URL.Query().Get("month"); asked != "" {
		month, err := time.ParseInLocation("2006-01", asked, zone)
		if err != nil || month.After(from) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad month", "detail": "month is written as 2026-01 and is not in the future"})
			return
		}
		from = month
	}
	to := from.AddDate(0, 1, 0)

	boxes, access, ok := c.reader(w, r)
	if !ok {
		return
	}
	list, err := boxes.Boxes(r.Context(), access)
	if err != nil {
		c.gcp.refuse(w, r, err)
		return
	}
	spent, err := reader.Costs(r.Context(), access, from, to)
	if err != nil {
		c.gcp.refuse(w, r, err)
		return
	}
	answer := groupCosts(list, spent, now)
	answer.Zone = zone.String()
	writeJSON(w, http.StatusOK, answer)
}

func groupCosts(boxes []cloud.Box, spent cloud.Costs, at time.Time) costsAnswer {
	answer := costsAnswer{Able: true, From: &spent.From, To: &spent.To, Delay: costsDelay, ReadAt: at,
		Projects: []projectCost{}, Platform: []boxCost{}, Mislabelled: []boxCost{}, NotManaged: []boxCost{}, Other: []boxCost{}}
	if !spent.CountedUntil.IsZero() {
		answer.CountedUntil = &spent.CountedUntil
	}
	if !spent.LastCounted.IsZero() {
		answer.LastCounted = &spent.LastCounted
	}
	total, byBox := purse{}, map[string]purse{}
	for _, item := range spent.Items {
		if byBox[item.Box] == nil {
			byBox[item.Box] = purse{}
		}
		byBox[item.Box].add(item)
		total.add(item)
	}
	answer.Total = total.list()

	projects, totals := map[string]*projectCost{}, map[string]purse{}
	for _, box := range boxes {
		p, seen := byBox[box.ID]
		delete(byBox, box.ID)
		line := boxCost{Box: box.ID, Name: box.Name, Link: box.Link, Costs: p.list()}
		project, name := box.Labels[cloud.LabelProject], box.Labels[cloud.LabelEnvironment]
		switch {
		case !box.Managed:
			// A box made outside is listed only when it spent something.
			if seen {
				answer.NotManaged = append(answer.NotManaged, line)
			}
		case project == "shared":
			answer.Platform = append(answer.Platform, line)
		case project == "" || name == "":
			answer.Mislabelled = append(answer.Mislabelled, line)
		default:
			g := projects[project]
			if g == nil {
				g = &projectCost{Name: project}
				projects[project], totals[project] = g, purse{}
			}
			g.Environments = append(g.Environments, environmentCost{Name: name, boxCost: line})
			for _, m := range line.Costs {
				totals[project].add(cloud.Cost{Currency: m.Currency, Gross: m.Gross, Credits: m.Credits, Net: m.Net})
			}
		}
	}
	for name, g := range projects {
		sort.Slice(g.Environments, func(a, b int) bool { return g.Environments[a].Name < g.Environments[b].Name })
		g.Total = totals[name].list()
		answer.Projects = append(answer.Projects, *g)
	}
	sort.Slice(answer.Projects, func(a, b int) bool { return answer.Projects[a].Name < answer.Projects[b].Name })
	// What is left belongs to no box the account sees.
	for id, p := range byBox {
		answer.Other = append(answer.Other, boxCost{Box: id, Costs: p.list()})
	}
	sort.Slice(answer.Other, func(a, b int) bool { return answer.Other[a].Box < answer.Other[b].Box })
	return answer
}
