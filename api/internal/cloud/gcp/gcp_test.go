package gcp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/aleogr/aleogr/api/internal/cloud"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp"
	"github.com/aleogr/aleogr/api/internal/cloud/gcp/gcptest"
	"github.com/aleogr/aleogr/api/internal/family"
)

var ctx = context.Background()

func client(v *gcptest.Vendor) *gcp.GCP {
	return gcp.New(gcp.Config{ClientID: gcptest.ClientID, ClientSecret: gcptest.ClientSecret,
		RedirectURL: "https://console.example/api/connections/gcp/callback", BaseURL: v.Srv.URL, BillingTable: gcptest.BillingTable})
}

func lent(v *gcptest.Vendor) family.Access { return family.Access{Token: v.Lend()} }

const (
	run       = "/run.googleapis.com/v2/projects/aleogr-uat-loja-a4d2/locations/"
	scheduler = "/cloudscheduler.googleapis.com/v1/projects/aleogr-uat-loja-a4d2/locations/"
	registry  = "/artifactregistry.googleapis.com/v1/projects/aleogr-uat-loja-a4d2/locations/"
	sql       = "/sqladmin.googleapis.com/v1/projects/aleogr-uat-loja-a4d2/instances"
	storage   = "/storage.googleapis.com/storage/v1/b"
	box       = "aleogr-uat-loja-a4d2"
)

var managed = map[string]any{"aleogr-managed": "true", "aleogr-project": "loja", "aleogr-environment": "uat", "aleogr-component": "api"}

// fill puts one of each kind in the box.
func fill(v *gcptest.Vendor) {
	v.Data[run+"us-central1/services"] = map[string]any{"services": []any{map[string]any{
		"name": "projects/" + box + "/locations/us-central1/services/loja-api", "labels": managed,
		"uri": "https://loja-api-x.a.run.app", "urls": []any{"https://loja-api-1.us-central1.run.app", "https://loja-api-x.a.run.app"},
		"ingress": "INGRESS_TRAFFIC_ALL", "updateTime": "2026-12-01T10:00:00Z",
		"terminalCondition": map[string]any{"type": "Ready", "state": "CONDITION_SUCCEEDED"},
		"template": map[string]any{"containers": []any{map[string]any{
			"image": "us-central1-docker.pkg.dev/" + box + "/loja/api:abc123",
			"env": []any{
				map[string]any{"name": "PUBLIC_URL", "value": "https://loja-uat.example"},
				map[string]any{"name": "DB_PASSWORD", "valueSource": map[string]any{"secretKeyRef": map[string]any{"secret": "projects/1/secrets/loja-db", "version": "latest"}}},
			}}}}}}}
	v.Data[run+"southamerica-east1/services"] = map[string]any{"services": []any{map[string]any{
		"name":              "projects/" + box + "/locations/southamerica-east1/services/handmade",
		"terminalCondition": map[string]any{"type": "Ready", "state": "CONDITION_FAILED", "message": "the image is gone"},
		// Nothing like this comes from the vendor today; if it ever does, it never shows.
		"settings": map[string]any{"rootPassword": "p4ss-kept-out", "accessToken": "tok-kept-out", "clientSecret": "cs-kept-out",
			"tokenLifetime": "3600s", "passwordPolicy": map[string]any{"minLength": 12}}}}}
	v.Data[run+"us-central1/jobs"] = map[string]any{"jobs": []any{map[string]any{
		"name": "projects/" + box + "/locations/us-central1/jobs/loja-cleanup", "labels": managed,
		"terminalCondition":      map[string]any{"state": "CONDITION_SUCCEEDED"},
		"latestCreatedExecution": map[string]any{"name": "loja-cleanup-x1", "completionTime": "2026-12-14T03:00:09Z"},
		"template":               map[string]any{"template": map[string]any{"containers": []any{map[string]any{"image": "img:1"}}}}}}}
	v.Data[scheduler+"us-central1/jobs"] = map[string]any{"jobs": []any{map[string]any{
		"name": "projects/" + box + "/locations/us-central1/jobs/loja-cleanup-daily", "schedule": "0 3 * * *", "timeZone": "Etc/UTC",
		"state": "ENABLED", "lastAttemptTime": "2026-12-14T03:00:00Z", "status": map[string]any{"code": 13, "message": "it broke"},
		"httpTarget": map[string]any{"uri": "https://run.googleapis.com/v2/projects/" + box + "/locations/us-central1/jobs/loja-cleanup:run",
			"body": "c2VjcmV0LWJvZHk=", "headers": map[string]any{"Authorization": "Bearer kept-out", "Content-Type": "application/json"}}}}}
	v.Data[registry+"us-central1/repositories"] = map[string]any{"repositories": []any{
		map[string]any{"name": "projects/" + box + "/locations/us-central1/repositories/loja", "format": "DOCKER", "sizeBytes": "1024", "labels": managed},
		map[string]any{"name": "projects/" + box + "/locations/us-central1/repositories/libs", "format": "MAVEN"}}}
	v.Data[sql] = map[string]any{"items": []any{
		map[string]any{"name": "loja-own", "state": "RUNNABLE", "databaseVersion": "POSTGRES_17", "region": "us-central1",
			"selfLink": "https://sqladmin.googleapis.com/v1/projects/" + box + "/instances/loja-own",
			"settings": map[string]any{"tier": "db-f1-micro", "activationPolicy": "ALWAYS", "userLabels": managed}},
		map[string]any{"name": "asleep", "state": "RUNNABLE", "databaseVersion": "POSTGRES_17", "region": "us-central1",
			"settings": map[string]any{"tier": "db-f1-micro", "activationPolicy": "NEVER"}}}}
	v.Data[storage] = map[string]any{"items": []any{map[string]any{"name": "loja-uat-files", "location": "US-CENTRAL1",
		"storageClass": "STANDARD", "timeCreated": "2026-11-01T00:00:00Z", "labels": managed}}}
}

