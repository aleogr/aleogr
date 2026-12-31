package gcp_test

import (
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp/gcptest"
	"github.com/aleogr/aleogr/api/internal/family"
)

const (
	shared   = "aleogr-shared-k7m2"
	crm      = "/cloudresourcemanager.googleapis.com/v3/"
	compute  = "/compute.googleapis.com/compute/v1/projects/" + shared
	instance = "/sqladmin.googleapis.com/v1/projects/" + shared + "/instances/aleogr-shared-us-central1"
)

var (
	sharedLabels = map[string]string{cloud.LabelManaged: "true", cloud.LabelProject: "shared"}
	mark         = cloud.Mark(sharedLabels)
	network      = gcp.Network{Box: shared, Name: "aleogr-shared", Region: "us-central1", Range: "10.8.0.0/24", Mark: mark}
	theInstance  = gcp.Instance{Box: shared, Name: "aleogr-shared-us-central1", Region: "us-central1", Engine: "POSTGRES_16",
		Size: "db-f1-micro", DiskGB: 10, Network: "aleogr-shared", Labels: sharedLabels}
)

// until calls do until it says ready, as a task does between its waits.
func until(t *testing.T, what string, do func() (bool, error)) int {
	t.Helper()
	for n := 1; n <= 20; n++ {
		ready, err := do()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if ready {
			return n
		}
	}
	t.Fatalf("%s: never ready", what)
	return 0
}

func writer(t *testing.T) (*gcptest.Vendor, *gcp.GCP, family.Access) {
	v := gcptest.New(t)
	v.CanWrite = true
	return v, client(v).Writer(), lent(v)
}

func TestTheMarkGoesAndComesBack(t *testing.T) {
	if mark != "aleogr-managed project=shared" {
		t.Fatalf("mark = %q", mark)
	}
	back := cloud.Marked(mark)
	if !cloud.Managed(back) || back[cloud.LabelProject] != "shared" {
		t.Fatalf("read back %v", back)
	}
	if cloud.Marked("Default network for the project") != nil || cloud.Marked("") != nil {
		t.Fatal("a text without the mark is not managed")
	}
}

func TestPlaceWalksUpToTheOrganization(t *testing.T) {
	v, g, access := writer(t)
	v.Put(crm+"projects/example-console-ab12", map[string]any{"name": "projects/42", "parent": "folders/7", "state": "ACTIVE"})
	v.Put(crm+"folders/7", map[string]any{"parent": "organizations/1"})
	v.Put("/cloudbilling.googleapis.com/v1/projects/example-console-ab12/billingInfo",
		map[string]any{"billingAccountName": "billingAccounts/000000-AAAAAA-111111", "billingEnabled": true})
	place, err := g.Place(ctx, access, "example-console-ab12")
	if err != nil {
		t.Fatal(err)
	}
	want := gcp.Place{Parent: "folders/7", Organization: "organizations/1", Payer: "billingAccounts/000000-AAAAAA-111111", Number: "42"}
	if place != want {
		t.Fatalf("place = %+v", place)
	}
	may, err := g.MayShare(ctx, access, place.Organization)
	if err != nil || !may {
		t.Fatalf("may share = %v, %v", may, err)
	}
	v.NoShare = true
	if may, _ := g.MayShare(ctx, access, place.Organization); may {
		t.Fatal("without the role the answer is no")
	}
}

