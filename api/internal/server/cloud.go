package server

import (
	"context"
	"net/http"
	"sort"
	"sync"
	"time"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/family"
)

// CloudPath reads everything the cloud connection sees, grouped by
// project, environment and component. Below it, /boxes lists the boxes and
// /boxes/{box}/resources reads one.
const CloudPath = "/api/cloud"

// How many boxes are read at the same time.
const boxesTogether = 4

// cloudReader is the reading part of the cloud family (docs/families.md).
type cloudReader interface {
	Boxes(ctx context.Context, access family.Access) ([]cloud.Box, error)
	Resources(ctx context.Context, access family.Access, box string) (cloud.Reading, error)
}

func (c *connections) reader(w http.ResponseWriter, r *http.Request) (cloudReader, family.Access, bool) {
	access, err := c.gcp.use(w, r)
	if err != nil {
		c.gcp.refuse(w, r, err)
		return nil, access, false
	}
	return c.GCP, access, true
}

func (c *connections) boxes(w http.ResponseWriter, r *http.Request) {
	reader, access, ok := c.reader(w, r)
	if !ok {
		return
	}
	list, err := reader.Boxes(r.Context(), access)
	if err != nil {
		c.gcp.refuse(w, r, err)
		return
	}
	if list == nil {
		list = []cloud.Box{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"boxes": list, "readAt": c.Now().UTC()})
}

func (c *connections) resources(w http.ResponseWriter, r *http.Request) {
	reader, access, ok := c.reader(w, r)
	if !ok {
		return
	}
	reading, err := reader.Resources(r.Context(), access, r.PathValue("box"))
	if err != nil {
		c.gcp.refuse(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, reading)
}

// component is what one component has in an environment.
type component struct {
	Name      string           `json:"name"`
	Resources []cloud.Resource `json:"resources"`
}

// environment is one box of a project and what was read in it.
type environment struct {
	Name string    `json:"name"`
	Box  cloud.Box `json:"box"`
	// Components holds the managed resources that belong to one component.
	Components []component `json:"components"`
	// Shared holds the managed resources of the environment as a whole.
	Shared []cloud.Resource `json:"shared"`
	// Tenants holds the managed resources dedicated to one tenant, apart
	// from the system: the status of a tenant never mixes with the status
	// of the system (decision 46).
	Tenants []component `json:"tenants"`
	// NotManaged holds what is in the box without the mark of the console:
	// shown, never touched.
	NotManaged []cloud.Resource `json:"notManaged"`
	Regions    []string         `json:"regions"`
	NotRead    []cloud.NotRead  `json:"notRead"`
}

type projectGroup struct {
	Name         string        `json:"name"`
	Environments []environment `json:"environments"`
}

// looseBox is a box that is not an environment of a project: one without
// the mark of the console, or one with the mark and without the labels
// that say whose it is.
type looseBox struct {
	Box       cloud.Box        `json:"box"`
	Resources []cloud.Resource `json:"resources"`
	Regions   []string         `json:"regions"`
	NotRead   []cloud.NotRead  `json:"notRead"`
}

type cloudAnswer struct {
	Projects []projectGroup `json:"projects"`
	// Mislabelled holds boxes that carry the mark of the console and do
	// not say which project and environment they are.
	Mislabelled []looseBox `json:"mislabelled"`
	NotManaged  []looseBox `json:"notManaged"`
	ReadAt      time.Time  `json:"readAt"`
}

// cloud reads every box and groups what it finds by the labels.
func (c *connections) cloud(w http.ResponseWriter, r *http.Request) {
	reader, access, ok := c.reader(w, r)
	if !ok {
		return
	}
	boxes, err := reader.Boxes(r.Context(), access)
	if err != nil {
		c.gcp.refuse(w, r, err)
		return
	}
	readings := make([]cloud.Reading, len(boxes))
	var (
		wait  sync.WaitGroup
		slots = make(chan struct{}, boxesTogether)
	)
	for i := range boxes {
		wait.Add(1)
		go func(i int) {
			defer wait.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			reading, err := reader.Resources(r.Context(), access, boxes[i].ID)
			if err != nil {
				// A box that cannot be read is shown as such, beside the others.
				reading = cloud.Reading{NotRead: []cloud.NotRead{{What: "everything in this box", Kind: string(family.KindOf(err)), Why: err.Error()}}}
			}
			readings[i] = reading
		}(i)
	}
	wait.Wait()
	writeJSON(w, http.StatusOK, group(boxes, readings, c.Now().UTC()))
}

func group(boxes []cloud.Box, readings []cloud.Reading, at time.Time) cloudAnswer {
	answer := cloudAnswer{Projects: []projectGroup{}, Mislabelled: []looseBox{}, NotManaged: []looseBox{}, ReadAt: at}
	projects := map[string]*projectGroup{}
	for i, box := range boxes {
		reading := readings[i]
		if reading.Resources == nil {
			reading.Resources = []cloud.Resource{}
		}
		if reading.Regions == nil {
			reading.Regions = []string{}
		}
		if reading.NotRead == nil {
			reading.NotRead = []cloud.NotRead{}
		}
		loose := looseBox{Box: box, Resources: reading.Resources, Regions: reading.Regions, NotRead: reading.NotRead}
		project, name := box.Labels[cloud.LabelProject], box.Labels[cloud.LabelEnvironment]
		switch {
		case !box.Managed:
			answer.NotManaged = append(answer.NotManaged, loose)
			continue
		case project == "" || (name == "" && project != "shared"):
			answer.Mislabelled = append(answer.Mislabelled, loose)
			continue
		}
		env := environment{Name: name, Box: box, Components: []component{}, Shared: []cloud.Resource{}, Tenants: []component{},
			NotManaged: []cloud.Resource{}, Regions: reading.Regions, NotRead: reading.NotRead}
		byName, byTenant := map[string]int{}, map[string]int{}
		for _, res := range reading.Resources {
			switch part := res.Labels[cloud.LabelComponent]; {
			case !res.Managed:
				env.NotManaged = append(env.NotManaged, res)
			case res.Labels[cloud.LabelTenant] != "":
				tenant := res.Labels[cloud.LabelTenant]
				at, ok := byTenant[tenant]
				if !ok {
					at = len(env.Tenants)
					byTenant[tenant] = at
					env.Tenants = append(env.Tenants, component{Name: tenant})
				}
				env.Tenants[at].Resources = append(env.Tenants[at].Resources, res)
			case part == "":
				env.Shared = append(env.Shared, res)
			default:
				at, ok := byName[part]
				if !ok {
					at = len(env.Components)
					byName[part] = at
					env.Components = append(env.Components, component{Name: part})
				}
				env.Components[at].Resources = append(env.Components[at].Resources, res)
			}
		}
		sort.Slice(env.Components, func(a, b int) bool { return env.Components[a].Name < env.Components[b].Name })
		sort.Slice(env.Tenants, func(a, b int) bool { return env.Tenants[a].Name < env.Tenants[b].Name })
		g, ok := projects[project]
		if !ok {
			g = &projectGroup{Name: project}
			projects[project] = g
		}
		g.Environments = append(g.Environments, env)
	}
	for _, g := range projects {
		sort.Slice(g.Environments, func(a, b int) bool { return g.Environments[a].Name < g.Environments[b].Name })
		answer.Projects = append(answer.Projects, *g)
	}
	sort.Slice(answer.Projects, func(a, b int) bool { return answer.Projects[a].Name < answer.Projects[b].Name })
	return answer
}
