package gcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/family"
)

// What creates and changes (docs/families.md, "Cloud family, writing").
//
// Every function here is safe to repeat. Each one looks first: what is
// there with the mark of the console is left as it is, what is there
// without it stops the call (made outside), and what is missing is asked
// for. The vendor takes its time, so each answers whether the thing is
// ready: when it is not, the same call is made again later.

const (
	hostBilling     = "cloudbilling.googleapis.com"
	hostServices    = "serviceusage.googleapis.com"
	hostCompute     = "compute.googleapis.com"
	hostNetworking  = "servicenetworking.googleapis.com"
	hostIAM         = "iam.googleapis.com"
	hostBudgets     = "billingbudgets.googleapis.com"
	hostCredentials = "iamcredentials.googleapis.com"
	hostTokens      = "sts.googleapis.com"
	peeringService  = "services/servicenetworking.googleapis.com"
	stopRole        = "aleogrSharedStop"
	stopScope       = scopePrefix + "sqlservice.admin"
	// What a schedule that starts a job signs its call for (docs/facts.md).
	startScope       = scopePrefix + "cloud-platform"
	sharePermission  = "compute.organizations.enableXpnHost"
	folderPermission = "resourcemanager.folders.create"
	// Placeholder is the vendor's own sample image: what a service runs
	// until the project publishes its first version (docs/facts.md).
	Placeholder = "us-docker.pkg.dev/cloudrun/container/hello"
	// PlaceholderJob is the vendor's sample for a job: it writes a few
	// lines and ends.
	PlaceholderJob = "us-docker.pkg.dev/cloudrun/container/job"
)

// Place is where a box sits at the vendor and who pays for it.
type Place struct {
	Parent       string // "organizations/1" or "folders/2"
	Organization string // "organizations/1"; empty when the box has none above it
	Payer        string // "billingAccounts/…"; empty when nobody pays
	Number       string // the vendor's number of the box
}

func madeOutside(what string) *family.Error {
	return &family.Error{Kind: family.MadeOutside, Detail: what + " already exists and does not carry the mark of the console"}
}

func missing(err error) bool { return family.KindOf(err) == family.NotFound }

// Above reads where a box sits: what is right above it, the organization
// at the top, and the vendor's number of the box.
func (g *GCP) Above(ctx context.Context, access family.Access, box string) (Place, error) {
	var p struct {
		Name   string `json:"name"`
		Parent string `json:"parent"`
	}
	if _, err := g.get(ctx, access.Token, g.at(hostProjects)+"/v3/projects/"+url.PathEscape(box), &p); err != nil {
		return Place{}, err
	}
	place := Place{Parent: p.Parent, Number: strings.TrimPrefix(p.Name, "projects/")}
	above := p.Parent
	for n := 0; n < 12 && strings.HasPrefix(above, "folders/"); n++ {
		var f struct {
			Parent string `json:"parent"`
		}
		if _, err := g.get(ctx, access.Token, g.at(hostProjects)+"/v3/"+above, &f); err != nil {
			return Place{}, err
		}
		above = f.Parent
	}
	if strings.HasPrefix(above, "organizations/") {
		place.Organization = above
	}
	return place, nil
}

// Place reads where a box sits and who pays for it.
func (g *GCP) Place(ctx context.Context, access family.Access, box string) (Place, error) {
	place, err := g.Above(ctx, access, box)
	if err != nil {
		return Place{}, err
	}
	var b struct {
		Account string `json:"billingAccountName"`
		Enabled bool   `json:"billingEnabled"`
	}
	if _, err := g.get(ctx, access.Token, g.at(hostBilling)+"/v1/projects/"+url.PathEscape(box)+"/billingInfo", &b); err != nil {
		return Place{}, err
	}
	if b.Enabled {
		place.Payer = b.Account
	}
	return place, nil
}

// MayShare tells whether the access may share a network between boxes of
// the organization. The owner of an organization may not by default
// (docs/facts.md): the role is given by hand.
func (g *GCP) MayShare(ctx context.Context, access family.Access, organization string) (bool, error) {
	return g.may(ctx, access, organization, sharePermission)
}

// MayMakeFolders tells whether the access may create a folder right under
// the organization. Its owner may not by default either (docs/facts.md).
func (g *GCP) MayMakeFolders(ctx context.Context, access family.Access, organization string) (bool, error) {
	return g.may(ctx, access, organization, folderPermission)
}

func (g *GCP) may(ctx context.Context, access family.Access, organization, permission string) (bool, error) {
	var answer struct {
		Permissions []string `json:"permissions"`
	}
	_, err := g.call(ctx, access.Token, http.MethodPost, g.at(hostProjects)+"/v3/"+organization+":testIamPermissions",
		map[string]any{"permissions": []string{permission}}, &answer)
	if err != nil {
		return false, err
	}
	for _, p := range answer.Permissions {
		if p == permission {
			return true, nil
		}
	}
	return false, nil
}

// Folder finds the folder of a project (decision 63) right under parent:
// "folders/2", or nothing when there is none. The vendor keeps neither
// labels nor a description on a folder: it is known by its name, where it
// sits and the boxes inside it. One that holds a box the console did not
// make for that project was made outside.
func (g *GCP) Folder(ctx context.Context, access family.Access, parent, project string) (string, error) {
	folders, _, err := g.list(ctx, access.Token, g.at(hostProjects)+"/v3/folders", "folders", "parent", parent)
	if err != nil {
		return "", err
	}
	for _, raw := range folders {
		var f struct {
			Name    string `json:"name"`
			Display string `json:"displayName"`
			State   string `json:"state"`
		}
		if json.Unmarshal(raw, &f) != nil || f.Display != project || f.State != "ACTIVE" {
			continue
		}
		boxes, _, err := g.list(ctx, access.Token, g.at(hostProjects)+"/v3/projects", "projects", "parent", f.Name)
		if err != nil {
			return "", err
		}
		for _, raw := range boxes {
			var b struct {
				ID     string            `json:"projectId"`
				State  string            `json:"state"`
				Labels map[string]string `json:"labels"`
			}
			if json.Unmarshal(raw, &b) == nil && b.State == "ACTIVE" && (!cloud.Managed(b.Labels) || b.Labels[cloud.LabelProject] != project) {
				return "", &family.Error{Kind: family.MadeOutside,
					Detail: "the folder " + project + " already exists and holds the box " + b.ID + ", which the console did not make for this project"}
			}
		}
		return f.Name, nil
	}
	return "", nil
}

// EnsureFolder creates the folder of a project right under parent and
// answers it once it is there. asked: this task already asked for it.
func (g *GCP) EnsureFolder(ctx context.Context, access family.Access, parent, project string, asked bool) (folder string, askedNow bool, err error) {
	if folder, err = g.Folder(ctx, access, parent, project); err != nil || folder != "" || asked {
		return folder, false, err
	}
	_, err = g.call(ctx, access.Token, http.MethodPost, g.at(hostProjects)+"/v3/folders",
		map[string]any{"parent": parent, "displayName": project}, nil)
	return "", err == nil, err
}

// NewBox is a box to create.
type NewBox struct {
	ID, Name string
	Parent   string // where it sits
	Payer    string // who pays
	Labels   map[string]string
}

// EnsureBox creates a box and ties it to who pays. It answers the
// vendor's number of the box once it is there. asked: this task already
// asked for it, and the vendor may still be making it. The answer says
// whether it was asked for now.
func (g *GCP) EnsureBox(ctx context.Context, access family.Access, b NewBox, asked bool) (number string, ready, askedNow bool, err error) {
	address := g.at(hostProjects) + "/v3/projects/" + url.PathEscape(b.ID)
	var p struct {
		Name   string            `json:"name"`
		State  string            `json:"state"`
		Labels map[string]string `json:"labels"`
	}
	_, err = g.get(ctx, access.Token, address, &p)
	// The vendor answers "refused" for a box that does not exist, too.
	if missing(err) || family.KindOf(err) == family.Refused {
		if asked {
			return "", false, false, nil
		}
		status, err := g.call(ctx, access.Token, http.MethodPost, g.at(hostProjects)+"/v3/projects",
			map[string]any{"projectId": b.ID, "displayName": b.Name, "parent": b.Parent, "labels": b.Labels}, nil)
		if status == http.StatusConflict {
			return "", false, false, &family.Error{Kind: family.MadeOutside,
				Detail: "the name " + b.ID + " is taken at the vendor by a box the access does not see"}
		}
		return "", false, err == nil, err
	}
	if err != nil {
		return "", false, false, err
	}
	switch {
	case !cloud.Managed(p.Labels) || p.Labels[cloud.LabelProject] != b.Labels[cloud.LabelProject]:
		return "", false, false, madeOutside("the box " + b.ID)
	case p.State != "ACTIVE":
		return "", false, false, &family.Error{Kind: family.Refused, Detail: "the box " + b.ID + " is " + p.State + " at the vendor"}
	}
	billing := g.at(hostBilling) + "/v1/projects/" + url.PathEscape(b.ID) + "/billingInfo"
	var paid struct {
		Account string `json:"billingAccountName"`
		Enabled bool   `json:"billingEnabled"`
	}
	if _, err := g.get(ctx, access.Token, billing, &paid); err != nil {
		return "", false, false, err
	}
	if !paid.Enabled || paid.Account != b.Payer {
		if _, err := g.call(ctx, access.Token, http.MethodPut, billing, map[string]any{"billingAccountName": b.Payer}, nil); err != nil {
			return "", false, false, err
		}
	}
	return strings.TrimPrefix(p.Name, "projects/"), true, false, nil
}

