package server

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/cloud/gcp/gcptest"
)

const launchBox = "aleogr-prd-padaria-a4d2"

var launchRun = "/run.googleapis.com/v2/projects/" + launchBox + "/locations/us-central1/services/"

// The example's third environment is the one of a launch: open, on a
// domain of its own, one instance for each service.
func boxOfLaunch(most int) string {
	ceiling := ""
	if most > 0 {
		ceiling = fmt.Sprintf(`"instances":%d,`, most)
	}
	return strings.Replace(strings.Replace(initializeBody, `"environment":"dev"`, `"environment":"prd"`, 1), `"input":{`, `"input":{"from":"uat",`+ceiling, 1)
}

// toLaunch is the project with its prd and, unless asked, no database.
func toLaunch(t *testing.T, database bool) *hosted {
	h := cloudWriter(t)
	h.writer.Writes, h.writer.Mirror = true, h.vendor
	h.connect()
	h.raiseForTask()
	return initializerWith(t, h, func(file map[string]any) {
		prd := file["environments"].([]any)[2].(map[string]any)
		prd["region"] = "us-central1"
		prd["address"].(map[string]any)["domain"] = "padaria.com.br"
		if database {
			return
		}
		for _, c := range file["components"].([]any) {
			if c := c.(map[string]any); c["database"] != nil {
				c["database"] = "none"
			}
		}
	})
}

func ceiling(v *gcptest.Vendor, service string) string {
	scaling, _ := v.Made(launchRun + service)["scaling"].(map[string]any)
	return fmt.Sprint(scaling["maxInstanceCount"])
}

func TestTheBoxOfALaunchGivesEachServiceItsCeiling(t *testing.T) {
	h := toLaunch(t, false)
	code, body := h.send("POST", TasksPath+"/plan", boxOfLaunch(1))
	var plan struct {
		Cost   string
		Before []struct{ What string }
	}
	if code != 200 || json.Unmarshal([]byte(body), &plan) != nil {
		t.Fatalf("plan: %d %s", code, body)
	}
	with := 0
	for _, line := range plan.Before {
		if strings.Contains(line.What, "1 instance at most") {
			with++
		}
		if strings.HasPrefix(line.What, "Address ") || strings.HasPrefix(line.What, "Door ") {
			t.Errorf("the address comes in another part: %s", line.What)
		}
	}
	if with != 4 {
		t.Errorf("%d services said with their ceiling: %+v", with, plan.Before)
	}
	if done := h.startTask(boxOfLaunch(1)); done.State != "done" {
		t.Fatalf("the task: %+v", done)
	}
	for _, s := range []string{"padaria-web", "padaria-api", "padaria-worker", "padaria-help"} {
		if got := ceiling(h.cloud, s); got != "1" {
			t.Errorf("the ceiling of %s: %s", s, got)
		}
	}
}

func TestACeilingThatIsNotTheOneOfTheFileStops(t *testing.T) {
	for _, most := range []int{0, 2} {
		h := toLaunch(t, false)
		if done := h.startTask(boxOfLaunch(most)); done.State == "done" || len(h.cloud.Writes) != 0 {
			t.Errorf("%d instances: %+v, wrote %v", most, done, h.cloud.Writes)
		}
	}
	if code, body := newHosted(t).send("POST", TasksPath+"/plan", boxOfLaunch(9)); code == 200 {
		t.Errorf("accepted: %s", body)
	}
}

// An open environment whose programs use a database of its own would be
// born without it: the console does not make one yet.
func TestALaunchWithADatabaseOfItsOwnIsRefusedBeforeAnythingIsMade(t *testing.T) {
	h := toLaunch(t, true)
	done := h.startTask(boxOfLaunch(1))
	if said, _ := json.Marshal(done); done.State == "done" || !strings.Contains(string(said), "database instance of its own") || len(h.cloud.Writes) != 0 {
		t.Errorf("%s, wrote %v", said, h.cloud.Writes)
	}
}

// A component that comes after the launch has the same ceiling.
func TestANewServiceOfAnOpenEnvironmentGetsTheCeiling(t *testing.T) {
	h := toLaunch(t, false)
	if done := h.startTask(boxOfLaunch(1)); done.State != "done" {
		t.Fatalf("the task: %+v", done)
	}
	h.cloud.Forget(func(at string) bool { return strings.HasPrefix(at, launchRun+"padaria-worker") })
	code, body, _ := h.call("GET", ChangesPath+"?owner=operator&name=padaria&project=padaria&environment=prd")
	var got struct{ Has json.RawMessage }
	if code != 200 || json.Unmarshal([]byte(body), &got) != nil || !strings.Contains(string(got.Has), `"instances":1`) {
		t.Fatalf("%d %s", code, body)
	}
	if done := h.startTask(strings.Replace(applyBody(string(got.Has)), `"environment":"dev"`, `"environment":"prd"`, 1)); done.State != "done" {
		t.Fatalf("%+v", done)
	}
	if got := ceiling(h.cloud, "padaria-worker"); got != "1" {
		t.Errorf("the ceiling: %s", got)
	}
}