func byName(t *testing.T, r cloud.Reading, name string) cloud.Resource {
	t.Helper()
	for _, res := range r.Resources {
		if res.Name == name {
			return res
		}
	}
	t.Fatalf("no resource named %s in %+v", name, r.Resources)
	return cloud.Resource{}
}

func TestTheOperatorIsAskedOnlyForTheSmallestAccess(t *testing.T) {
	v := gcptest.New(t)
	u, err := url.Parse(client(v).AuthorizeURL("the-state", "the-challenge"))
	if err != nil {
		t.Fatal(err)
	}
	asked := strings.Fields(u.Query().Get("scope"))
	if len(asked) != len(gcptest.Asked) {
		t.Fatalf("asked for %v", asked)
	}
	for i, s := range gcptest.Asked {
		if asked[i] != "https://www.googleapis.com/auth/"+s {
			t.Errorf("asked for %s, want %s", asked[i], s)
		}
	}
	for _, s := range asked {
		if strings.HasSuffix(s, "/cloud-platform") {
			t.Errorf("the full access was asked for")
		}
	}
	if q := u.Query(); q.Get("state") != "the-state" || q.Get("code_challenge") != "the-challenge" || q.Get("code_challenge_method") != "S256" {
		t.Errorf("the attempt is not protected: %v", q)
	}
}

