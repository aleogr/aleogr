package server

import (
	"encoding/json"
	"strings"
	"testing"
)

const (
	padariaUat = "aleogr-uat-padaria-b5e3"
	aCommit    = "0123456789abcdef0123456789abcdef01234567"
	aDigest    = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	webImage   = "us-central1-docker.pkg.dev/" + padariaBox + "/padaria/web"
	registryAt = "/artifactregistry.googleapis.com/v1/projects/" + padariaBox + "/locations/us-central1/repositories/padaria"
	uatRun     = "/run.googleapis.com/v2/projects/" + padariaUat + "/locations/us-central1/"
	devRun     = "/run.googleapis.com/v2/projects/" + padariaBox + "/locations/us-central1/"

	promoteBody = `{"kind":"promote","input":{"owner":"operator","name":"padaria","project":"padaria","environment":"uat","from":"dev","region":"us-central1","components":[` +
		`{"name":"web","image":"` + webImage + `:` + aCommit + `"},` +
		`{"name":"cleanup","job":true,"image":"us-central1-docker.pkg.dev/` + padariaBox + `/padaria/cleanup:` + aCommit + `","now":"9999999"}]}}`
)

func aProgram(environment, image string, job bool) map[string]any {
	template := map[string]any{"revision": "r-1", "containers": []any{map[string]any{"image": image, "env": []any{map[string]any{"name": "DATABASE_NAME", "value": "x"}}}}}
	if job {
		template = map[string]any{"template": template}
	}
	return map[string]any{"labels": map[string]any{"aleogr-managed": "true", "aleogr-project": "padaria", "aleogr-environment": environment},
		"template": template, "etag": "e1", "terminalCondition": map[string]any{"state": "CONDITION_SUCCEEDED"}}
}

// promoter is a console with padaria in dev and in uat: dev runs one
// version, uat the vendor's sample.
func promoter(t *testing.T) *hosted {
	h := initializer(t)
	for environment, box := range map[string]string{"dev": padariaBox, "uat": padariaUat} {
		h.cloud.Put(crmPath+"projects/"+box, map[string]any{"projectId": box, "name": "projects/7" + map[string]string{"dev": "1", "uat": "2"}[environment],
			"parent": "organizations/1", "state": "ACTIVE",
			"labels": map[string]any{"aleogr-managed": "true", "aleogr-project": "padaria", "aleogr-environment": environment}})
	}
	for name, job := range map[string]bool{"web": false, "cleanup": true} {
		kind := map[bool]string{true: "jobs", false: "services"}[job]
		h.cloud.Put(devRun+kind+"/padaria-"+name, aProgram("dev", "us-central1-docker.pkg.dev/"+padariaBox+"/padaria/"+name+":"+aCommit, job))
		h.cloud.Put(uatRun+kind+"/padaria-"+name, aProgram("uat", "us-docker.pkg.dev/cloudrun/container/hello", job))
		h.cloud.Put(registryAt+"/packages/"+name+"/tags/"+aCommit, map[string]any{
			"version": "projects/" + padariaBox + "/locations/us-central1/repositories/padaria/packages/" + name + "/versions/" + aDigest})
	}
	return h
}

func TestThePlanOfAPromotionShowsEachVersion(t *testing.T) {
	h := newHosted(t)
	code, body := h.send("POST", TasksPath+"/plan", promoteBody)
	var plan struct {
		Name, Environment, Cost string
		Before                  []struct{ What, Where, Cost string }
		Steps                   []string
	}
	if code != 200 || json.Unmarshal([]byte(body), &plan) != nil {
		t.Fatalf("plan: %d %s", code, body)
	}
	if plan.Name != "Promote from dev" || plan.Environment != "uat" || plan.Cost != "No cost" || len(plan.Before) != 3 || len(plan.Steps) != 6 {
		t.Fatalf("plan = %+v", plan)
	}
	if !strings.Contains(plan.Before[1].What, "the version 0123456,") || !strings.HasSuffix(plan.Before[1].What, "It has no version now") ||
		!strings.HasSuffix(plan.Before[2].What, "It takes the place of 9999999. The job is not started") {
		t.Errorf("before = %+v", plan.Before)
	}
	// From another region the vendor may charge: that is not "No cost".
	if code, body := h.send("POST", TasksPath+"/plan", strings.Replace(promoteBody, `"region":"us-central1"`, `"region":"southamerica-east1"`, 1)); code != 200 || !strings.Contains(body, "Not priced") {
		t.Errorf("from another region: %d %s", code, body)
	}
	for _, bad := range []string{
		strings.Replace(promoteBody, webImage+":"+aCommit, "us-docker.pkg.dev/cloudrun/container/hello", 1),
		strings.Replace(promoteBody, `"from":"dev"`, `"from":"uat"`, 1),
		strings.Replace(promoteBody, `"cleanup"`, `"web"`, 1),
		strings.Replace(promoteBody, `"9999999"`, `"<b>"`, 1),
		`{"kind":"promote","input":{"owner":"operator","name":"padaria","project":"padaria","environment":"uat","from":"dev","region":"us-central1","components":[]}}`,
	} {
		if code, body := h.send("POST", TasksPath+"/plan", bad); code != 400 {
			t.Errorf("accepted %s: %d %s", bad, code, body)
		}
	}
}