// EnsureServices switches on, in a box, the services of the vendor a task
// is about to use.
func (g *GCP) EnsureServices(ctx context.Context, access family.Access, box string, services []string) (bool, error) {
	base := g.at(hostServices) + "/v1/projects/" + url.PathEscape(box) + "/services"
	var off []string
	for _, name := range services {
		var s struct {
			State string `json:"state"`
		}
		if _, err := g.get(ctx, access.Token, base+"/"+name, &s); err != nil {
			return false, err
		}
		if s.State != "ENABLED" {
			off = append(off, name)
		}
	}
	if len(off) == 0 {
		return true, nil
	}
	_, err := g.call(ctx, access.Token, http.MethodPost, base+":batchEnable", map[string]any{"serviceIds": off}, nil)
	return false, err
}

// Network is a private network with one place where programs plug in.
type Network struct {
	Box, Name string
	Region    string
	Range     string // of the place where programs plug in, as "10.8.0.0/24"
	Mark      string // goes in the description: the vendor keeps no labels here
}

func (g *GCP) compute(box string) string {
	return g.at(hostCompute) + "/compute/v1/projects/" + url.PathEscape(box)
}

// described reads the description of something at address. It answers
// whether it is there.
func (g *GCP) described(ctx context.Context, token, address, mark, what string) (bool, error) {
	var d struct {
		Description string `json:"description"`
	}
	if _, err := g.get(ctx, token, address, &d); err != nil {
		if missing(err) {
			return false, nil
		}
		return false, err
	}
	if !strings.HasPrefix(d.Description, mark) {
		return false, madeOutside(what)
	}
	return true, nil
}

// EnsureNetwork creates the network and its place in one region.
func (g *GCP) EnsureNetwork(ctx context.Context, access family.Access, n Network) (bool, error) {
	network := g.compute(n.Box) + "/global/networks/" + url.PathEscape(n.Name)
	there, err := g.described(ctx, access.Token, network, n.Mark, "the network "+n.Name)
	if err != nil {
		return false, err
	}
	if !there {
		_, err := g.call(ctx, access.Token, http.MethodPost, g.compute(n.Box)+"/global/networks", map[string]any{
			"name": n.Name, "description": n.Mark, "autoCreateSubnetworks": false,
			"routingConfig": map[string]any{"routingMode": "REGIONAL"}}, nil)
		return false, waiting(err)
	}
	subnet := g.compute(n.Box) + "/regions/" + url.PathEscape(n.Region) + "/subnetworks/" + url.PathEscape(n.Name)
	there, err = g.described(ctx, access.Token, subnet, n.Mark, "the subnet "+n.Name)
	if err != nil || there {
		return there, err
	}
	_, err = g.call(ctx, access.Token, http.MethodPost, g.compute(n.Box)+"/regions/"+url.PathEscape(n.Region)+"/subnetworks", map[string]any{
		"name": n.Name, "description": n.Mark, "ipCidrRange": n.Range, "privateIpGoogleAccess": true,
		"network": "projects/" + n.Box + "/global/networks/" + n.Name}, nil)
	return false, waiting(err)
}

// waiting turns the vendor's "not now, something is still being made" into
// no error: the call is simply made again later.
func waiting(err error) error {
	var said *family.Error
	if errors.As(err, &said) && (strings.Contains(said.Detail, "answered 409") ||
		strings.Contains(said.Detail, "is not ready") || strings.Contains(said.Detail, "operation is in progress")) {
		return nil
	}
	return err
}

// EnsureDatabaseReach sets a range of the network aside for the vendor's
// managed databases and connects the two, so that an instance may have a
// private address there.
func (g *GCP) EnsureDatabaseReach(ctx context.Context, access family.Access, n Network, number string) (bool, error) {
	name := n.Name + "-databases"
	there, err := g.described(ctx, access.Token, g.compute(n.Box)+"/global/addresses/"+url.PathEscape(name), n.Mark, "the range "+name)
	if err != nil {
		return false, err
	}
	if !there {
		_, err := g.call(ctx, access.Token, http.MethodPost, g.compute(n.Box)+"/global/addresses", map[string]any{
			"name": name, "description": n.Mark, "purpose": "VPC_PEERING", "addressType": "INTERNAL", "prefixLength": 24,
			"network": "projects/" + n.Box + "/global/networks/" + n.Name}, nil)
		return false, waiting(err)
	}
	network := "projects/" + number + "/global/networks/" + n.Name
	var list struct {
		Connections []struct {
			Network string   `json:"network"`
			Ranges  []string `json:"reservedPeeringRanges"`
		} `json:"connections"`
	}
	connections := g.at(hostNetworking) + "/v1/" + peeringService + "/connections"
	if _, err := g.get(ctx, access.Token, connections+"?network="+url.QueryEscape(network), &list); err != nil {
		return false, err
	}
	for _, c := range list.Connections {
		for _, r := range c.Ranges {
			if r == name {
				return true, nil
			}
		}
	}
	_, err = g.call(ctx, access.Token, http.MethodPost, connections,
		map[string]any{"network": network, "reservedPeeringRanges": []string{name}}, nil)
	return false, waiting(err)
}

// EnsureShared makes the networks of a box shareable with other boxes of
// the organization.
func (g *GCP) EnsureShared(ctx context.Context, access family.Access, box string) (bool, error) {
	var p struct {
		Status string `json:"xpnProjectStatus"`
	}
	if _, err := g.get(ctx, access.Token, g.compute(box), &p); err != nil {
		return false, err
	}
	if p.Status == "HOST" {
		return true, nil
	}
	_, err := g.call(ctx, access.Token, http.MethodPost, g.compute(box)+"/enableXpnHost", nil, nil)
	return false, waiting(err)
}

// Instance is a database instance with no public address.
type Instance struct {
	Box, Name string
	Region    string
	Engine    string // "POSTGRES_16"
	Size      string // "db-f1-micro"
	DiskGB    int
	Network   string // the private network it sits in
	Labels    map[string]string
}

func (g *GCP) instance(box, name string) string {
	return g.at(hostSQL) + "/v1/projects/" + url.PathEscape(box) + "/instances/" + url.PathEscape(name)
}

type instanceSaid struct {
	State     string `json:"state"`
	Addresses []struct {
		Address string `json:"ipAddress"`
		Type    string `json:"type"`
	} `json:"ipAddresses"`
	Settings struct {
		Policy string            `json:"activationPolicy"`
		Labels map[string]string `json:"userLabels"`
		Flags  []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		} `json:"databaseFlags"`
		IP struct {
			Public bool `json:"ipv4Enabled"`
		} `json:"ipConfiguration"`
	} `json:"settings"`
}