// A project whose deletion was asked stays listed by the vendor for 30 days.
// It no longer exists for the console, so it is left out.
func TestBoxesAreListedWithTheirLabels(t *testing.T) {
	v := gcptest.New(t)
	v.Data["/cloudresourcemanager.googleapis.com/v3/projects:search"] = map[string]any{"nextPageToken": "2", "projects": []any{
		map[string]any{"name": "projects/111", "projectId": box, "displayName": "loja uat", "parent": "folders/9", "state": "ACTIVE",
			"labels": map[string]any{"aleogr-managed": "true", "aleogr-project": "loja", "aleogr-environment": "uat"}}}}
	v.Data["/cloudresourcemanager.googleapis.com/v3/projects:search?pageToken=2"] = map[string]any{"projects": []any{
		map[string]any{"name": "projects/222", "projectId": "by-hand", "parent": "organizations/5", "state": "ACTIVE"},
		map[string]any{"name": "projects/333", "projectId": "gone", "parent": "organizations/5", "state": "DELETE_REQUESTED"}}}
	boxes, err := client(v).Boxes(ctx, lent(v))
	if err != nil || len(boxes) != 2 {
		t.Fatalf("got %+v, %v", boxes, err)
	}
	a, b := boxes[0], boxes[1]
	if a.ID != box || a.Name != "loja uat" || a.Where != "folders/9" || !a.Managed || a.Status != cloud.Fine || a.Said != "ACTIVE" ||
		a.Labels["aleogr-environment"] != "uat" || !strings.Contains(a.Link, box) || a.ReadAt.IsZero() || !json.Valid(a.Properties) {
		t.Errorf("the managed box: %+v", a)
	}
	if b.ID != "by-hand" || b.Name != "by-hand" || b.Managed || b.Status != cloud.Fine || b.Labels == nil {
		t.Errorf("the box made outside: %+v", b)
	}
}

func TestEveryKindOfResourceIsReadWithItsFields(t *testing.T) {
	v := gcptest.New(t)
	fill(v)
	r, err := client(v).Resources(ctx, lent(v), box)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Resources) != 9 {
		t.Fatalf("got %d resources: %+v", len(r.Resources), r.Resources)
	}

	api := byName(t, r, "loja-api")
	if api.Kind != cloud.Service || api.VendorKind != "Cloud Run service" || api.Region != "us-central1" || !api.Managed ||
		api.Status != cloud.Fine || api.Said != "CONDITION_SUCCEEDED" || api.Labels["aleogr-component"] != "api" ||
		!strings.Contains(api.Link, "loja-api") || !strings.HasPrefix(api.ID, "projects/") {
		t.Errorf("the service: %+v", api)
	}
	fields, _ := json.Marshal(api.Fields)
	for _, want := range []string{`"version":"us-central1-docker.pkg.dev/` + box + `/loja/api:abc123"`, `"variables":["PUBLIC_URL"]`,
		`"secrets":[{"name":"DB_PASSWORD","secret":"loja-db"}]`, `"lastDeployment":"2026-12-01T10:00:00Z"`, `loja-api-1.us-central1.run.app`} {
		if !strings.Contains(string(fields), want) {
			t.Errorf("the fields of the service lack %s: %s", want, fields)
		}
	}
	if whole, _ := json.Marshal(api); strings.Contains(string(whole), "loja-uat.example") {
		t.Errorf("the value of a variable shows: %s", whole)
	} else if !strings.Contains(string(api.Properties), "INGRESS_TRAFFIC_ALL") || !strings.Contains(string(api.Properties), "PUBLIC_URL") {
		t.Errorf("the other properties were lost: %s", api.Properties)
	}

	if hand := byName(t, r, "handmade"); hand.Managed || hand.Status != cloud.NeedsAttention || hand.Region != "southamerica-east1" {
		t.Errorf("the service made outside: %+v", hand)
	}
	if job := byName(t, r, "loja-cleanup"); job.Kind != cloud.Job || !job.Managed || job.Fields["lastRun"] == nil || job.Fields["version"] != "img:1" {
		t.Errorf("the job: %+v", job)
	}
	if s := byName(t, r, "loja-cleanup-daily"); s.Kind != cloud.ScheduledJob || s.Managed || s.Status != cloud.NeedsAttention ||
		s.Fields["when"] != "0 3 * * *" || s.Fields["lastResult"] != "failed: it broke" || !strings.HasSuffix(s.Fields["runs"].(string), "loja-cleanup:run") {
		t.Errorf("the scheduled job: %+v", s)
	}
	if reg := byName(t, r, "loja"); reg.Kind != cloud.ImageRegistry || !reg.Managed || reg.Fields["sizeBytes"] != "1024" {
		t.Errorf("the image registry: %+v", reg)
	}
	if libs := byName(t, r, "libs"); libs.Kind != cloud.Other || libs.VendorKind != "Artifact Registry repository (MAVEN)" {
		t.Errorf("the other repository: %+v", libs)
	}
	if db := byName(t, r, "loja-own"); db.Kind != cloud.DatabaseInstance || !db.Managed || db.Status != cloud.Fine ||
		db.Fields["on"] != true || db.Fields["engine"] != "POSTGRES_17" || db.Fields["size"] != "db-f1-micro" {
		t.Errorf("the database: %+v", db)
	}
	if db := byName(t, r, "asleep"); db.Status != cloud.Stopped || db.Fields["on"] != false || !strings.Contains(db.Said, "NEVER") {
		t.Errorf("the stopped database: %+v", db)
	}
	if b := byName(t, r, "loja-uat-files"); b.Kind != cloud.StorageBucket || b.Region != "us-central1" || !b.Managed {
		t.Errorf("the bucket: %+v", b)
	}
	for _, res := range r.Resources {
		if res.ReadAt.IsZero() || !json.Valid(res.Properties) || res.Labels == nil || res.Fields == nil || res.Link == "" {
			t.Errorf("%s lacks a part every item has: %+v", res.Name, res)
		}
	}
}

