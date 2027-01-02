package server

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/aleogr/aleogr/api/internal/cloud"
)

const startJob = "/cloudscheduler.googleapis.com/v1/projects/" + sharedBox + "/locations/us-central1/jobs/aleogr-shared-start"

func startBody(input string) string { return `{"kind":"automatic start","input":` + input + `}` }

// startPlan asks what the automatic start would do: what each line costs
// now and after, and the totals.
func (h *hosted) startPlan(input string) (int, string, []string) {
	h.t.Helper()
	code, body := h.send("POST", TasksPath+"/plan", startBody(input))
	var p struct {
		Name, Cost string
		Before     []struct{ What, Now, Cost string }
	}
	if code == 200 && json.Unmarshal([]byte(body), &p) != nil {
		h.t.Fatalf("the plan: %s", body)
	}
	said := []string{p.Name + " | " + p.Cost}
	for _, l := range p.Before {
		said = append(said, l.What+" | "+l.Now+" | "+l.Cost)
	}
	return code, body, said
}

func TestTheAutomaticStartShowsTheCostOfAMonthNowAndAfter(t *testing.T) {
	h := cloudWriter(t)
	for name, c := range map[string]struct {
		input string
		want  []string
	}{
		"the third schedule, free": {`{"on":true,"days":[1,2,3,4,5],"time":"08:00","has":"","schedules":2}`, []string{
			"Turn the shared instance on by itself | About US$4.89 a month",
			"Hours on, 14 on each day chosen | Only when you turn it on | About US$3.19, for 304 hours",
			"The schedule that turns it on: Mon, Tue, Wed, Thu, Fri at 8:00 AM, São Paulo time | None | US$0.00: 3 schedules are free, and this is number 3",
			"The disk | US$1.70 | US$1.70",
			"Total | US$1.70, plus the hours you turn it on | About US$4.89",
		}},
		"the fourth schedule is charged, and half hours count": {`{"on":true,"days":[0],"time":"21:30","has":"","schedules":3}`, []string{
			"Turn the shared instance on by itself | About US$1.82 a month",
			"Hours on, 0.5 on each day chosen | Only when you turn it on | About US$0.02, for 2 hours",
			"The schedule that turns it on: Sun at 9:30 PM, São Paulo time | None | US$0.10: 3 schedules are free, and there are 3 already",
			"The disk | US$1.70 | US$1.70",
			"Total | US$1.70, plus the hours you turn it on | About US$1.82",
		}},
		"schedules that could not be counted are said": {`{"on":true,"days":[6,0,1,2,3,4,5],"time":"12:00","has":""}`, []string{
			"Turn the shared instance on by itself | About US$4.99 a month",
			"Hours on, 10 on each day chosen | Only when you turn it on | About US$3.19, for 304 hours",
			"The schedule that turns it on: every day at 12:00 PM, São Paulo time | None | Up to US$0.10: 3 schedules are free, and how many there are could not be read",
			"The disk | US$1.70 | US$1.70",
			"Total | US$1.70, plus the hours you turn it on | About US$4.99",
		}},
		"another time": {`{"on":true,"days":[1],"time":"20:00","has":"0 12 * * *","schedules":2}`, []string{
			"Change when the shared instance turns on by itself | About US$1.79 a month",
			"Hours on, 2 on each day chosen | About US$3.19, for 304 hours | About US$0.09, for 9 hours",
			"The schedule that turns it on: Mon at 8:00 PM, São Paulo time | US$0.00 | US$0.00: 3 schedules are free, and this is number 3",
			"The disk | US$1.70 | US$1.70",
			"Total | About US$4.89 | About US$1.79",
		}},
		"off": {`{"on":false,"has":"0 8 * * 1,2,3,4,5","schedules":2}`, []string{
			"Stop turning the shared instance on by itself | US$1.70 a month, plus the hours you turn it on",
			"Hours on | About US$3.19, for 304 hours | Only when you turn it on",
			"The schedule that turns it on | US$0.00 | Removed",
			"The disk | US$1.70 | US$1.70",
			"Total | About US$4.89 | US$1.70, plus the hours you turn it on",
		}},
		"off, of one made with another schedule": {`{"on":false,"has":"*/5 * * * *","schedules":2}`, []string{
			"Stop turning the shared instance on by itself | US$1.70 a month, plus the hours you turn it on",
			"Hours on | Not known: its schedule is */5 * * * * | Only when you turn it on",
			"The schedule that turns it on | US$0.00 | Removed",
			"The disk | US$1.70 | US$1.70",
			"Total | Not known | US$1.70, plus the hours you turn it on",
		}},
	} {
		code, body, said := h.startPlan(c.input)
		if code != 200 || strings.Join(said, "\n") != strings.Join(c.want, "\n") {
			t.Errorf("%s: %d\n%s\nwanted\n%s\n(%s)", name, code, strings.Join(said, "\n"), strings.Join(c.want, "\n"), body)
		}
	}
}