// EnsureInstance creates the instance. It is born on.
func (g *GCP) EnsureInstance(ctx context.Context, access family.Access, i Instance) (bool, error) {
	var said instanceSaid
	_, err := g.get(ctx, access.Token, g.instance(i.Box, i.Name), &said)
	if missing(err) {
		_, err := g.call(ctx, access.Token, http.MethodPost, g.at(hostSQL)+"/v1/projects/"+url.PathEscape(i.Box)+"/instances", map[string]any{
			"name": i.Name, "region": i.Region, "databaseVersion": i.Engine,
			"settings": map[string]any{
				"tier": i.Size, "edition": "ENTERPRISE", "availabilityType": "ZONAL", "activationPolicy": "ALWAYS",
				"dataDiskType": "PD_SSD", "dataDiskSizeGb": strconv.Itoa(i.DiskGB), "userLabels": i.Labels,
				"backupConfiguration": map[string]any{"enabled": true},
				// Programs sign in as themselves, with no password (decision 67).
				"databaseFlags": []map[string]string{{"name": signInFlag, "value": "on"}},
				"ipConfiguration": map[string]any{
					"ipv4Enabled": false, "sslMode": "ENCRYPTED_ONLY",
					"privateNetwork":   "projects/" + i.Box + "/global/networks/" + i.Network,
					"allocatedIpRange": i.Network + "-databases",
				},
			}}, nil)
		return false, waiting(err)
	}
	if err != nil {
		return false, err
	}
	switch {
	case !cloud.Managed(said.Settings.Labels):
		return false, madeOutside("the database instance " + i.Name)
	case said.Settings.IP.Public:
		return false, &family.Error{Kind: family.Refused, Detail: "the database instance " + i.Name + " has a public address; the console does not create it so"}
	case said.State == "FAILED" || said.State == "SUSPENDED":
		return false, &family.Error{Kind: family.Refused, Detail: "the vendor says the database instance " + i.Name + " is " + said.State}
	}
	return said.State == "RUNNABLE", nil
}

// signInFlag is the setting of an instance that lets a program sign in as
// the identity it runs as, with no password (decision 67).
const signInFlag = "cloudsql.iam_authentication"

// InstanceAddress reads the private address of an instance the console
// manages, whether its owner stopped it, and the state the vendor gives it.
// An instance that was just turned on is not stopped and not yet RUNNABLE:
// the vendor takes minutes to bring it up.
func (g *GCP) InstanceAddress(ctx context.Context, access family.Access, box, name string) (address string, stopped bool, state string, err error) {
	var said instanceSaid
	if _, err := g.get(ctx, access.Token, g.instance(box, name), &said); err != nil {
		return "", false, "", err
	}
	if !cloud.Managed(said.Settings.Labels) {
		return "", false, "", madeOutside("the database instance " + name)
	}
	for _, a := range said.Addresses {
		if a.Type == "PRIVATE" {
			address = a.Address
		}
	}
	return address, said.Settings.Policy == "NEVER", said.State, nil
}

// EnsureSignIn switches on, in an instance that is on, signing in by
// identity. The vendor may restart the instance for it: the answer says
// whether it is on again with the setting in place.
func (g *GCP) EnsureSignIn(ctx context.Context, access family.Access, box, name string) (bool, error) {
	var said instanceSaid
	if _, err := g.get(ctx, access.Token, g.instance(box, name), &said); err != nil {
		return false, err
	}
	if !cloud.Managed(said.Settings.Labels) {
		return false, madeOutside("the database instance " + name)
	}
	flags := []map[string]string{}
	for _, f := range said.Settings.Flags {
		if f.Name == signInFlag && f.Value == "on" {
			return said.State == "RUNNABLE", nil
		}
		if f.Name != signInFlag {
			// The vendor replaces the whole list: what is there is sent back.
			flags = append(flags, map[string]string{"name": f.Name, "value": f.Value})
		}
	}
	flags = append(flags, map[string]string{"name": signInFlag, "value": "on"})
	_, err := g.call(ctx, access.Token, http.MethodPatch, g.instance(box, name),
		map[string]any{"settings": map[string]any{"databaseFlags": flags}}, nil)
	return false, waiting(err)
}

// EnsureDatabase creates a database in an instance that is on. The vendor
// keeps no labels on a database: it is known by its name (docs/naming.md).
func (g *GCP) EnsureDatabase(ctx context.Context, access family.Access, box, instance, name string) (bool, error) {
	all := g.instance(box, instance) + "/databases"
	_, err := g.get(ctx, access.Token, all+"/"+url.PathEscape(name), nil)
	if err == nil {
		return true, nil
	}
	if !missing(err) {
		return false, err
	}
	_, err = g.call(ctx, access.Token, http.MethodPost, all, map[string]any{"name": name}, nil)
	return false, waiting(err)
}

// databaseUser is how the vendor writes, as a user of a database, the
// account a program runs as.
func databaseUser(account string) string { return strings.TrimSuffix(account, ".gserviceaccount.com") }

// EnsureDatabaseUser lets the account a program runs as sign in to the
// databases of an instance as itself, with no password: it may sign in to
// the instance, and it is a user there that may create what it needs.
func (g *GCP) EnsureDatabaseUser(ctx context.Context, access family.Access, box, instance, account string) (bool, error) {
	if err := g.grant(ctx, access.Token, http.MethodPost, g.at(hostProjects)+"/v3/projects/"+url.PathEscape(box),
		"roles/cloudsql.instanceUser", "serviceAccount:"+account); err != nil {
		return false, justMade(err)
	}
	var list struct {
		Items []struct {
			Name string `json:"name"`
			Type string `json:"type"`
		} `json:"items"`
	}
	all := g.instance(box, instance) + "/users"
	if _, err := g.get(ctx, access.Token, all, &list); err != nil {
		return false, err
	}
	user := databaseUser(account)
	for _, u := range list.Items {
		if u.Name == user {
			if u.Type != "CLOUD_IAM_SERVICE_ACCOUNT" {
				return false, madeOutside("the database user " + user)
			}
			return true, nil
		}
	}
	_, err := g.call(ctx, access.Token, http.MethodPost, all, map[string]any{
		"name": user, "type": "CLOUD_IAM_SERVICE_ACCOUNT", "databaseRoles": []string{"cloudsqlsuperuser"}}, nil)
	return false, justMade(err)
}

// Attached is a box that uses the network of another box.
type Attached struct {
	Host    string // the box that holds the network
	Network string // the network; its place in a region has the same name
	Region  string
	Box     string // the box that plugs in
	Number  string // its number at the vendor
}

func (a Attached) network() string { return "projects/" + a.Host + "/global/networks/" + a.Network }
func (a Attached) place() string {
	return "projects/" + a.Host + "/regions/" + a.Region + "/subnetworks/" + a.Network
}

// IsAttached tells whether a box uses the networks of the box that shares
// them.
func (g *GCP) IsAttached(ctx context.Context, access family.Access, host, box string) (bool, error) {
	var using struct {
		Resources []struct {
			ID string `json:"id"`
		} `json:"resources"`
	}
	if _, err := g.get(ctx, access.Token, g.compute(host)+"/getXpnResources", &using); err != nil {
		return false, err
	}
	for _, r := range using.Resources {
		if r.ID == box {
			return true, nil
		}
	}
	return false, nil
}

// EnsureAttached lets a box use the networks of the box that shares them,
// and lets the programs of that box plug into the place of the region.
func (g *GCP) EnsureAttached(ctx context.Context, access family.Access, a Attached) (bool, error) {
	there, err := g.IsAttached(ctx, access, a.Host, a.Box)
	if err != nil {
		return false, err
	}
	if !there {
		_, err := g.call(ctx, access.Token, http.MethodPost, g.compute(a.Host)+"/enableXpnResource",
			map[string]any{"xpnResource": map[string]string{"id": a.Box, "type": "PROJECT"}}, nil)
		return false, waiting(err)
	}
	// The vendor's own agent that runs the programs of the box is who
	// plugs them in (docs/facts.md).
	place := g.compute(a.Host) + "/regions/" + url.PathEscape(a.Region) + "/subnetworks/" + url.PathEscape(a.Network)
	agent := runs(a.Number)
	if err := g.grantAt(ctx, access.Token, http.MethodGet, place+"/getIamPolicy", place+"/setIamPolicy", "roles/compute.networkUser", agent); err != nil {
		return false, justMade(err)
	}
	return true, nil
}

// Plugged is a service or a job plugged into a network, told where its
// database is.
type Plugged struct {
	Box, Name string
	Region    string
	Job       bool
	To        Attached
	// Variables are set on the program; the others it has stay.
	Variables map[string]string
}