func TestTheRegionsThatWereReadAreSaid(t *testing.T) {
	v := gcptest.New(t)
	fill(v)
	r, err := client(v).Resources(ctx, lent(v), box)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(r.Regions, " "); got != "southamerica-east1 us-central1" {
		t.Errorf("regions read: %q", got)
	}
	// A service that accepts every region at once is asked once.
	v.Wildcard[registry] = true
	v.Data[registry+"-/repositories"] = v.Data[registry+"us-central1/repositories"]
	before := v.Calls[registry+"us-central1/repositories"]
	r, err = client(v).Resources(ctx, lent(v), box)
	if err != nil || v.Calls[registry+"us-central1/repositories"] != before {
		t.Fatalf("the regions were asked one by one although all at once works (%v)", err)
	}
	if byName(t, r, "loja").Kind != cloud.ImageRegistry || !strings.Contains(strings.Join(r.Regions, " "), "every region") {
		t.Errorf("got %+v", r.Regions)
	}
}

func TestARegionThatFailsDoesNotHideTheOthers(t *testing.T) {
	v := gcptest.New(t)
	fill(v)
	v.Denied[run+"southamerica-east1/jobs"] = true
	r, err := client(v).Resources(ctx, lent(v), box)
	if err != nil {
		t.Fatal(err)
	}
	if byName(t, r, "loja-cleanup").Kind != cloud.Job {
		t.Fatal("the jobs of the other region were lost")
	}
	found := false
	for _, n := range r.NotRead {
		if n.What == "Cloud Run jobs" {
			found = true
			if n.Kind != gcp.SomeRegions || n.Why != "southamerica-east1" {
				t.Errorf("got %+v", n)
			}
		}
	}
	if !found {
		t.Errorf("the region that failed is not said: %+v", r.NotRead)
	}
}

func TestWhatAScheduledJobSendsNeverShows(t *testing.T) {
	v := gcptest.New(t)
	fill(v)
	r, err := client(v).Resources(ctx, lent(v), box)
	if err != nil {
		t.Fatal(err)
	}
	whole, _ := json.Marshal(byName(t, r, "loja-cleanup-daily"))
	for _, secret := range []string{"c2VjcmV0LWJvZHk=", "kept-out"} {
		if strings.Contains(string(whole), secret) {
			t.Errorf("%s shows: %s", secret, whole)
		}
	}
	if !strings.Contains(string(whole), `"headers":["Authorization","Content-Type"]`) {
		t.Errorf("the names of the headers were lost: %s", whole)
	}
	if !strings.Contains(string(whole), `"body":"`+cloud.Hidden+`"`) {
		t.Errorf("where the body was, nothing says a value was taken out: %s", whole)
	}
}