func TestTheWholePlatformIsMadeAndMakingItAgainChangesNothing(t *testing.T) {
	v, g, access := writer(t)
	v.Slow = 2
	box := gcp.NewBox{ID: shared, Name: "shared", Parent: "organizations/1", Payer: "billingAccounts/000000-AAAAAA-111111", Labels: sharedLabels}
	number := ""
	all := func() {
		asked := false
		until(t, "box", func() (bool, error) {
			n, ready, now, err := g.EnsureBox(ctx, access, box, asked)
			asked, number = asked || now, n
			return ready, err
		})
		until(t, "services", func() (bool, error) { return g.EnsureServices(ctx, access, shared, gcp.Services()) })
		until(t, "network", func() (bool, error) { return g.EnsureNetwork(ctx, access, network) })
		until(t, "reach", func() (bool, error) { return g.EnsureDatabaseReach(ctx, access, network, number) })
		until(t, "shared", func() (bool, error) { return g.EnsureShared(ctx, access, shared) })
		until(t, "instance", func() (bool, error) { return g.EnsureInstance(ctx, access, theInstance) })
		until(t, "shutdown", func() (bool, error) {
			return g.EnsureShutdown(ctx, access, gcp.Shutdown{Box: shared, Region: "us-central1", Name: "aleogr-shared-stop",
				Instance: theInstance.Name, When: "0 22 * * *", Zone: "America/Sao_Paulo", Mark: mark})
		})
		until(t, "bucket", func() (bool, error) {
			return g.EnsureBucket(ctx, access, gcp.Bucket{Box: shared, Name: shared + "-backups", Region: "us-central1", Days: 30, Labels: sharedLabels})
		})
		until(t, "alert", func() (bool, error) {
			return g.EnsureAlert(ctx, access, gcp.Alert{Payer: box.Payer, Box: shared, Number: number, Name: shared, Amount: 80})
		})
	}
	all()

	made := v.Made(crm + "projects/" + shared)
	if made["parent"] != "organizations/1" || made["labels"].(map[string]any)[cloud.LabelProject] != "shared" {
		t.Fatalf("box = %v", made)
	}
	if paid := v.Made("/cloudbilling.googleapis.com/v1/projects/" + shared + "/billingInfo"); paid["billingAccountName"] != box.Payer {
		t.Fatalf("who pays = %v", paid)
	}
	if n := v.Made(compute + "/global/networks/aleogr-shared"); n["description"] != mark || n["autoCreateSubnetworks"] != false {
		t.Fatalf("network = %v", n)
	}
	if s := v.Made(compute + "/regions/us-central1/subnetworks/aleogr-shared"); s["ipCidrRange"] != "10.8.0.0/24" {
		t.Fatalf("subnet = %v", s)
	}
	if a := v.Made(compute + "/global/addresses/aleogr-shared-databases"); a["purpose"] != "VPC_PEERING" || a["prefixLength"] != float64(24) {
		t.Fatalf("range = %v", a)
	}
	if !v.Hosts[shared] {
		t.Fatal("the networks of the box are not shareable")
	}
	settings := v.Made(instance)["settings"].(map[string]any)
	ip := settings["ipConfiguration"].(map[string]any)
	if ip["ipv4Enabled"] != false || ip["privateNetwork"] != "projects/"+shared+"/global/networks/aleogr-shared" || ip["sslMode"] != "ENCRYPTED_ONLY" {
		t.Fatalf("the instance has to be private only: %v", ip)
	}
	if settings["tier"] != "db-f1-micro" || settings["dataDiskSizeGb"] != "10" || settings["userLabels"].(map[string]any)[cloud.LabelManaged] != "true" {
		t.Fatalf("settings = %v", settings)
	}
	job := v.Made("/cloudscheduler.googleapis.com/v1/projects/" + shared + "/locations/us-central1/jobs/aleogr-shared-stop")
	target := job["httpTarget"].(map[string]any)
	body, _ := base64.StdEncoding.DecodeString(target["body"].(string))
	if job["schedule"] != "0 22 * * *" || job["timeZone"] != "America/Sao_Paulo" || job["description"] != mark ||
		target["httpMethod"] != "PATCH" || string(body) != `{"settings":{"activationPolicy":"NEVER"}}` ||
		target["uri"] != "https://sqladmin.googleapis.com/v1/projects/"+shared+"/instances/aleogr-shared-us-central1" {
		t.Fatalf("schedule = %v, body %s", job, body)
	}
	if who := target["oauthToken"].(map[string]any)["serviceAccountEmail"]; who != "aleogr-shared-stop@"+shared+".iam.gserviceaccount.com" {
		t.Fatalf("acts as %v", who)
	}
	role := v.Made("/iam.googleapis.com/v1/projects/" + shared + "/roles/aleogrSharedStop")
	if perms := role["includedPermissions"].([]any); len(perms) != 3 {
		t.Fatalf("the account of the schedule can do more than stop: %v", perms)
	}
	bucket := v.Made("/storage.googleapis.com/storage/v1/b/" + shared + "-backups")
	rule := bucket["lifecycle"].(map[string]any)["rule"].([]any)[0].(map[string]any)
	if rule["condition"].(map[string]any)["age"] != float64(30) || bucket["iamConfiguration"].(map[string]any)["publicAccessPrevention"] != "enforced" {
		t.Fatalf("bucket = %v", bucket)
	}
	budgets := v.Made("/billingbudgets.googleapis.com/v1/" + box.Payer + "/budgets")["budgets"].([]any)
	if len(budgets) != 1 || budgets[0].(map[string]any)["displayName"] != shared {
		t.Fatalf("alert = %v", budgets)
	}

	// Again, from the start: nothing is asked of the vendor a second time.
	before := len(v.Writes)
	all()
	for _, call := range v.Writes[before:] {
		if !strings.HasSuffix(call, ":getIamPolicy") {
			t.Errorf("made again: %s", call)
		}
	}
}