// EnsurePlugged changes a service or a job the console manages so that it
// reaches the private addresses of the network and knows where its
// database is. Its version and everything else stay as they are.
func (g *GCP) EnsurePlugged(ctx context.Context, access family.Access, p Plugged) (bool, error) {
	return g.replug(ctx, access, p, "plugged into the network", func(template, first map[string]any) bool {
		changed := false
		// Plugged in already: the same network and place.
		in := false
		if access, ok := template["vpcAccess"].(map[string]any); ok {
			faces, _ := access["networkInterfaces"].([]any)
			for _, f := range faces {
				face, _ := f.(map[string]any)
				in = in || (face["network"] == p.To.network() && face["subnetwork"] == p.To.place())
			}
		}
		if !in {
			template["vpcAccess"] = map[string]any{"egress": "PRIVATE_RANGES_ONLY",
				"networkInterfaces": []any{map[string]any{"network": p.To.network(), "subnetwork": p.To.place()}}}
			changed = true
		}
		env, _ := first["env"].([]any)
		names := make([]string, 0, len(p.Variables))
		for name := range p.Variables {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			set := false
			for _, e := range env {
				one, _ := e.(map[string]any)
				if one["name"] != name {
					continue
				}
				set = true
				if one["value"] != p.Variables[name] || one["valueSource"] != nil {
					delete(one, "valueSource")
					one["value"], changed = p.Variables[name], true
				}
			}
			if !set {
				env, changed = append(env, map[string]any{"name": name, "value": p.Variables[name]}), true
			}
		}
		first["env"] = env
		return changed
	})
}

// EnsureUnplugged takes back what EnsurePlugged gave: the program no longer
// reaches the network, and the named variables leave it.
func (g *GCP) EnsureUnplugged(ctx context.Context, access family.Access, p Plugged) (bool, error) {
	return g.replug(ctx, access, p, "without the network", func(template, first map[string]any) bool {
		_, changed := template["vpcAccess"]
		delete(template, "vpcAccess")
		stay := []any{}
		env, _ := first["env"].([]any)
		for _, e := range env {
			one, _ := e.(map[string]any)
			name, _ := one["name"].(string)
			if _, leaves := p.Variables[name]; leaves {
				changed = true
				continue
			}
			stay = append(stay, e)
		}
		first["env"] = stay
		return changed
	})
}

// replug reads a program, changes how it runs and writes it back, whole.
// change tells whether something had to change; when nothing has, the
// program is ready once the vendor says it came up.
func (g *GCP) replug(ctx context.Context, access family.Access, p Plugged, how string, change func(template, first map[string]any) bool) (bool, error) {
	kind := "services"
	if p.Job {
		kind = "jobs"
	}
	address := g.at(hostRun) + "/v2/projects/" + url.PathEscape(p.Box) + "/locations/" + url.PathEscape(p.Region) + "/" + kind + "/" + url.PathEscape(p.Name)
	var now map[string]any
	if _, err := g.get(ctx, access.Token, address, &now); err != nil {
		return false, err
	}
	labels := map[string]string{}
	if l, ok := now["labels"].(map[string]any); ok {
		for k, v := range l {
			labels[k], _ = v.(string)
		}
	}
	if !cloud.Managed(labels) {
		return false, madeOutside("the program " + p.Name)
	}
	if busy, _ := now["reconciling"].(bool); busy {
		return false, nil
	}
	template, _ := now["template"].(map[string]any)
	if p.Job && template != nil {
		template, _ = template["template"].(map[string]any)
	}
	containers, _ := template["containers"].([]any)
	if template == nil || len(containers) == 0 {
		return false, &family.Error{Kind: family.Unavailable, Detail: "the vendor did not say how " + p.Name + " runs"}
	}
	first, _ := containers[0].(map[string]any)
	if !change(template, first) {
		said, _ := now["terminalCondition"].(map[string]any)
		switch said["state"] {
		case "CONDITION_SUCCEEDED":
			return true, nil
		case "CONDITION_FAILED":
			message, _ := said["message"].(string)
			return false, &family.Error{Kind: family.Refused, Detail: p.Name + " did not come up " + how + ": " + message}
		}
		return false, nil
	}
	// What the vendor writes by itself is not sent back.
	for _, own := range vendorsOwn {
		delete(now, own)
	}
	_, err := g.call(ctx, access.Token, http.MethodPatch, address, now, nil)
	return false, settling(waiting(err))
}

// vendorsOwn are the fields of a service or a job the vendor writes by
// itself.
var vendorsOwn = []string{"uid", "generation", "createTime", "updateTime", "deleteTime", "expireTime", "creator", "lastModifier",
	"observedGeneration", "terminalCondition", "conditions", "latestReadyRevision", "latestCreatedRevision", "trafficStatuses",
	"uri", "urls", "reconciling", "satisfiesPzs", "etag", "executionCount", "latestCreatedExecution"}

// Turn turns a database instance on or off. Only one the console manages.
func (g *GCP) Turn(ctx context.Context, access family.Access, box, name string, on bool) (bool, error) {
	var said instanceSaid
	if _, err := g.get(ctx, access.Token, g.instance(box, name), &said); err != nil {
		return false, err
	}
	if !cloud.Managed(said.Settings.Labels) {
		return false, madeOutside("the database instance " + name)
	}
	want := "NEVER"
	if on {
		want = "ALWAYS"
	}
	if said.Settings.Policy == want {
		return said.State == "RUNNABLE", nil
	}
	_, err := g.call(ctx, access.Token, http.MethodPatch, g.instance(box, name),
		map[string]any{"settings": map[string]any{"activationPolicy": want}}, nil)
	return false, waiting(err)
}

// Shutdown is the schedule that stops an instance by itself.
type Shutdown struct {
	Box, Region string
	Name        string // of the schedule and of the account it acts as
	Instance    string
	When, Zone  string // five cron fields and a time zone
	Mark        string
}

// EnsureShutdown creates the schedule that stops the instance, and the
// account it acts as, which can do nothing else: a role of its own, with
// only what stopping asks.
func (g *GCP) EnsureShutdown(ctx context.Context, access family.Access, s Shutdown) (bool, error) {
	project := "projects/" + s.Box
	email := s.Name + "@" + s.Box + ".iam.gserviceaccount.com"
	iam := g.at(hostIAM) + "/v1/" + project
	there, err := g.described(ctx, access.Token, iam+"/serviceAccounts/"+url.PathEscape(email), s.Mark, "the account "+email)
	if err != nil {
		return false, err
	}
	if !there {
		_, err := g.call(ctx, access.Token, http.MethodPost, iam+"/serviceAccounts", map[string]any{"accountId": s.Name,
			"serviceAccount": map[string]any{"displayName": "Stops the shared database instance", "description": s.Mark}}, nil)
		return false, waiting(err)
	}
	role := project + "/roles/" + stopRole
	there, err = g.described(ctx, access.Token, g.at(hostIAM)+"/v1/"+role, s.Mark, "the role "+stopRole)
	if err != nil {
		return false, err
	}
	if !there {
		_, err := g.call(ctx, access.Token, http.MethodPost, iam+"/roles", map[string]any{"roleId": stopRole, "role": map[string]any{
			"title": "Stop the shared database instance", "description": s.Mark, "stage": "GA",
			"includedPermissions": []string{"cloudsql.instances.get", "cloudsql.instances.list", "cloudsql.instances.update"}}}, nil)
		return false, waiting(err)
	}
	// Who may do what in the box: read, add the one line, write back.
	type binding struct {
		Role    string   `json:"role"`
		Members []string `json:"members"`
	}
	var policy struct {
		Version  int       `json:"version,omitempty"`
		Etag     string    `json:"etag,omitempty"`
		Bindings []binding `json:"bindings"`
	}
	box := g.at(hostProjects) + "/v3/" + project
	if _, err := g.call(ctx, access.Token, http.MethodPost, box+":getIamPolicy", map[string]any{}, &policy); err != nil {
		return false, err
	}
	member, bound := "serviceAccount:"+email, false
	for _, b := range policy.Bindings {
		if b.Role == role {
			for _, m := range b.Members {
				bound = bound || m == member
			}
		}
	}
	if !bound {
		policy.Bindings = append(policy.Bindings, binding{Role: role, Members: []string{member}})
		_, err := g.call(ctx, access.Token, http.MethodPost, box+":setIamPolicy", map[string]any{"policy": policy}, nil)
		return false, waiting(err)
	}
	jobs := g.at(hostScheduler) + "/v1/" + project + "/locations/" + url.PathEscape(s.Region) + "/jobs"
	there, err = g.described(ctx, access.Token, jobs+"/"+url.PathEscape(s.Name), s.Mark, "the schedule "+s.Name)
	if err != nil || there {
		return there, err
	}
	return false, g.scheduleTurn(ctx, access, s, s.Name, "NEVER")
}