func TestWhereAValueWasTakenOutTheAnswerSaysSo(t *testing.T) {
	v := gcptest.New(t)
	fill(v)
	r, err := client(v).Resources(ctx, lent(v), box)
	if err != nil {
		t.Fatal(err)
	}
	api := string(byName(t, r, "loja-api").Properties)
	if !strings.Contains(api, `"name":"PUBLIC_URL","value":"`+cloud.Hidden+`"`) {
		t.Errorf("the variable does not say its value was taken out: %s", api)
	}
	// A secret is a reference, not a value: its name stays as it came.
	if !strings.Contains(api, `"secret":"projects/1/secrets/loja-db"`) {
		t.Errorf("the name of the secret was lost: %s", api)
	}
	// Whatever is named as a password, a key or a token never shows.
	hand := string(byName(t, r, "handmade").Properties)
	if strings.Contains(hand, "kept-out") {
		t.Errorf("a secret value shows: %s", hand)
	}
	for _, name := range []string{"rootPassword", "accessToken", "clientSecret"} {
		if !strings.Contains(hand, `"`+name+`":"`+cloud.Hidden+`"`) {
			t.Errorf("%s does not say its value was taken out: %s", name, hand)
		}
	}
	// What only has such a word in its name, and holds no secret, stays.
	if !strings.Contains(hand, `"tokenLifetime":"3600s"`) || !strings.Contains(hand, `"minLength":12`) {
		t.Errorf("a property that is no secret was lost: %s", hand)
	}
}

func TestWhatCouldNotBeReadIsSaidBesideWhatCould(t *testing.T) {
	v := gcptest.New(t)
	fill(v)
	v.Off["/sqladmin.googleapis.com/"] = true
	r, err := client(v).Resources(ctx, lent(v), box)
	if err != nil {
		t.Fatal(err)
	}
	if byName(t, r, "loja-api").Name == "" {
		t.Fatal("the services were not read")
	}
	said := map[string]cloud.NotRead{}
	for _, n := range r.NotRead {
		said[n.What] = n
	}
	if n := said["Cloud SQL instances"]; n.Kind != gcp.TurnedOff || !strings.Contains(n.Why, "disabled") {
		t.Errorf("the turned off service: %+v", r.NotRead)
	}
	if n := said["Secret Manager secrets"]; n.Kind != string(family.Refused) {
		t.Errorf("the secrets are not said to be left unread: %+v", r.NotRead)
	}
	if len(r.NotRead) != 2 {
		t.Errorf("got %+v", r.NotRead)
	}
}

func TestAPartThatWasNotGrantedIsNotAsked(t *testing.T) {
	v := gcptest.New(t)
	fill(v)
	access := lent(v)
	access.Granted = []string{"https://www.googleapis.com/auth/run.readonly", "https://www.googleapis.com/auth/cloud-platform.read-only"}
	r, err := client(v).Resources(ctx, access, box)
	if err != nil {
		t.Fatal(err)
	}
	if v.Calls[sql] != 0 || v.Calls[scheduler+"-/jobs"] != 0 {
		t.Errorf("a part that was not granted was asked: %v", v.Calls)
	}
	if len(r.Resources) != 6 || len(r.NotRead) != 4 {
		t.Errorf("got %d resources and %+v", len(r.Resources), r.NotRead)
	}
	reach, _ := client(v).Reach(ctx, access)
	if len(reach.Can) != 2 || !strings.Contains(reach.Sees, "Not granted") || !strings.Contains(reach.Sees, "Cloud SQL") {
		t.Errorf("reach: %+v", reach)
	}
}

func TestErrorsComeInCommonWords(t *testing.T) {
	v := gcptest.New(t)
	g := client(v)
	if _, err := g.Boxes(ctx, family.Access{Token: "made-up"}); family.KindOf(err) != family.Expired {
		t.Errorf("a token that does not work: %v", err)
	}
	if _, err := g.Resources(ctx, family.Access{Token: "made-up"}, box); family.KindOf(err) != family.Expired {
		t.Errorf("a token that does not work, reading a box: %v", err)
	}
	access := lent(v)
	for status, want := range map[int]family.Kind{http.StatusTooManyRequests: family.TooManyCalls, http.StatusForbidden: family.Refused,
		http.StatusInternalServerError: family.Unavailable} {
		v.Fail = status
		if _, err := g.Boxes(ctx, access); family.KindOf(err) != want {
			t.Errorf("status %d: %v, want %s", status, err, want)
		}
	}
	v.Fail = 0
	for _, name := range []string{"", "..", "a/b", "a?b", "-"} {
		if _, err := g.Resources(ctx, access, name); family.KindOf(err) != family.NotFound {
			t.Errorf("box %q: %v", name, err)
		}
	}
	v.Srv.Close()
	_, err := g.Boxes(ctx, access)
	if family.KindOf(err) != family.Unavailable || strings.Contains(err.Error(), "projects:search") || strings.Contains(err.Error(), access.Token) {
		t.Errorf("the vendor away: %v", err)
	}
}