func TestWhatIsThereWithoutTheMarkStopsTheCall(t *testing.T) {
	v, g, access := writer(t)
	v.Put(compute+"/global/networks/aleogr-shared", map[string]any{"name": "aleogr-shared", "description": "made by hand"})
	if _, err := g.EnsureNetwork(ctx, access, network); family.KindOf(err) != family.MadeOutside {
		t.Fatalf("network: %v", err)
	}
	v.Put(instance, map[string]any{"name": theInstance.Name, "state": "RUNNABLE", "settings": map[string]any{}})
	if _, err := g.EnsureInstance(ctx, access, theInstance); family.KindOf(err) != family.MadeOutside {
		t.Fatalf("instance: %v", err)
	}
	if _, err := g.Turn(ctx, access, shared, theInstance.Name, false); family.KindOf(err) != family.MadeOutside {
		t.Fatalf("turn: %v", err)
	}
	v.Put(crm+"projects/"+shared, map[string]any{"name": "projects/9", "state": "ACTIVE", "labels": map[string]any{}})
	if _, _, _, err := g.EnsureBox(ctx, access, gcp.NewBox{ID: shared, Labels: sharedLabels}, false); family.KindOf(err) != family.MadeOutside {
		t.Fatalf("box: %v", err)
	}
	if len(v.Writes) != 0 {
		t.Fatalf("something was changed: %v", v.Writes)
	}
}

func TestTurningTheInstanceOnAndOff(t *testing.T) {
	v, g, access := writer(t)
	v.Put(instance, map[string]any{"name": theInstance.Name, "state": "RUNNABLE",
		"settings": map[string]any{"activationPolicy": "ALWAYS", "userLabels": map[string]any{cloud.LabelManaged: "true"}}})
	if n := until(t, "stop", func() (bool, error) { return g.Turn(ctx, access, shared, theInstance.Name, false) }); n != 2 {
		t.Fatalf("stopping took %d calls", n)
	}
	if v.Made(instance)["settings"].(map[string]any)["activationPolicy"] != "NEVER" {
		t.Fatal("not stopped")
	}
	until(t, "stop again", func() (bool, error) { return g.Turn(ctx, access, shared, theInstance.Name, false) })
	until(t, "start", func() (bool, error) { return g.Turn(ctx, access, shared, theInstance.Name, true) })
	if len(v.Writes) != 2 {
		t.Fatalf("calls that changed something: %v", v.Writes)
	}
}

func TestSharingWithoutTheRoleIsRefused(t *testing.T) {
	v, g, access := writer(t)
	v.NoShare = true
	if _, err := g.EnsureShared(ctx, access, shared); family.KindOf(err) != family.Refused {
		t.Fatalf("err = %v", err)
	}
	v.Refuse["POST /sqladmin.googleapis.com/v1/projects/"+shared+"/instances"] = http.StatusBadRequest
	if _, err := g.EnsureInstance(ctx, access, theInstance); family.KindOf(err) != family.Refused {
		t.Fatalf("a refused creation has to stop: %v", err)
	}
}