// scheduleTurn creates a schedule that turns an instance on or off by
// itself, acting as an account of the box.
func (g *GCP) scheduleTurn(ctx context.Context, access family.Access, s Shutdown, account, policy string) error {
	project := "projects/" + s.Box
	place := project + "/locations/" + s.Region + "/jobs"
	// The call the vendor makes is always to the vendor itself, whatever
	// stands in for it in a test.
	turn := "https://" + hostSQL + "/v1/" + project + "/instances/" + s.Instance
	_, err := g.call(ctx, access.Token, http.MethodPost, g.at(hostScheduler)+"/v1/"+place, map[string]any{
		"name": place + "/" + s.Name, "description": s.Mark,
		"schedule": s.When, "timeZone": s.Zone, "retryConfig": map[string]any{"retryCount": 3},
		"httpTarget": map[string]any{"uri": turn, "httpMethod": "PATCH",
			"headers":    map[string]string{"Content-Type": "application/json"},
			"body":       base64.StdEncoding.EncodeToString([]byte(`{"settings":{"activationPolicy":"` + policy + `"}}`)),
			"oauthToken": map[string]string{"serviceAccountEmail": account + "@" + s.Box + ".iam.gserviceaccount.com", "scope": stopScope}}}, nil)
	return waiting(err)
}

// EnsureStart creates the schedule that turns the instance on by itself. It
// acts as the account of the shutdown, which may already change whether the
// instance is on: no other account and no other permission is made. One
// that is there with the mark and tells another time is changed to this one.
func (g *GCP) EnsureStart(ctx context.Context, access family.Access, s Shutdown, account string) (bool, error) {
	there, err := g.scheduleAt(ctx, access, s.Box, s.Region, s.Name, s.Mark, s.When, s.Zone)
	if missing(err) {
		return false, g.scheduleTurn(ctx, access, s, account, "ALWAYS")
	}
	return there, err
}

// Bucket is a storage bucket that erases what is older than Days.
type Bucket struct {
	Box, Name string
	Region    string
	Days      int
	Labels    map[string]string
}

// EnsureBucket creates the bucket, closed to the public.
func (g *GCP) EnsureBucket(ctx context.Context, access family.Access, b Bucket) (bool, error) {
	var said struct {
		Labels map[string]string `json:"labels"`
	}
	_, err := g.get(ctx, access.Token, g.at(hostStorage)+"/storage/v1/b/"+url.PathEscape(b.Name), &said)
	switch {
	case err == nil && cloud.Managed(said.Labels):
		return true, nil
	case err == nil:
		return false, madeOutside("the bucket " + b.Name)
	case family.KindOf(err) == family.Refused:
		// The names of buckets are one list for every customer of the vendor:
		// this one is of another, or the permission has not arrived yet.
		return false, &denied{*madeOutside("the bucket " + b.Name)}
	case !missing(err):
		return false, err
	}
	_, err = g.call(ctx, access.Token, http.MethodPost, g.at(hostStorage)+"/storage/v1/b?project="+url.QueryEscape(b.Box), map[string]any{
		"name": b.Name, "location": strings.ToUpper(b.Region), "labels": b.Labels,
		"iamConfiguration": map[string]any{"publicAccessPrevention": "enforced", "uniformBucketLevelAccess": map[string]any{"enabled": true}},
		"lifecycle":        map[string]any{"rule": []any{map[string]any{"action": map[string]any{"type": "Delete"}, "condition": map[string]any{"age": b.Days}}}},
	}, nil)
	return false, waiting(err)
}

// Alert is a spending alert on one box. It warns; it does not cut.
type Alert struct {
	Payer  string // "billingAccounts/…"
	Box    string // whose calls to the vendor are counted
	Number string // the vendor's number of the box
	Name   string
	Amount int // a month, in the currency of the bill
}

// EnsureAlert creates the alert. The vendor keeps neither labels nor a
// description on it: it is known by its name.
func (g *GCP) EnsureAlert(ctx context.Context, access family.Access, a Alert) (bool, error) {
	budgets := g.at(hostBudgets) + "/v1/" + a.Payer + "/budgets"
	quota := []string{"X-Goog-User-Project", a.Box}
	var list struct {
		Budgets []struct {
			Name string `json:"displayName"`
		} `json:"budgets"`
	}
	if _, err := g.call(ctx, access.Token, http.MethodGet, budgets, nil, &list, quota...); err != nil {
		return false, err
	}
	for _, b := range list.Budgets {
		if b.Name == a.Name {
			return true, nil
		}
	}
	_, err := g.call(ctx, access.Token, http.MethodPost, budgets, map[string]any{
		"displayName":    a.Name,
		"budgetFilter":   map[string]any{"projects": []string{"projects/" + a.Number}},
		"amount":         map[string]any{"specifiedAmount": map[string]any{"units": strconv.Itoa(a.Amount)}},
		"thresholdRules": []any{map[string]any{"thresholdPercent": 0.5}, map[string]any{"thresholdPercent": 1.0}},
	}, nil, quota...)
	return false, err
}

// Registry is where the images of an environment are kept.
type Registry struct {
	Box, Name string
	Region    string
	Labels    map[string]string
}

// EnsureRegistry creates the image registry.
func (g *GCP) EnsureRegistry(ctx context.Context, access family.Access, r Registry) (bool, error) {
	all := g.at(hostRegistry) + "/v1/projects/" + url.PathEscape(r.Box) + "/locations/" + url.PathEscape(r.Region) + "/repositories"
	var said struct {
		Labels map[string]string `json:"labels"`
	}
	_, err := g.get(ctx, access.Token, all+"/"+url.PathEscape(r.Name), &said)
	switch {
	case err == nil && cloud.Managed(said.Labels):
		return true, nil
	case err == nil:
		return false, madeOutside("the image registry " + r.Name)
	case !missing(err):
		return false, settling(err)
	}
	_, err = g.call(ctx, access.Token, http.MethodPost, all+"?repositoryId="+url.QueryEscape(r.Name), map[string]any{
		"format": "DOCKER", "labels": r.Labels, "description": "The images of this environment"}, nil)
	return false, settling(waiting(err))
}

// Program is a service to create: closed, never kept awake, running as an
// identity of its own that may do nothing yet.
type Program struct {
	Box, Name string
	Region    string
	Image     string
	Labels    map[string]string
	// Most is how many instances a service may have at once. Zero: the
	// console asks for no ceiling, and the vendor's own holds.
	Most int
}

// EnsureService creates the identity a service runs as, then the service,
// closed. One that is there with the mark is left as it is, whatever
// version it runs: putting a version to run is another call. Only its
// ceiling of instances is made the one asked for.
func (g *GCP) EnsureService(ctx context.Context, access family.Access, p Program) (bool, error) {
	mark := cloud.Mark(p.Labels)
	email := p.Name + "@" + p.Box + ".iam.gserviceaccount.com"
	accounts := g.at(hostIAM) + "/v1/projects/" + url.PathEscape(p.Box) + "/serviceAccounts"
	there, err := g.described(ctx, access.Token, accounts+"/"+url.PathEscape(email), mark, "the account "+email)
	if err != nil {
		return false, settling(err)
	}
	if !there {
		_, err := g.call(ctx, access.Token, http.MethodPost, accounts, map[string]any{"accountId": p.Name,
			"serviceAccount": map[string]any{"displayName": "Runs the service " + p.Name, "description": mark}}, nil)
		return false, settling(waiting(err))
	}
	all := g.at(hostRun) + "/v2/projects/" + url.PathEscape(p.Box) + "/locations/" + url.PathEscape(p.Region) + "/services"
	var said struct {
		Labels      map[string]string `json:"labels"`
		Reconciling bool              `json:"reconciling"`
		Terminal    condition         `json:"terminalCondition"`
		Scaling     struct {
			Most int `json:"maxInstanceCount"`
		} `json:"scaling"`
	}
	_, err = g.get(ctx, access.Token, all+"/"+url.PathEscape(p.Name), &said)
	switch {
	case err == nil && !cloud.Managed(said.Labels):
		return false, madeOutside("the service " + p.Name)
	case err == nil && said.Reconciling:
		return false, nil
	case err == nil && said.Terminal.State == "CONDITION_FAILED":
		return false, &family.Error{Kind: family.Refused, Detail: "the service " + p.Name + " did not come up: " + said.Terminal.Message}
	case err == nil && p.Most > 0 && said.Scaling.Most != p.Most:
		return false, g.ceiling(ctx, access, all+"/"+url.PathEscape(p.Name), p.Most)
	case err == nil:
		return said.Terminal.State == "CONDITION_SUCCEEDED", nil
	case !missing(err):
		return false, settling(err)
	}
	service := map[string]any{
		"labels": p.Labels, "ingress": "INGRESS_TRAFFIC_ALL",
		// The bill only receives the labels of the template (docs/facts.md).
		"template": map[string]any{"labels": p.Labels, "serviceAccount": email, "containers": []any{map[string]any{"image": p.Image}}},
	}
	if p.Most > 0 {
		service["scaling"] = map[string]any{"maxInstanceCount": p.Most}
	}
	_, err = g.call(ctx, access.Token, http.MethodPost, all+"?serviceId="+url.QueryEscape(p.Name), service, nil)
	return false, settling(justMade(err))
}

