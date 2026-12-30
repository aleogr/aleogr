// Package door is the family of what stands in front of an address
// (docs/families.md, "Door family"): it sends each visit to the right
// service and, when the address is closed, lets only the guests through
// (decisions 56 and 65).
package door

import (
	_ "embed"
	"sort"
)

// Worker is the program of a door, uploaded as it is. The same file is
// tested in edge/.
//
//go:embed worker/door.js
var Worker []byte

// WorkerFile is the name the program is uploaded under.
const WorkerFile = "door.js"

// Route is one place a door leads to: the visits of a hostname whose path
// starts with Path go to Origin, the address the cloud gave a service.
type Route struct {
	Path   string `json:"path"`
	Origin string `json:"origin"`
}

// Routes is where a door leads, by hostname.
type Routes map[string][]Route

// Sorted returns the routes in a fixed order, so that the same door is
// always written the same way.
func (r Routes) Sorted() Routes {
	out := Routes{}
	for host, routes := range r {
		routes = append([]Route(nil), routes...)
		sort.Slice(routes, func(i, j int) bool { return routes[i].Path < routes[j].Path })
		out[host] = routes
	}
	return out
}

// Name is the name of the door of an environment, and of its guest list
// (docs/naming.md).
func Name(project, environment string) string {
	return "aleogr-" + environment + "-" + project
}

// TenantList is the name of the guest list of a tenant, at its own address
// of the door of its environment (docs/naming.md).
func TenantList(project, environment, tenant string) string {
	return Name(project, environment) + "-" + tenant
}