// A trust takes the guest lists the console knows as its own, up to what
// the vendor takes; with anything else on it, it is left alone.
func TestATrustGrowsOnlyWithWhatIsKnown(t *testing.T) {
	v, g, access := writer(t)
	var all []string
	for i := range 11 {
		all = append(all, "aud-"+strconv.Itoa(i))
	}
	ensure := func(wanted, known []string) (bool, error) {
		_, ready, err := g.EnsureTrust(t.Context(), access, gcp.Trust{Box: shared, Pool: "door", Provider: "access", Issuer: "https://team.example.com",
			Mark: mark, Mapping: map[string]string{"google.subject": "assertion.sub"}, Audiences: wanted, Known: known})
		return ready, err
	}
	until(t, "the trust", func() (bool, error) { return ensure(all[:1], all[:1]) })
	until(t, "the trust with ten", func() (bool, error) { return ensure(all[:10], all[:10]) })
	at := "/iam.googleapis.com/v1/projects/" + shared + "/locations/global/workloadIdentityPools/door/providers/access"
	count := func() int { return len(v.Made(at)["oidc"].(map[string]any)["allowedAudiences"].([]any)) }
	if count() != 10 {
		t.Fatalf("the trust has %d", count())
	}
	if _, err := ensure(all, all); family.KindOf(err) != family.Refused || !strings.Contains(err.Error(), "10 guest lists") {
		t.Errorf("the eleventh: %v", err)
	}
	// Ten are there, and one of them is not known; or the first is another.
	if _, err := ensure(all[:1], all[:9]); family.KindOf(err) != family.Refused {
		t.Errorf("one unknown: %v", err)
	}
	if _, err := ensure([]string{"aud-10"}, all); family.KindOf(err) != family.Refused {
		t.Errorf("another first: %v", err)
	}
	if count() != 10 {
		t.Errorf("the trust was changed: %d", count())
	}
}

// A list that leaves is taken off the trust alone, and the trust never ends
// up with none: the vendor would then take any signature for itself.
func TestATrustLosesOnlyTheListThatLeaves(t *testing.T) {
	v, g, access := writer(t)
	lets := gcp.Trust{Box: shared, Pool: "door", Provider: "access", Issuer: "https://team.example.com", Mark: mark,
		Mapping: map[string]string{"google.subject": "assertion.sub"}, Audiences: []string{"aud-env", "aud-acme"}, Known: []string{"aud-env", "aud-acme"}}
	narrow := func(audience string) func() (bool, error) {
		return func() (bool, error) { return g.NarrowTrust(t.Context(), access, lets, audience) }
	}
	// Where there is no trust there is nothing to take off.
	until(t, "nothing", narrow("aud-acme"))
	until(t, "the trust", func() (bool, error) { _, ready, err := g.EnsureTrust(t.Context(), access, lets); return ready, err })
	at := "/iam.googleapis.com/v1/projects/" + shared + "/locations/global/workloadIdentityPools/door/providers/access"
	there := func() []any { return v.Made(at)["oidc"].(map[string]any)["allowedAudiences"].([]any) }
	until(t, "without acme", narrow("aud-acme"))
	if got := there(); len(got) != 1 || got[0] != "aud-env" {
		t.Fatalf("the trust lets in %v", got)
	}
	wrote := len(v.Writes)
	until(t, "again", narrow("aud-acme"))
	if _, err := narrow("aud-env")(); family.KindOf(err) != family.Refused {
		t.Errorf("the last one: %v", err)
	}
	v.Made(at)["description"] = "by hand"
	if _, err := narrow("aud-env")(); family.KindOf(err) != family.MadeOutside {
		t.Errorf("no mark: %v", err)
	}
	if len(v.Writes) != wrote {
		t.Errorf("something was written: %v", v.Writes[wrote:])
	}
}