func TestAnAutomaticStartThatCannotBeIsRefusedBeforeItStarts(t *testing.T) {
	h := cloudWriter(t)
	for input, why := range map[string]string{
		`{"on":true,"days":[],"time":"08:00"}`:                          "at least one day",
		`{"on":true,"days":[7],"time":"08:00"}`:                         "day of the week",
		`{"on":true,"days":[1,1],"time":"08:00"}`:                       "day of the week",
		`{"on":true,"days":[1],"time":"8h"}`:                            "time",
		`{"on":true,"days":[1],"time":"24:00"}`:                         "time",
		`{"on":true,"days":[1],"time":"22:00"}`:                         "before 10:00 PM",
		`{"on":true,"days":[1],"time":"23:10"}`:                         "before 10:00 PM",
		`{"on":true,"days":[1],"time":"08:00","has":"0 8 * * 1"}`:       "already",
		`{"on":false,"has":""}`:                                         "already off",
		`{"on":true,"days":[1],"time":"08:00","has":"","schedules":-1}`: "schedules",
	} {
		if code, body, _ := h.startPlan(input); code != http.StatusBadRequest || !strings.Contains(body, why) {
			t.Errorf("%s: %d %s", input, code, body)
		}
	}
}

func TestTheAutomaticStartIsMadeChangedAndTakenAway(t *testing.T) {
	h := cloudWriter(t)
	if done := h.startTask(platformBody); done.State != "done" {
		t.Fatalf("creating: %+v", done)
	}
	policy := func() any { return h.cloud.Made(sharedSQL)["settings"].(map[string]any)["activationPolicy"] }
	was := policy()
	before := len(h.cloud.Writes)
	done := h.startTask(startBody(`{"on":true,"days":[5,1,3],"time":"08:05","has":"","schedules":1}`))
	if done.State != "done" || done.Name != "Turn the shared instance on by itself" {
		t.Fatalf("turning it on: %+v", done)
	}
	job := h.cloud.Made(startJob)
	target, _ := job["httpTarget"].(map[string]any)
	body, _ := base64.StdEncoding.DecodeString(target["body"].(string))
	if job["schedule"] != "5 8 * * 1,3,5" || job["timeZone"] != "America/Sao_Paulo" || target["httpMethod"] != "PATCH" ||
		string(body) != `{"settings":{"activationPolicy":"ALWAYS"}}` ||
		target["uri"] != "https://sqladmin.googleapis.com/v1/projects/"+sharedBox+"/instances/aleogr-shared-us-central1" {
		t.Fatalf("the schedule: %v, body %s", job, body)
	}
	// It acts as the account of the shutdown, which may already do this: no
	// permission is given, and the instance itself is not touched.
	if who := target["oauthToken"].(map[string]any)["serviceAccountEmail"]; who != "aleogr-shared-stop@"+sharedBox+".iam.gserviceaccount.com" {
		t.Fatalf("acts as %v", who)
	}
	if wrote := h.cloud.Writes[before:]; len(wrote) != 1 || policy() != was {
		t.Fatalf("it wrote %v, policy %v", wrote, policy())
	}
	shown := ""
	for _, res := range h.readCloud().Projects[0].Environments[0].Shared {
		if res.Name == "aleogr-shared-start" && res.Kind == cloud.ScheduledJob && res.Managed {
			shown, _ = res.Fields["when"].(string)
		}
	}
	if shown != "5 8 * * 1,3,5" {
		t.Fatalf("the reading shows %q", shown)
	}

	// Made from a screen that showed something else: nothing is changed.
	old := h.startTask(startBody(`{"on":false,"has":"0 8 * * 1","schedules":1}`))
	if old.State != "stopped" || !strings.Contains(old.Steps[0].Detail, "is not as the screen showed") || h.cloud.Made(startJob) == nil {
		t.Fatalf("from an old screen: %+v", old)
	}
	h.giveUp(old.ID)

	if done := h.startTask(startBody(`{"on":true,"days":[0,1,2,3,4,5,6],"time":"09:00","has":"5 8 * * 1,3,5","schedules":1}`)); done.State != "done" || h.cloud.Made(startJob)["schedule"] != "0 9 * * *" {
		t.Fatalf("changing: %+v, %v", done, h.cloud.Made(startJob))
	}
	if done := h.startTask(startBody(`{"on":false,"has":"0 9 * * *","schedules":1}`)); done.State != "done" || h.cloud.Made(startJob) != nil {
		t.Fatalf("turning it off: %+v, %v", done, h.cloud.Made(startJob))
	}
	if h.cloud.Made("/cloudscheduler.googleapis.com/v1/projects/"+sharedBox+"/locations/us-central1/jobs/aleogr-shared-stop") == nil {
		t.Fatal("the shutdown went with the start")
	}
}

