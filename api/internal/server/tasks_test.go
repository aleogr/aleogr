package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/aleogr/aleogr/api/internal/own/owntest"
)

type taskAnswer struct {
	ID, Kind, Name, State, Reason string
	At, Continued                 int
	Started                       time.Time
	Ended                         *time.Time
	Steps                         []struct {
		Name, Vendor, State, Detail string
		Started, Ended              *time.Time
	}
}

type tasksAnswer struct {
	Tasks            []taskAnswer
	Running, NeedYou int
	Kept             string
	More             bool
}

// send asks the service with a body, as the screen does.
func (h *hosted) send(method, path, body string) (int, string) {
	h.t.Helper()
	req, _ := http.NewRequest(method, h.srv.URL+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res, err := h.browser.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer res.Body.Close()
	var b bytes.Buffer
	_, _ = b.ReadFrom(res.Body)
	return res.StatusCode, b.String()
}

func (h *hosted) startTest(input string) taskAnswer {
	h.t.Helper()
	code, body := h.send("POST", TasksPath, `{"kind":"test","input":`+input+`}`)
	var t taskAnswer
	if code != http.StatusCreated || json.Unmarshal([]byte(body), &t) != nil || t.ID == "" {
		h.t.Fatalf("starting: %d %s", code, body)
	}
	return t
}

func (h *hosted) task(id string) taskAnswer {
	h.t.Helper()
	code, body, _ := h.call("GET", TasksPath+"/"+id)
	var t taskAnswer
	if code != 200 || json.Unmarshal([]byte(body), &t) != nil {
		h.t.Fatalf("the task: %d %s", code, body)
	}
	return t
}

func (h *hosted) tasks() tasksAnswer {
	h.t.Helper()
	code, body, _ := h.call("GET", TasksPath)
	var a tasksAnswer
	if code != 200 || json.Unmarshal([]byte(body), &a) != nil {
		h.t.Fatalf("the tasks: %d %s", code, body)
	}
	return a
}

// queue makes the calls the queue holds, as the queue would: with no
// session and no cookie. It returns how many it made and the statuses.
func (h *hosted) queue() []int {
	h.t.Helper()
	var statuses []int
	for _, call := range h.own.Take() {
		res, err := http.Post(call.URL, "application/json", bytes.NewReader(call.Body))
		if err != nil {
			h.t.Fatal(err)
		}
		res.Body.Close()
		statuses = append(statuses, res.StatusCode)
	}
	return statuses
}

// run makes the queue's calls until it is empty, moving the clock past
// what each waiting step asked for.
func (h *hosted) run() {
	h.t.Helper()
	for n := 0; n < 80; n++ {
		if len(h.queue()) == 0 {
			return
		}
		h.now = h.now.Add(time.Minute)
	}
	h.t.Fatal("the queue never emptied")
}

func TestATaskGoesOnWithoutTheBrowser(t *testing.T) {
	h := newHosted(t)
	h.connect()
	if a := h.tasks(); len(a.Tasks) != 0 || a.Kept != "notebook" || a.Running != 0 {
		t.Fatalf("before the first task: %+v", a)
	}
	started := h.startTest(`{"steps":2,"seconds":30}`)
	if started.State != "running" || len(started.Steps) != 3 || started.Steps[0].Vendor != "github" {
		t.Fatalf("started as %+v", started)
	}
	if a := h.tasks(); a.Running != 1 || a.NeedYou != 0 || len(a.Tasks) != 1 {
		t.Fatalf("while it runs: %+v", a)
	}

	// The browser goes away: the session's cookies are not sent by the
	// queue, and the task goes on all the same.
	before := len(h.vendor.Calls)
	h.run()
	done := h.task(started.ID)
	if done.State != "done" || done.Ended == nil {
		t.Fatalf("ended as %+v", done)
	}
	for i, s := range done.Steps {
		if s.State != "done" || s.Started == nil || s.Ended == nil {
			t.Errorf("step %d: %+v", i, s)
		}
	}
	if len(h.vendor.Calls) == before {
		t.Error("the first step did not read the vendor with the access the task took")
	}
	if a := h.tasks(); a.Running != 0 || a.Tasks[0].State != "done" {
		t.Fatalf("after it ended: %+v", a)
	}
}

func TestAWaitingStepWaitsForItsTime(t *testing.T) {
	h := newHosted(t)
	h.connect()
	started := h.startTest(`{"steps":1,"seconds":120}`)
	h.queue() // reads the account
	h.queue() // starts waiting
	if got := h.task(started.ID); got.At != 1 || got.Steps[1].State != "running" {
		t.Fatalf("while waiting: %+v", got)
	}
	// Called before its time, it asks to be called again.
	h.now = h.now.Add(30 * time.Second)
	h.queue()
	if got := h.task(started.ID); got.State != "running" {
		t.Fatalf("called early: %+v", got)
	}
	h.now = h.now.Add(2 * time.Minute)
	h.queue()
	if got := h.task(started.ID); got.State != "done" {
		t.Fatalf("after its time: %+v", got)
	}
}

func TestATaskThatStopsIsContinuedFromTheScreen(t *testing.T) {
	h := newHosted(t)
	h.connect()
	started := h.startTest(`{"steps":3,"seconds":0,"stop":2}`)
	h.run()
	stopped := h.task(started.ID)
	if stopped.State != "stopped" || stopped.At != 2 || stopped.Steps[2].State != "stopped" || !strings.Contains(stopped.Steps[2].Detail, "on purpose") || stopped.Reason == "" {
		t.Fatalf("stopped as %+v", stopped)
	}
	if a := h.tasks(); a.NeedYou != 1 || a.Running != 0 {
		t.Fatalf("the list: %+v", a)
	}
	if code, body := h.send("POST", TasksPath+"/"+started.ID+"/continue", ""); code != 200 {
		t.Fatalf("continuing: %d %s", code, body)
	}
	h.run()
	done := h.task(started.ID)
	if done.State != "done" || done.Continued != 1 || done.Steps[2].Detail != "" {
		t.Fatalf("after continuing: %+v", done)
	}
	if code, _ := h.send("POST", TasksPath+"/"+started.ID+"/continue", ""); code != http.StatusConflict {
		t.Errorf("continuing a task that is done: %d", code)
	}
}

func TestTheNotebookKeepsTheAccessSealedAndWithoutItsRenewal(t *testing.T) {
	h := newHosted(t)
	h.connect()
	started := h.startTest(`{"steps":1,"seconds":0}`)
	raw := h.own.Raw()
	for token := range h.vendor.Tokens {
		if strings.Contains(raw, token) {
			t.Fatal("the notebook holds an access in the clear")
		}
	}
	for renewal := range h.vendor.Renewals {
		if strings.Contains(raw, renewal) {
			t.Fatal("the notebook holds a renewal in the clear")
		}
	}
	entry, _, err := h.vendors.Notebook.Get(t.Context(), started.ID)
	if err != nil || entry.Access == "" {
		t.Fatalf("the entry: %+v, %v", entry, err)
	}
	var carried map[string]struct {
		T, R string
	}
	if err := h.vendors.Sealer.Open("task access", entry.Access, &carried); err != nil {
		t.Fatal(err)
	}
	if carried["github"].T == "" || carried["github"].R != "" {
		t.Fatalf("the task carries %+v: it must hold the access and not what renews it", carried)
	}
	_, body, _ := h.call("GET", TasksPath+"/"+started.ID)
	if strings.Contains(body, entry.Access) || strings.Contains(body, `"access"`) || strings.Contains(body, `"input"`) {
		t.Fatalf("the screen receives %s", body)
	}
	h.run()
	if entry, _, _ := h.vendors.Notebook.Get(t.Context(), started.ID); entry.Access != "" {
		t.Error("a task that ended still holds its access in the notebook")
	}
}

func TestAnAccessCloseToItsEndIsRenewedBeforeTheTaskTakesIt(t *testing.T) {
	h := newHosted(t)
	h.connect()
	// The access lasts eight hours; twenty minutes before its end it is
	// too short for a task.
	h.now = h.now.Add(7*time.Hour + 40*time.Minute)
	old := h.cookie(githubCookie).Value
	started := h.startTest(`{"steps":1,"seconds":0}`)
	if h.cookie(githubCookie).Value == old {
		t.Fatal("the access was not renewed in the browser before the task took it")
	}
	h.run()
	if done := h.task(started.ID); done.State != "done" {
		t.Fatalf("ended as %+v", done)
	}
	// The browser's own connection still works after the task.
	if code, _, _ := h.call("GET", RepositoriesPath); code != 200 {
		t.Errorf("reading the repositories after the task: %d", code)
	}
}

func TestWithoutTheConnectionATaskDoesNotStart(t *testing.T) {
	h := newHosted(t)
	code, body := h.send("POST", TasksPath, `{"kind":"test","input":{"steps":1,"seconds":0}}`)
	var e struct{ Error string }
	_ = json.Unmarshal([]byte(body), &e)
	if code != http.StatusConflict || e.Error != "not connected" {
		t.Fatalf("got %d %s", code, body)
	}
	if a := h.tasks(); len(a.Tasks) != 0 {
		t.Fatalf("a task was written: %+v", a)
	}
}

func TestWhatIsNotATaskIsRefused(t *testing.T) {
	h := newHosted(t)
	h.connect()
	for _, body := range []string{`{"kind":"other","input":{}}`, `{"kind":"test","input":{"steps":99}}`, `not json`} {
		if code, answer := h.send("POST", TasksPath, body); code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", body, code, answer)
		}
	}
	if code, _, _ := h.call("GET", TasksPath+"/none"); code != http.StatusNotFound {
		t.Errorf("a task that is not there: %d", code)
	}
	if len(h.own.Take()) != 0 {
		t.Error("the queue was asked")
	}
}