// ceiling changes how many instances a service may have at once, and
// nothing else in it. It is of the service, not of one revision, so the
// next versions keep it (docs/facts.md).
func (g *GCP) ceiling(ctx context.Context, access family.Access, address string, most int) error {
	var now map[string]any
	if _, err := g.get(ctx, access.Token, address, &now); err != nil {
		return err
	}
	scaling, _ := now["scaling"].(map[string]any)
	if scaling == nil {
		scaling = map[string]any{}
	}
	scaling["maxInstanceCount"] = most
	now["scaling"] = scaling
	// The name of the revision that runs is not the name of the next one.
	if template, ok := now["template"].(map[string]any); ok {
		delete(template, "revision")
	}
	for _, own := range vendorsOwn {
		delete(now, own)
	}
	_, err := g.call(ctx, access.Token, http.MethodPatch, address, now, nil)
	return settling(waiting(err))
}

// EnsureJob creates the identity a job runs as, then the job. It is not
// started: a job runs when its schedule or someone asks. One that is there
// with the mark is left as it is, whatever version it runs.
func (g *GCP) EnsureJob(ctx context.Context, access family.Access, p Program) (bool, error) {
	mark := cloud.Mark(p.Labels)
	email := p.Name + "@" + p.Box + ".iam.gserviceaccount.com"
	accounts := g.at(hostIAM) + "/v1/projects/" + url.PathEscape(p.Box) + "/serviceAccounts"
	there, err := g.described(ctx, access.Token, accounts+"/"+url.PathEscape(email), mark, "the account "+email)
	if err != nil {
		return false, settling(err)
	}
	if !there {
		_, err := g.call(ctx, access.Token, http.MethodPost, accounts, map[string]any{"accountId": p.Name,
			"serviceAccount": map[string]any{"displayName": "Runs the job " + p.Name, "description": mark}}, nil)
		return false, settling(waiting(err))
	}
	all := g.at(hostRun) + "/v2/projects/" + url.PathEscape(p.Box) + "/locations/" + url.PathEscape(p.Region) + "/jobs"
	var said struct {
		Labels      map[string]string `json:"labels"`
		Reconciling bool              `json:"reconciling"`
		Terminal    condition         `json:"terminalCondition"`
	}
	_, err = g.get(ctx, access.Token, all+"/"+url.PathEscape(p.Name), &said)
	switch {
	case err == nil && !cloud.Managed(said.Labels):
		return false, madeOutside("the job " + p.Name)
	case err == nil && said.Reconciling:
		return false, nil
	case err == nil && said.Terminal.State == "CONDITION_FAILED":
		return false, &family.Error{Kind: family.Refused, Detail: "the job " + p.Name + " could not be made ready: " + said.Terminal.Message}
	case err == nil:
		return said.Terminal.State == "CONDITION_SUCCEEDED", nil
	case !missing(err):
		return false, settling(err)
	}
	_, err = g.call(ctx, access.Token, http.MethodPost, all+"?jobId="+url.QueryEscape(p.Name), map[string]any{
		"labels": p.Labels,
		// One try: a job that fails says so, and is not run again by itself.
		"template": map[string]any{"labels": p.Labels, "template": map[string]any{"maxRetries": 0, "serviceAccount": email,
			"containers": []any{map[string]any{"image": p.Image}}}},
	}, nil)
	return false, settling(justMade(err))
}

// Starter is the account the schedules of an environment act as. It may
// start the named jobs, and nothing else.
type Starter struct {
	Box, Name string
	Region    string
	Jobs      []string
	Mark      string
}

// EnsureStarter creates the account and lets it start each job, never the
// box.
func (g *GCP) EnsureStarter(ctx context.Context, access family.Access, s Starter) (bool, error) {
	project := "projects/" + url.PathEscape(s.Box)
	email := s.Name + "@" + s.Box + ".iam.gserviceaccount.com"
	accounts := g.at(hostIAM) + "/v1/" + project + "/serviceAccounts"
	there, err := g.described(ctx, access.Token, accounts+"/"+url.PathEscape(email), s.Mark, "the account "+email)
	if err != nil {
		return false, settling(err)
	}
	if !there {
		_, err := g.call(ctx, access.Token, http.MethodPost, accounts, map[string]any{"accountId": s.Name,
			"serviceAccount": map[string]any{"displayName": "Starts the jobs of this environment at their time", "description": s.Mark}}, nil)
		return false, settling(waiting(err))
	}
	for _, j := range s.Jobs {
		on := g.at(hostRun) + "/v2/" + project + "/locations/" + url.PathEscape(s.Region) + "/jobs/" + url.PathEscape(j)
		if err := g.grant(ctx, access.Token, http.MethodGet, on, "roles/run.invoker", "serviceAccount:"+email); err != nil {
			// The account was made a moment ago: the vendor may not know it yet.
			if err = justMade(err); err == nil {
				return false, nil
			}
			return false, err
		}
	}
	return true, nil
}

// Schedule starts a job by itself.
type Schedule struct {
	Box, Region string
	Name        string // of the schedule
	Job         string // the job it starts, in the same box and region
	Account     string // the short name of the account it acts as
	When, Zone  string // five cron fields and a time zone
	Mark        string
}

// EnsureSchedule creates the schedule that starts the job. One that is
// there with the mark and tells another time is changed to this one.
func (g *GCP) EnsureSchedule(ctx context.Context, access family.Access, s Schedule) (bool, error) {
	project := "projects/" + s.Box
	jobs := g.at(hostScheduler) + "/v1/" + project + "/locations/" + url.PathEscape(s.Region) + "/jobs"
	there, err := g.scheduleAt(ctx, access, s.Box, s.Region, s.Name, s.Mark, s.When, s.Zone)
	if missing(err) {
		// The call the vendor makes is always to the vendor itself, whatever
		// stands in for it in a test.
		start := "https://" + hostRun + "/v2/" + project + "/locations/" + s.Region + "/jobs/" + s.Job + ":run"
		_, err = g.call(ctx, access.Token, http.MethodPost, jobs, map[string]any{
			"name": project + "/locations/" + s.Region + "/jobs/" + s.Name, "description": s.Mark,
			"schedule": s.When, "timeZone": s.Zone,
			"httpTarget": map[string]any{"uri": start, "httpMethod": "POST",
				"oauthToken": map[string]string{"serviceAccountEmail": s.Account + "@" + s.Box + ".iam.gserviceaccount.com", "scope": startScope}}}, nil)
		return false, settling(justMade(err))
	}
	return there, settling(err)
}

// scheduleAt tells whether a schedule is there with the mark and this time.
// One with another time is changed, and is ready when it is read as such.
// An error that is "missing" says there is none.
func (g *GCP) scheduleAt(ctx context.Context, access family.Access, box, region, name, mark, when, zone string) (bool, error) {
	at := g.at(hostScheduler) + "/v1/projects/" + box + "/locations/" + url.PathEscape(region) + "/jobs/" + url.PathEscape(name)
	var said struct {
		About string `json:"description"`
		When  string `json:"schedule"`
		Zone  string `json:"timeZone"`
	}
	if _, err := g.get(ctx, access.Token, at, &said); err != nil {
		return false, err
	}
	if !strings.HasPrefix(said.About, mark) {
		return false, madeOutside("the schedule " + name)
	}
	if said.When == when && said.Zone == zone {
		return true, nil
	}
	_, err := g.call(ctx, access.Token, http.MethodPatch, at+"?updateMask=schedule,timeZone", map[string]any{"schedule": when, "timeZone": zone}, nil)
	return false, waiting(err)
}