func TestAVersionIsPromotedByItsExactDigest(t *testing.T) {
	h := promoter(t)
	if done := h.startTask(promoteBody); done.State != "done" {
		t.Fatalf("the task: %+v", done)
	}
	web := h.cloud.Made(uatRun + "services/padaria-web")
	kept := said(t, web)
	if !strings.Contains(kept, webImage+"@"+aDigest) || !strings.Contains(kept, `"aleogr-version":"`+aCommit+`"`) || !strings.Contains(kept, "DATABASE_NAME") {
		t.Errorf("web = %s", kept)
	}
	if strings.Contains(kept, "r-1") {
		t.Error("the name of the old revision was sent back")
	}
	if job := said(t, h.cloud.Made(uatRun+"jobs/padaria-cleanup")); !strings.Contains(job, "/padaria/cleanup@"+aDigest) {
		t.Errorf("cleanup = %s", job)
	}
	policy := said(t, h.cloud.Made(registryAt+":policy"))
	if !strings.Contains(policy, "roles/artifactregistry.reader") || !strings.Contains(policy, "service-72@serverless-robot-prod.iam.gserviceaccount.com") {
		t.Errorf("who reads the registry: %s", policy)
	}
	for _, w := range h.cloud.Writes {
		if strings.Contains(w, "PATCH "+devRun) || strings.Contains(w, ":run") {
			t.Errorf("not to be touched: %s", w)
		}
	}
	// Once more: everything is there, and nothing is changed.
	before := len(h.cloud.Writes)
	if done := h.startTask(promoteBody); done.State != "done" {
		t.Fatalf("the second time: %+v", done)
	}
	if again := h.cloud.Writes[before:]; len(again) != 0 {
		t.Errorf("changed again: %v", again)
	}
}

func TestAPromotionStopsBeforeAnythingIsChanged(t *testing.T) {
	for name, c := range map[string]struct {
		body   string
		change func(h *hosted)
		says   string
	}{
		"another version runs there now": {promoteBody, func(h *hosted) {
			h.cloud.Put(devRun+"services/padaria-web", aProgram("dev", webImage+":"+strings.Repeat("b", 40), false))
		}, "runs another version in dev"},
		"the image was erased": {promoteBody, func(h *hosted) {
			h.cloud.Forget(func(at string) bool { return strings.Contains(at, "/tags/") })
		}, ""},
		"it does not receive from there": {strings.Replace(promoteBody, `"environment":"uat"`, `"environment":"prd"`, 1), nil, "does not say that prd receives its versions from dev"},
		"its own confirmation":           {strings.NewReplacer(`"environment":"uat"`, `"environment":"prd"`, `"from":"dev"`, `"from":"uat"`, `"region":"us-central1"`, `"region":"southamerica-east1"`).Replace(promoteBody), nil, "asks for its own confirmation"},
		"a kind that changed":            {strings.Replace(promoteBody, `"job":true,`, "", 1), nil, "no longer has the component cleanup"},
		"a box of another project": {strings.Replace(promoteBody, webImage, "us-central1-docker.pkg.dev/another-box-a1b2/padaria/web", 1), nil,
			"not in a box of this project"},
	} {
		h := promoter(t)
		if c.change != nil {
			c.change(h)
		}
		before := len(h.cloud.Writes)
		done := h.startTask(c.body)
		if done.State == "done" || !strings.Contains(said(t, done), c.says) {
			t.Errorf("%s: %+v", name, done)
		}
		if len(h.cloud.Writes) != before {
			t.Errorf("%s: changed %v", name, h.cloud.Writes[before:])
		}
	}
}

// A program the vendor could not bring up stops the task with its reason;
// "Continue" sends the version once more.
func TestAVersionThatDoesNotComeUpIsSaidAndSentAgain(t *testing.T) {
	h := promoter(t)
	bad := aProgram("uat", webImage+"@"+aDigest, false)
	bad["labels"].(map[string]any)["aleogr-version"] = aCommit
	bad["terminalCondition"] = map[string]any{"state": "CONDITION_FAILED", "message": "the container did not listen"}
	h.cloud.Put(uatRun+"services/padaria-web", bad)
	done := h.startTask(promoteBody)
	if done.State == "done" || !strings.Contains(said(t, done), "the container did not listen") {
		t.Fatalf("the task: %+v", done)
	}
	before := len(h.cloud.Writes)
	if code, body := h.send("POST", TasksPath+"/"+done.ID+"/continue", ""); code/100 != 2 {
		t.Fatalf("continue: %d %s", code, body)
	}
	h.run()
	if again := strings.Join(h.cloud.Writes[before:], "\n"); !strings.Contains(again, "PATCH "+uatRun+"services/padaria-web") {
		t.Errorf("not sent again: %s", again)
	}
}