func TestTheQueuesDoorOpensOnlyToWhatTheServiceSealed(t *testing.T) {
	h := newHosted(t)
	h.connect()
	started := h.startTest(`{"steps":1,"seconds":0}`)
	for _, body := range []string{``, `{}`, `{"wake":"made up"}`, `{"wake":"` + h.cookie(githubCookie).Value + `"}`} {
		res, err := http.Post(h.srv.URL+WakePath, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusForbidden {
			t.Errorf("%q: %d", body, res.StatusCode)
		}
	}
	if got := h.task(started.ID); got.Steps[0].State != "to come" {
		t.Fatalf("a call that was not sealed moved the task: %+v", got)
	}
	// Without a session nothing else of the tasks answers.
	res, _ := http.Get(h.srv.URL + TasksPath)
	res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized {
		t.Errorf("the list without a session: %d", res.StatusCode)
	}
	// The same call twice: the second finds nothing to do.
	calls := h.own.Take()
	for range 2 {
		res, _ := http.Post(calls[0].URL, "application/json", bytes.NewReader(calls[0].Body))
		res.Body.Close()
		if res.StatusCode != http.StatusNoContent {
			t.Errorf("the queue's call: %d", res.StatusCode)
		}
	}
}

func TestErasingTheNotebookLosesNothingAboutTheProjects(t *testing.T) {
	h := newHosted(t)
	h.connect()
	h.startTest(`{"steps":2,"seconds":0}`)
	h.queue()
	_, before, _ := h.call("GET", ProjectsPath)
	h.own.Erase()
	if a := h.tasks(); len(a.Tasks) != 0 || a.Running != 0 {
		t.Fatalf("after erasing: %+v", a)
	}
	for _, status := range h.queue() {
		if status != http.StatusNoContent {
			t.Errorf("a call for a task that was erased: %d", status)
		}
	}
	if code, after, _ := h.call("GET", ProjectsPath); code != 200 || after != before {
		t.Errorf("the projects changed with the notebook erased: %d", code)
	}
}

func TestANotebookThatDoesNotAnswerIsSaid(t *testing.T) {
	h := newHosted(t)
	h.connect()
	h.own.Down = true
	code, body, _ := h.call("GET", TasksPath)
	var e struct{ Error string }
	_ = json.Unmarshal([]byte(body), &e)
	if code != http.StatusFailedDependency || e.Error != "notebook unavailable" {
		t.Fatalf("got %d %s", code, body)
	}
	if code, _ := h.send("POST", TasksPath, `{"kind":"test","input":{"steps":1,"seconds":0}}`); code != http.StatusFailedDependency {
		t.Errorf("starting with the notebook down: %d", code)
	}
}

func TestWithoutANotebookTheServiceKeepsTasksInMemory(t *testing.T) {
	h := newHosted(t)
	h.vendors.Notebook, h.vendors.Queue = nil, nil
	h.mux.Handle("/api/plain/", http.StripPrefix("/api/plain", New(nil, h.signIn, h.vendors)))
	code, body, _ := h.call("GET", "/api/plain"+TasksPath)
	var a tasksAnswer
	if code != 200 || json.Unmarshal([]byte(body), &a) != nil || a.Kept != "memory" {
		t.Fatalf("got %d %s", code, body)
	}
	_ = owntest.Project
}

func TestASecondTaskOnTheSameEnvironmentSaysWhichOneHoldsIt(t *testing.T) {
	h := initializer(t)
	code, body := h.send("POST", TasksPath, initializeBody)
	var first taskAnswer
	if code != http.StatusCreated || json.Unmarshal([]byte(body), &first) != nil {
		t.Fatalf("the first: %d %s", code, body)
	}
	code, body = h.send("POST", TasksPath, initializeBody)
	var said struct {
		Error string
		Task  struct{ ID, Name, State, Environment, Project string }
	}
	if code != http.StatusConflict || json.Unmarshal([]byte(body), &said) != nil || said.Error != "held" ||
		said.Task.ID != first.ID || said.Task.Name != "Initialize" || said.Task.Environment != "dev" {
		t.Fatalf("the second: %d %s", code, body)
	}
}

func TestAStoppedTaskIsGivenUpFromTheScreen(t *testing.T) {
	h := newHosted(t)
	h.connect()
	made := h.startTest(`{"steps":1,"seconds":0,"stop":1}`)
	h.run()
	if got := h.task(made.ID); got.State != "stopped" {
		t.Fatalf("the task: %+v", got)
	}
	code, body := h.send("POST", TasksPath+"/"+made.ID+"/giveup", "")
	if code != 200 || !strings.Contains(body, `"state":"given up"`) {
		t.Fatalf("giving up: %d %s", code, body)
	}
	if list := h.tasks(); list.NeedYou != 0 || list.Running != 0 || len(list.Tasks) != 1 {
		t.Errorf("the list: %+v", list)
	}
	if code, body := h.send("POST", TasksPath+"/"+made.ID+"/continue", ""); code != http.StatusConflict {
		t.Errorf("continuing it: %d %s", code, body)
	}
	if code, _ := h.send("POST", TasksPath+"/none/giveup", ""); code != http.StatusNotFound {
		t.Errorf("one that is not there: %d", code)
	}
}