func TestAScheduleMadeOutsideWithThatNameIsNotTouched(t *testing.T) {
	h := cloudWriter(t)
	if done := h.startTask(platformBody); done.State != "done" {
		t.Fatalf("creating: %+v", done)
	}
	h.cloud.Put(startJob, map[string]any{"name": strings.TrimPrefix(startJob, "/cloudscheduler.googleapis.com/v1/"),
		"description": "mine", "schedule": "0 7 * * *", "timeZone": "Etc/UTC", "state": "ENABLED"})
	got := h.startTask(startBody(`{"on":true,"days":[1],"time":"08:00","has":"","schedules":1}`))
	if got.State != "stopped" || h.cloud.Made(startJob)["schedule"] != "0 7 * * *" {
		t.Fatalf("one made outside: %+v, %v", got, h.cloud.Made(startJob))
	}
}

func TestTheAutomaticStartWithoutAPlatformSaysSo(t *testing.T) {
	h := cloudWriter(t)
	got := h.startTask(startBody(`{"on":true,"days":[1],"time":"08:00","has":"","schedules":0}`))
	if got.State != "stopped" || !strings.Contains(got.Steps[0].Detail, "not created yet") || len(h.cloud.Writes) != 0 {
		t.Fatalf("with no platform: %+v", got)
	}
}

func TestTheAutomaticStartReadsTheSchedulesOfItsOwnRegion(t *testing.T) {
	h := cloudWriter(t)
	if done := h.startTask(platformBody); done.State != "done" {
		t.Fatalf("creating: %+v", done)
	}
	in := func(region string) string {
		return "GET /cloudscheduler.googleapis.com/v1/projects/" + sharedBox + "/locations/" + region + "/jobs"
	}
	// With the schedules unread, what is there is not known: nothing is made.
	h.cloud.Refuse[in("us-central1")] = http.StatusForbidden
	body := startBody(`{"on":true,"days":[1],"time":"08:00","has":"","schedules":1}`)
	got := h.startTask(body)
	if got.State != "stopped" || h.cloud.Made(startJob) != nil {
		t.Fatalf("with its region unread: %+v", got)
	}
	h.giveUp(got.ID)
	delete(h.cloud.Refuse, in("us-central1"))
	h.cloud.Refuse[in("southamerica-east1")] = http.StatusServiceUnavailable
	if got := h.startTask(body); got.State != "done" {
		t.Fatalf("with another region unread: %+v", got)
	}
}
