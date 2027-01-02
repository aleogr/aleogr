package server

import (
	"context"

	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/door"
	doorcf "github.com/aleogr/aleogr/api/internal/door/cloudflare"
	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/task"
)

// doorway is the door of a closed environment and the addresses at it: its
// own, and one for each of the tenants a task cares for (docs/families.md,
// "Door family"). What a guest list signs its tokens for and where the
// guests sign in are read again by each step that uses them: they are kept
// nowhere.
type doorway struct {
	c                    *connections
	project, environment string
	tenants              []string
	// own is the domain of the project, where the address is that domain
	// itself. Empty: the address is under the console's.
	own         string
	mark        string
	box, region func(*task.Run) string
}

func (d doorway) name() string  { return door.Name(d.project, d.environment) }
func (d doorway) short() string { return d.project + "-" + d.environment }

// address is where the environment answers.
func (d doorway) address(ctx context.Context) (string, error) {
	if d.own != "" {
		return d.own, nil
	}
	domain, err := d.c.Door.Domain(ctx)
	if err != nil {
		return "", err
	}
	return d.short() + "." + domain, nil
}

// close closes the address of the environment, and answers it.
func (d doorway) close(ctx context.Context) (string, error) {
	address, err := d.address(ctx)
	if err != nil {
		return "", err
	}
	_, err = d.c.Door.EnsureList(ctx, d.name(), address)
	return address, err
}

// closeTenant closes the address of one tenant.
func (d doorway) closeTenant(tenant string) task.StepDef {
	at := tenant + "-" + d.short()
	return task.StepDef{Name: "Close the address " + at + ": only its guests and the ones of " + d.environment + " open it", Vendor: "cloudflare",
		Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
			domain, err := d.c.Door.Domain(ctx)
			if err != nil {
				return task.Result{}, err
			}
			if _, err := d.c.Door.EnsureTenantList(ctx, d.name(), tenant, at+"."+domain); err != nil {
				return task.Result{}, err
			}
			return task.Result{Made: []task.Item{{Name: at + "." + domain, Kind: "guest list"}}}, nil
		}}
}

// trust is what the closed services let in: who signed in at the address of
// the environment or at the one of a tenant cared for here. The other lists
// the console made for this environment are known, and stay.
func (d doorway) trust(ctx context.Context, run *task.Run) (gcp.Trust, error) {
	if _, err := d.close(ctx); err != nil {
		return gcp.Trust{}, err
	}
	team, err := d.c.Door.Team(ctx)
	if err != nil {
		return gcp.Trust{}, err
	}
	signed, err := d.c.Door.Signed(ctx, d.name())
	if err != nil {
		return gcp.Trust{}, err
	}
	out := gcp.Trust{Box: d.box(run), Pool: doorPool, Provider: doorProvider, Issuer: "https://" + team, Mark: d.mark,
		Title: "The guest list of the address", Mapping: map[string]string{"google.subject": "assertion.sub"}}
	names := []string{d.name()}
	for _, tenant := range d.tenants {
		names = append(names, door.TenantList(d.project, d.environment, tenant))
	}
	for _, name := range names {
		if signed[name] == "" {
			return gcp.Trust{}, &family.Error{Kind: family.Unavailable, Detail: "the vendor does not show the guest list " + name + " yet; continue in a moment"}
		}
		out.Audiences = append(out.Audiences, signed[name])
	}
	for _, audience := range signed {
		out.Known = append(out.Known, audience)
	}
	return out, nil
}

// letIn is the step that makes the trust, or adds to it the guest lists it
// lacks.
func (d doorway) letIn(name string) task.StepDef {
	return d.c.cloudStep(name, waitShort,
		func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
			lets, err := d.trust(ctx, run)
			if err != nil {
				return false, nil, err
			}
			_, ready, err := g.EnsureTrust(ctx, write, lets)
			ready, err = patient(run, "the trust in the guest list", ready, err)
			return ready, []task.Item{{Name: doorPool, Kind: "trust"}}, err
		})
}

// open is the step that puts the door at the addresses. The places it leads
// to are written once, for the environment: a tenant's address points there.
func (d doorway) open(name string, reach func(*task.Run) map[string]string) task.StepDef {
	return under("cloudflare", d.c.cloudStep(name, waitShort,
		func(ctx context.Context, run *task.Run, g *gcp.GCP, read, write family.Access) (bool, []task.Item, error) {
			lets, err := d.trust(ctx, run)
			if err != nil {
				return false, nil, err
			}
			pool, ready, err := g.EnsureTrust(ctx, write, lets)
			if err != nil || !ready {
				return false, nil, err
			}
			box := d.box(run)
			var routes []door.Route
			for _, l := range leads(reach(run)) {
				origin, err := g.ServiceAddress(ctx, write, box, d.region(run), d.project+"-"+l.Service)
				if family.KindOf(err) == family.NotFound {
					return false, nil, &family.Error{Kind: family.NotFound, Detail: "the project file leads the address to " + l.Service +
						", which is not in the cloud; use \"Initialize again\" on the environment: it creates what is missing"}
				}
				if err != nil {
					return false, nil, err
				}
				routes = append(routes, door.Route{Path: l.Path, Origin: origin})
			}
			address, err := d.address(ctx)
			if err != nil {
				return false, nil, err
			}
			made := []task.Item{{Name: d.name(), Kind: "door"}, {Name: address, Kind: "address"}}
			var also []string
			for _, tenant := range d.tenants {
				also = append(also, tenant+"-"+address)
				made = append(made, task.Item{Name: tenant + "-" + address, Kind: "address"})
			}
			err = d.c.Door.EnsureDoor(ctx, doorcf.Door{Name: d.name(), Routes: door.Routes{address: routes}, Same: address, Also: also,
				Provider: "//iam.googleapis.com/" + pool + "/providers/" + doorProvider,
				Account:  doorAccount + "@" + box + ".iam.gserviceaccount.com"})
			return err == nil, made, err
		}))
}

// tenantAddressLine says, before a task starts, that a tenant gets its
// address.
func tenantAddressLine(tenant, short, environment string) task.Line {
	return task.Line{What: "Address " + tenant + "-" + short + ", of the tenant " + tenant + ", under the console's domain: closed, with a guest list of its own, " +
		"born with nobody on it. The guests of " + environment + " open it too, as every address of " + environment, Where: "Cloudflare"}
}