func TestTheAccessIsExchangedRenewedAndTakenBack(t *testing.T) {
	v := gcptest.New(t)
	g := client(v)
	v.Codes["the-code"] = gcptest.Challenge("the-verifier")
	if _, err := g.Exchange(ctx, "the-code", "another-verifier"); family.KindOf(err) != family.Refused {
		t.Fatalf("a wrong verifier: %v", err)
	}
	access, err := g.Exchange(ctx, "the-code", "the-verifier")
	if err != nil || access.Token == "" || access.Renewal == "" || len(access.Granted) != 5 ||
		time.Until(access.TokenEnds) < 50*time.Minute || time.Until(access.TokenEnds) > time.Hour {
		t.Fatalf("got %+v, %v", access, err)
	}
	again, err := g.Renew(ctx, access.Renewal)
	if err != nil || again.Token == "" || again.Token == access.Token || again.Renewal != "" {
		t.Fatalf("renewing: %+v, %v", again, err)
	}
	if _, err := g.Renew(ctx, "made-up"); family.KindOf(err) != family.Expired {
		t.Errorf("a renewal that does not work: %v", err)
	}
	if err := g.Revoke(ctx, again.Token); err != nil || len(v.Revoked) != 1 {
		t.Fatalf("taking back: %v", err)
	}
	if _, err := g.Renew(ctx, access.Renewal); family.KindOf(err) != family.Expired {
		t.Errorf("the renewal still works after the access was taken back: %v", err)
	}
	if err := g.Revoke(ctx, "made-up"); family.KindOf(err) != family.Refused {
		t.Errorf("taking back what does not exist: %v", err)
	}
}

// What is inside an instance is read while it is on, and not asked of one
// that is stopped.
func TestTheDatabasesAndTheirUsersAreReadWhileTheInstanceIsOn(t *testing.T) {
	v := gcptest.New(t)
	fill(v)
	v.Data[sql+"/loja-own/databases"] = map[string]any{"items": []any{
		map[string]any{"name": "postgres"}, map[string]any{"name": "loja_uat_a4d2"}}}
	v.Data[sql+"/loja-own/users"] = map[string]any{"items": []any{
		map[string]any{"name": "postgres", "type": "BUILT_IN"},
		map[string]any{"name": "loja-api@aleogr-uat-loja-a4d2.iam", "type": "CLOUD_IAM_SERVICE_ACCOUNT"}}}
	reading, err := client(v).Resources(ctx, lent(v), box)
	if err != nil {
		t.Fatal(err)
	}
	on := byName(t, reading, "loja-own").Fields
	if got := fmt.Sprint(on["databases"], on["databaseUsers"]); got != "[loja_uat_a4d2] [loja-api@aleogr-uat-loja-a4d2.iam]" {
		t.Errorf("inside the instance that is on: %s", got)
	}
	stopped := byName(t, reading, "asleep").Fields
	if _, has := stopped["databases"]; has || stopped["insideUnread"] != nil {
		t.Errorf("the stopped instance was asked: %v", stopped)
	}
}

// A refusal of what is inside leaves the instance shown, with the reason.
func TestAnInstanceWhoseInsideIsRefusedIsStillShown(t *testing.T) {
	v := gcptest.New(t)
	fill(v)
	v.Denied[sql+"/loja-own/"] = true
	reading, err := client(v).Resources(ctx, lent(v), box)
	if err != nil {
		t.Fatal(err)
	}
	if f := byName(t, reading, "loja-own").Fields; f["insideUnread"] == nil || f["databases"] != nil {
		t.Errorf("fields %v", f)
	}
}