// Schedules lists the schedules of a box. A box where the vendor's
// scheduler is not switched on has none.
func (g *GCP) Schedules(ctx context.Context, access family.Access, box string) ([]cloud.Resource, error) {
	all, _, err := g.regional(hostScheduler, "/v1", "/v1", "jobs", g.scheduled)(ctx, access.Token, box)
	var off *turnedOff
	if errors.As(err, &off) {
		return nil, nil
	}
	return all, err
}

// Trust lets the workflows of one repository in, with no stored key: the
// vendor of the repository signs who the workflow is, and this box accepts
// that signature only under Condition (decision 64, docs/facts.md).
type Trust struct {
	Box            string
	Pool, Provider string
	Issuer         string
	Mapping        map[string]string
	Condition      string
	Mark           string
	// Title is what the vendor shows as the name of the trust. Empty: the
	// repository of the project.
	Title string
	// Audiences are what a signature must be signed for. Empty: the
	// vendor's default, the trust itself.
	Audiences []string
	// Known are the signatures the console knows as its own for this trust.
	// With them a trust that is there, and lets in nothing else, takes the
	// Audiences it lacks: the one case in which who is let in changes
	// (docs/families.md, "Door family"). Empty: a trust is never changed.
	Known []string
}

// trustAudiences is how many signatures one trust takes at the vendor
// (docs/facts.md).
const trustAudiences = 10

// EnsureTrust creates the pool and its one provider. Ready, it answers
// the vendor's full name of the pool, which names who comes through it.
func (g *GCP) EnsureTrust(ctx context.Context, access family.Access, t Trust) (pool string, ready bool, err error) {
	pools := g.at(hostIAM) + "/v1/projects/" + url.PathEscape(t.Box) + "/locations/global/workloadIdentityPools"
	var said struct {
		Name        string `json:"name"`
		State       string `json:"state"`
		Description string `json:"description"`
		Condition   string `json:"attributeCondition"`
		OIDC        struct {
			Issuer    string   `json:"issuerUri"`
			Audiences []string `json:"allowedAudiences"`
		} `json:"oidc"`
	}
	title := t.Title
	if title == "" {
		title = "The repository of the project"
	}
	_, err = g.get(ctx, access.Token, pools+"/"+url.PathEscape(t.Pool), &said)
	switch {
	case missing(err):
		_, err := g.call(ctx, access.Token, http.MethodPost, pools+"?workloadIdentityPoolId="+url.QueryEscape(t.Pool),
			map[string]any{"displayName": title, "description": t.Mark}, nil)
		return "", false, settling(waiting(err))
	case err != nil:
		return "", false, settling(err)
	case !strings.HasPrefix(said.Description, t.Mark):
		return "", false, madeOutside("the trust " + t.Pool)
	case said.State == "DELETED":
		return "", false, &family.Error{Kind: family.Refused, Detail: "the trust " + t.Pool +
			" was removed at the vendor, which keeps its name for 30 days; restore it there, then continue"}
	case said.State != "ACTIVE":
		return "", false, nil
	}
	pool = said.Name
	providers := pools + "/" + url.PathEscape(t.Pool) + "/providers"
	said.State, said.Description = "", ""
	_, err = g.get(ctx, access.Token, providers+"/"+url.PathEscape(t.Provider), &said)
	switch {
	case missing(err):
		oidc := map[string]any{"issuerUri": t.Issuer}
		if len(t.Audiences) > 0 {
			oidc["allowedAudiences"] = t.Audiences
		}
		provider := map[string]any{"displayName": title, "description": t.Mark, "attributeMapping": t.Mapping, "oidc": oidc}
		if t.Condition != "" {
			provider["attributeCondition"] = t.Condition
		}
		_, err := g.call(ctx, access.Token, http.MethodPost, providers+"?workloadIdentityPoolProviderId="+url.QueryEscape(t.Provider), provider, nil)
		return "", false, waiting(err)
	case err != nil:
		return "", false, err
	case !strings.HasPrefix(said.Description, t.Mark):
		return "", false, madeOutside("the trust " + t.Pool + "/" + t.Provider)
	case said.State == "DELETED":
		return "", false, &family.Error{Kind: family.Refused, Detail: "the trust " + t.Pool + "/" + t.Provider +
			" was removed at the vendor, which keeps its name for 30 days; restore it there, then continue"}
	case said.Condition == t.Condition && said.OIDC.Issuer == t.Issuer && t.mayGrow(said.OIDC.Audiences):
		all := slices.Clone(said.OIDC.Audiences)
		for _, a := range t.Audiences {
			if !slices.Contains(all, a) {
				all = append(all, a)
			}
		}
		switch {
		case len(all) == len(said.OIDC.Audiences):
			return pool, said.State == "ACTIVE", nil
		case len(all) > trustAudiences:
			return "", false, &family.Error{Kind: family.Refused, Detail: "the trust " + t.Pool + "/" + t.Provider + " takes " +
				strconv.Itoa(trustAudiences) + " guest lists at the vendor, and this would be one more"}
		}
		_, err := g.call(ctx, access.Token, http.MethodPatch, providers+"/"+url.PathEscape(t.Provider)+"?updateMask=oidc.allowedAudiences",
			map[string]any{"oidc": map[string]any{"issuerUri": t.Issuer, "allowedAudiences": all}}, nil)
		return "", false, waiting(err)
	case said.Condition != t.Condition || said.OIDC.Issuer != t.Issuer || !slices.Equal(said.OIDC.Audiences, t.Audiences):
		// It lets in something else than what was shown: never widened here.
		other := "another repository or another line than this one"
		if len(t.Audiences) > 0 {
			other = "the guests of another list than this one"
		}
		return "", false, &family.Error{Kind: family.Refused, Detail: "the trust " + t.Pool + "/" + t.Provider +
			" lets in " + other + "; the console does not change who is let in"}
	}
	return pool, said.State == "ACTIVE", nil
}

// NarrowTrust takes one signature off a trust the console made, when its
// guest list leaves (docs/families.md, "Door family, removing and opening").
// Whatever else the trust lets in stays. It is never left with none: the
// vendor would then take a signature for the trust itself.
func (g *GCP) NarrowTrust(ctx context.Context, access family.Access, t Trust, audience string) (bool, error) {
	at := g.at(hostIAM) + "/v1/projects/" + url.PathEscape(t.Box) + "/locations/global/workloadIdentityPools/" + url.PathEscape(t.Pool) +
		"/providers/" + url.PathEscape(t.Provider)
	var said struct {
		State       string `json:"state"`
		Description string `json:"description"`
		OIDC        struct {
			Issuer    string   `json:"issuerUri"`
			Audiences []string `json:"allowedAudiences"`
		} `json:"oidc"`
	}
	_, err := g.get(ctx, access.Token, at, &said)
	switch {
	case missing(err):
		return true, nil
	case err != nil:
		return false, err
	case !slices.Contains(said.OIDC.Audiences, audience) || said.State == "DELETED":
		return true, nil
	case !strings.HasPrefix(said.Description, t.Mark):
		return false, madeOutside("the trust " + t.Pool + "/" + t.Provider)
	}
	stay := slices.DeleteFunc(slices.Clone(said.OIDC.Audiences), func(a string) bool { return a == audience })
	if len(stay) == 0 {
		return false, &family.Error{Kind: family.Refused, Detail: "the trust " + t.Pool + "/" + t.Provider + " lets in this guest list alone; it is not left with none"}
	}
	_, err = g.call(ctx, access.Token, http.MethodPatch, at+"?updateMask=oidc.allowedAudiences",
		map[string]any{"oidc": map[string]any{"issuerUri": said.OIDC.Issuer, "allowedAudiences": stay}}, nil)
	// Gone means read as gone: it is read again.
	return false, waiting(err)
}

// mayGrow tells whether a trust that lets in what there lists may take what
// it lacks: it holds the first of the Audiences, and nothing unknown.
func (t Trust) mayGrow(there []string) bool {
	return len(t.Known) > 0 && len(t.Audiences) > 0 && slices.Contains(there, t.Audiences[0]) &&
		!slices.ContainsFunc(there, func(a string) bool { return !slices.Contains(t.Known, a) })
}

// Publisher is the account the automation of a project acts as. It may
// write to one registry and change the version of the named services,
// and nothing else.
type Publisher struct {
	Box, Name string
	Region    string
	Member    string // who may act as it: those the trust lets in
	Registry  string
	Services  []string // each runs as an account of its own name
	Jobs      []string // the same
	Mark      string
}

// EnsurePublisher creates the account and gives it each permission on
// the one thing it is for, never on the box.
func (g *GCP) EnsurePublisher(ctx context.Context, access family.Access, p Publisher) (bool, error) {
	project := "projects/" + url.PathEscape(p.Box)
	email := p.Name + "@" + p.Box + ".iam.gserviceaccount.com"
	accounts := g.at(hostIAM) + "/v1/" + project + "/serviceAccounts"
	there, err := g.described(ctx, access.Token, accounts+"/"+url.PathEscape(email), p.Mark, "the account "+email)
	if err != nil {
		return false, settling(err)
	}
	if !there {
		_, err := g.call(ctx, access.Token, http.MethodPost, accounts, map[string]any{"accountId": p.Name,
			"serviceAccount": map[string]any{"displayName": "Publishes the versions of this environment", "description": p.Mark}}, nil)
		return false, settling(waiting(err))
	}
	self := "serviceAccount:" + email
	place := project + "/locations/" + url.PathEscape(p.Region)
	grants := []struct{ read, on, role, member string }{
		{http.MethodPost, accounts + "/" + url.PathEscape(email), "roles/iam.workloadIdentityUser", p.Member},
		{http.MethodGet, g.at(hostRegistry) + "/v1/" + place + "/repositories/" + url.PathEscape(p.Registry), "roles/artifactregistry.writer", self},
	}
	for _, s := range p.Services {
		grants = append(grants,
			struct{ read, on, role, member string }{http.MethodGet, g.at(hostRun) + "/v2/" + place + "/services/" + url.PathEscape(s), "roles/run.developer", self},
			struct{ read, on, role, member string }{http.MethodPost, accounts + "/" + url.PathEscape(s+"@"+p.Box+".iam.gserviceaccount.com"), "roles/iam.serviceAccountUser", self})
	}
	for _, j := range p.Jobs {
		grants = append(grants,
			struct{ read, on, role, member string }{http.MethodGet, g.at(hostRun) + "/v2/" + place + "/jobs/" + url.PathEscape(j), "roles/run.developer", self},
			struct{ read, on, role, member string }{http.MethodPost, accounts + "/" + url.PathEscape(j+"@"+p.Box+".iam.gserviceaccount.com"), "roles/iam.serviceAccountUser", self})
	}
	for _, grant := range grants {
		if err := g.grant(ctx, access.Token, grant.read, grant.on, grant.role, grant.member); err != nil {
			// The account was made a moment ago: the vendor may not know it yet.
			if err = justMade(err); err == nil {
				return false, nil
			}
			return false, err
		}
	}
	return true, nil
}

// Caller is the account a door acts as. It may call the named services,
// and nothing else.
type Caller struct {
	Box, Name string
	Region    string
	Member    string // who may act as it: those the trust lets in
	Services  []string
	Mark      string
}

// EnsureCaller creates the account and lets it call each service, never
// the box.
func (g *GCP) EnsureCaller(ctx context.Context, access family.Access, c Caller) (bool, error) {
	project := "projects/" + url.PathEscape(c.Box)
	email := c.Name + "@" + c.Box + ".iam.gserviceaccount.com"
	accounts := g.at(hostIAM) + "/v1/" + project + "/serviceAccounts"
	there, err := g.described(ctx, access.Token, accounts+"/"+url.PathEscape(email), c.Mark, "the account "+email)
	if err != nil {
		return false, settling(err)
	}
	if !there {
		_, err := g.call(ctx, access.Token, http.MethodPost, accounts, map[string]any{"accountId": c.Name,
			"serviceAccount": map[string]any{"displayName": "Calls the services of this environment for its guests", "description": c.Mark}}, nil)
		return false, settling(waiting(err))
	}
	grants := []struct{ read, on, role string }{{http.MethodPost, accounts + "/" + url.PathEscape(email), "roles/iam.workloadIdentityUser"}}
	for _, s := range c.Services {
		grants = append(grants, struct{ read, on, role string }{http.MethodGet,
			g.at(hostRun) + "/v2/" + project + "/locations/" + url.PathEscape(c.Region) + "/services/" + url.PathEscape(s), "roles/run.invoker"})
	}
	for i, grant := range grants {
		member := "serviceAccount:" + email
		if i == 0 {
			member = c.Member
		}
		if err := g.grant(ctx, access.Token, grant.read, grant.on, grant.role, member); err != nil {
			// The account was made a moment ago: the vendor may not know it yet.
			if err = justMade(err); err == nil {
				return false, nil
			}
			return false, err
		}
	}
	return true, nil
}

// ServiceAddress answers the address the vendor gave a service.
func (g *GCP) ServiceAddress(ctx context.Context, access family.Access, box, region, name string) (string, error) {
	var said struct {
		URI string `json:"uri"`
	}
	_, err := g.get(ctx, access.Token, g.at(hostRun)+"/v2/projects/"+url.PathEscape(box)+"/locations/"+url.PathEscape(region)+"/services/"+url.PathEscape(name), &said)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(said.URI, "https://") {
		return "", &family.Error{Kind: family.Unavailable, Detail: "the vendor has not given " + name + " an address yet"}
	}
	return said.URI, nil
}

// grant adds one line to who may do what on one thing: read, add, write
// back. What is there stays; a line already there is not written again.
func (g *GCP) grant(ctx context.Context, token, read, on, role, member string) error {
	return g.grantAt(ctx, token, read, on+":getIamPolicy", on+":setIamPolicy", role, member)
}

// grantAt is grant for the services of the vendor that spell the two
// calls their own way.
func (g *GCP) grantAt(ctx context.Context, token, read, get, set, role, member string) error {
	var policy map[string]any
	// Read by GET or by POST, as each service of the vendor asks; the body
	// is empty either way (docs/facts.md).
	if _, err := g.call(ctx, token, read, get, nil, &policy); err != nil {
		return err
	}
	if policy == nil {
		policy = map[string]any{}
	}
	bindings, _ := policy["bindings"].([]any)
	for _, b := range bindings {
		line, _ := b.(map[string]any)
		if line["role"] != role || line["condition"] != nil {
			continue
		}
		members, _ := line["members"].([]any)
		for _, m := range members {
			if m == member {
				return nil
			}
		}
		line["members"] = append(members, member)
		_, err := g.call(ctx, token, http.MethodPost, set, map[string]any{"policy": policy}, nil)
		return err
	}
	policy["bindings"] = append(bindings, map[string]any{"role": role, "members": []any{member}})
	_, err := g.call(ctx, token, http.MethodPost, set, map[string]any{"policy": policy}, nil)
	return err
}

// settling turns the vendor's "this service is not switched on" into no
// error: a service that was switched on a moment ago still answers so for
// a while (seen live, docs/facts.md). Only for what comes right after the
// step that switched it on; whoever calls bounds how long it waits.
func settling(err error) error {
	var off *turnedOff
	if errors.As(err, &off) {
		return nil
	}
	return err
}

// justMade turns the vendor not knowing yet an account that was created a
// moment ago into no error: the call is made again later.
func justMade(err error) error {
	var said *family.Error
	if errors.As(err, &said) && strings.Contains(said.Detail, "gserviceaccount.com") &&
		(strings.Contains(said.Detail, "does not exist") || strings.Contains(said.Detail, "not found")) {
		return nil
	}
	return waiting(err)
}

// Services names, sorted, the services of the vendor the shared platform
// needs switched on in its box.
func Services() []string {
	all := []string{hostCompute, hostNetworking, hostSQL, hostScheduler, hostStorage, hostIAM, hostBudgets, hostBilling}
	sort.Strings(all)
	return all
}

// EnvironmentServices names, sorted, the services of the vendor the box
// of an environment needs switched on to hold its registry and services,
// and to let the automation of the project in with no key.
func EnvironmentServices(schedules, network bool) []string {
	all := []string{hostRun, hostRegistry, hostIAM, hostCredentials, hostTokens}
	if schedules {
		all = append(all, hostScheduler)
	}
	// A box that plugs into a network of another box needs the service
	// of networks switched on too (docs/facts.md).
	if network {
		all = append(all, hostCompute)
	}
	sort.Strings(all)
	return all
}
