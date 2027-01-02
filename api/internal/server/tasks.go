package server

import (
	"context"
	"encoding/json"
	"errors"
	doorcf "github.com/aleogr/aleogr/api/internal/door/cloudflare"
	"io"
	"log"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/task"
	"github.com/aleogr/aleogr/api/internal/task/cloudtasks"
)

const (
	// TasksPath lists the tasks and starts one.
	TasksPath = "/api/tasks"
	// WakePath is where the queue calls the service for a step of a task.
	WakePath = "/api/tasks/wake"

	// An access a task takes with it must last at least this long: one
	// that ends sooner is renewed first, in the browser, because the task
	// does not carry what renews it (decision 60).
	taskHorizon = 30 * time.Minute

	tasksShown    = 50
	tasksShownMax = 200
)

// startTasks builds the engine over the notebook and the queue the service
// was given, or over its own memory.
func (c *connections) startTasks() {
	store := c.Notebook
	if store == nil {
		store = task.NewMemory()
	}
	c.tasks = task.New(store, c.Queue, c.Sealer, c.Now)
	if c.Queue == nil {
		c.tasks.SetWaker(&task.Local{Engine: c.tasks})
	}
	c.tasks.SetRelease(c.release)
	c.tasks.Register(testKind, c.testTask())
	c.tasks.Register(newProjectKind, c.newProject())
	c.tasks.Register(automationKind, c.automationTask())
	c.tasks.Register(addEnvironmentKind, c.addEnvironmentTask())
	c.tasks.Register(launchKind, c.launchTask())
	c.tasks.Register(changeEnvironmentKind, c.changeEnvironmentTask())
	c.tasks.Register(addComponentKind, c.addComponentTask())
	c.tasks.Register(changeComponentKind, c.changeComponentTask())
	c.tasks.Register(applyChangeKind, c.applyChangeTask())
	c.tasks.Register(addTenantKind, c.addTenantTask())
	c.tasks.Register(tenantAddressKind, c.tenantAddressTask())
	c.tasks.Register(tenantOutKind, c.tenantOutTask())
	c.tasks.Register(removeTenantKind, c.removeTenantTask())
	c.tasks.Register(componentOutKind, c.componentOutTask())
	c.tasks.Register(removeComponentKind, c.removeComponentTask())
	c.tasks.Register(environmentOutKind, c.environmentOutTask())
	c.tasks.Register(removeEnvironmentKind, c.removeEnvironmentTask())
	c.tasks.Register(projectOutKind, c.projectOutTask())
	c.tasks.Register(platformKind, c.platformTask())
	c.tasks.Register(turnKind, c.turnTask())
	c.tasks.Register(copyKind, c.copyTask())
	c.tasks.Register(startKind, c.startTask())
	c.tasks.Register(initializeKind, c.initializeTask())
	c.tasks.Register(promoteKind, c.promoteTask())
	c.tasks.Register(ownAddressKind, c.ownAddressTask())
	c.tasks.Register(openKind, c.openTask())
	c.tasks.Register(closeKind, c.closeTask())
}

// release gives back, at the vendor, the accesses to write that were
// raised for a task that ended or stopped. It is the queue's call: there
// is no browser, so what the browser keeps is found ended the next time it
// is used.
func (c *connections) release(ctx context.Context, access map[string]family.Access) {
	for _, l := range c.links {
		a, ok := access[task.Need{Vendor: l.vendor, Write: true}.Key()]
		if !ok || a.Token == "" || !l.write.configured() || l.lowerEndsAll {
			continue
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		if err := l.write.lender.Revoke(ctx, a.Token); err != nil {
			log.Printf("%s: the access raised for a task could not be given back at the vendor: %v", l.vendor, err)
		}
		cancel()
	}
}

// take returns the accesses a kind of task carries, each good for the
// horizon of a task and without what renews it. The first that is missing
// answers the request, in common words. It also names the ones that were
// raised for a task, for the task to give back.
func (c *connections) take(w http.ResponseWriter, r *http.Request, needs []task.Need) (map[string]family.Access, []string, bool) {
	taken := map[string]family.Access{}
	var giveBack []string
	for _, need := range needs {
		// Cloudflare is not borrowed: its token lives in the secret store,
		// and it is either there or not.
		if need.Vendor == "cloudflare" {
			if !c.Door.Configured() {
				writeJSON(w, http.StatusConflict, map[string]string{"error": "not connected",
					"detail": "the token of Cloudflare that writes is not in the secret store"})
				return nil, nil, false
			}
			continue
		}
		var l *link
		for _, candidate := range c.links {
			if candidate.vendor == need.Vendor {
				l = candidate
			}
		}
		if l == nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not found", "detail": "no connection named " + need.Vendor})
			return nil, nil, false
		}
		var access family.Access
		var err error
		if need.Write {
			if _, err = l.useOf(w, r, &l.read, renewBefore); err == nil {
				access, err = l.writeOf(w, r, taskHorizon)
			}
			if err == nil {
				// It may have been given back by a task that ended, with no
				// browser there to forget it: it is asked about before it
				// is taken.
				b, _ := l.kept(r, &l.write)
				if _, err = l.write.lender.Account(r.Context(), access.Token); family.KindOf(err) == family.Expired {
					l.ended(w, &l.write, b)
					err = &family.Error{Kind: family.NeedsWrite, Detail: "the access is at reading; raise it to write"}
				}
				// One that takes the reading with it when it is given back
				// is not given back by a task yet.
				if err == nil && b.ForTask && !l.lowerEndsAll {
					giveBack = append(giveBack, need.Key())
				}
			}
		} else {
			access, err = l.useOf(w, r, &l.read, taskHorizon)
		}
		if err != nil {
			w.Header().Set("X-Connection", l.vendor)
			l.refuse(w, r, err)
			return nil, nil, false
		}
		access.Renewal, access.RenewalEnds = "", time.Time{}
		taken[need.Key()] = access
	}
	return taken, giveBack, true
}

type taskList struct {
	Tasks   []task.Task `json:"tasks"`
	Running int         `json:"running"`
	NeedYou int         `json:"needYou"`
	// Kept: where the notebook is ("notebook", or "memory" when the
	// service was started without one).
	Kept string `json:"kept"`
	// More: there may be older tasks than the ones listed.
	More bool `json:"more"`
}

func (c *connections) taskList(w http.ResponseWriter, r *http.Request) {
	limit := tasksShown
	if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 {
		limit = min(n, tasksShownMax)
	}
	tasks, err := c.tasks.List(r.Context(), limit+1)
	if err != nil {
		notebookFailed(w, err)
		return
	}
	answer := taskList{Tasks: []task.Task{}, Kept: "notebook"}
	if c.Notebook == nil {
		answer.Kept = "memory"
	}
	if len(tasks) > limit {
		tasks, answer.More = tasks[:limit], true
	}
	for _, t := range tasks {
		switch t.State {
		case task.Running:
			answer.Running++
		case task.Stopped:
			answer.NeedYou++
		}
		answer.Tasks = append(answer.Tasks, c.shown(t))
	}
	writeJSON(w, http.StatusOK, answer)
}

func (c *connections) taskGet(w http.ResponseWriter, r *http.Request) {
	t, err := c.tasks.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		notebookFailed(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c.shown(t))
}

// shown is a task as the screen receives it, with whether it asks for its
// guest again: a task that stops forgets who it was.
func (c *connections) shown(t task.Task) task.Task {
	out := t.Shown()
	if t.State != task.Stopped {
		return out
	}
	if kind, ok := c.tasks.Kind(t.Kind); ok {
		if plan, err := kind.Plan(t.Input); err == nil && t.At < len(plan.Steps) {
			out.AsksGuest = slices.ContainsFunc(plan.Steps[t.At:], func(s task.StepDef) bool { return s.Guest })
		}
	}
	return out
}

func (c *connections) taskStart(w http.ResponseWriter, r *http.Request) {
	var asked struct {
		Kind  string          `json:"kind"`
		Input json.RawMessage `json:"input"`
		// Guest comes beside the input, never inside it: the input is kept
		// in the notebook as it came, this is not.
		Guest string `json:"guest"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&asked); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not valid", "detail": "the request is not what a task is started with"})
		return
	}
	kind, ok := c.tasks.Kind(asked.Kind)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not valid", "detail": "unknown kind of task"})
		return
	}
	// Laid out before any access is taken: a request that is not valid
	// touches nothing.
	plan, err := kind.Plan(asked.Input)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not valid", "detail": err.Error()})
		return
	}
	if plan.Guest && !doorcf.Mail(asked.Guest) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not valid", "detail": "the first guest is not an e-mail address"})
		return
	}
	// Asked before any access is raised: a task that has to wait for
	// another raises nothing.
	if err := c.tasks.Free(r.Context(), plan); err != nil {
		notebookFailed(w, err)
		return
	}
	access, giveBack, ok := c.take(w, r, append(slices.Clone(kind.Needs), plan.Also...))
	if !ok {
		return
	}
	if plan.Guest {
		access[task.TheGuest.Key()] = family.Access{Token: asked.Guest}
	}
	t, err := c.tasks.Start(r.Context(), asked.Kind, asked.Input, access, giveBack...)
	if err != nil {
		notebookFailed(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, t.Shown())
}

// planned is a task laid out and not started: what the screen shows
// before it starts.
type planned struct {
	Name        string      `json:"name"`
	Project     string      `json:"project,omitempty"`
	Environment string      `json:"environment,omitempty"`
	Before      []task.Line `json:"before"`
	Cost        string      `json:"cost,omitempty"`
	CostNote    string      `json:"costNote,omitempty"`
	Stays       []task.Line `json:"stays,omitempty"`
	Monthly     []task.Line `json:"monthly,omitempty"`
	Steps       []string    `json:"steps"`
	Needs       []needed    `json:"needs"`
}

type needed struct {
	Vendor string `json:"vendor"`
	Write  bool   `json:"write"`
}

// taskPlan lays a task out and starts nothing: it takes no access and
// touches no vendor.
func (c *connections) taskPlan(w http.ResponseWriter, r *http.Request) {
	var asked struct {
		Kind  string          `json:"kind"`
		Input json.RawMessage `json:"input"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&asked); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not valid", "detail": "the request is not what a task is started with"})
		return
	}
	kind, ok := c.tasks.Kind(asked.Kind)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not valid", "detail": "unknown kind of task"})
		return
	}
	plan, err := kind.Plan(asked.Input)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not valid", "detail": err.Error()})
		return
	}
	answer := planned{Name: plan.Name, Project: plan.Project, Environment: plan.Environment, Before: plan.Before, Stays: plan.Stays, Monthly: plan.Monthly,
		Cost: plan.Cost, CostNote: plan.CostNote, Steps: []string{}, Needs: []needed{}}
	if answer.Before == nil {
		answer.Before = []task.Line{}
	}
	for _, s := range plan.Steps {
		answer.Steps = append(answer.Steps, s.Name)
	}
	// One line per vendor: the one that writes says it all.
	for _, n := range append(slices.Clone(kind.Needs), plan.Also...) {
		at := -1
		for i, has := range answer.Needs {
			if has.Vendor == n.Vendor {
				at = i
			}
		}
		if at < 0 {
			answer.Needs = append(answer.Needs, needed{Vendor: n.Vendor, Write: n.Write})
		} else if n.Write {
			answer.Needs[at].Write = true
		}
	}
	writeJSON(w, http.StatusOK, answer)
}

func (c *connections) taskContinue(w http.ResponseWriter, r *http.Request) {
	// The guest, named again; nothing at all when there is none to name.
	var asked struct {
		Guest string `json:"guest"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&asked); err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not valid", "detail": "the request is not what a task is continued with"})
		return
	}
	t, err := c.tasks.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		notebookFailed(w, err)
		return
	}
	if t.State != task.Stopped {
		notebookFailed(w, task.ErrNotStopped)
		return
	}
	kind, ok := c.tasks.Kind(t.Kind)
	if !ok {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "not valid", "detail": "this kind of task is not known to this version of the console"})
		return
	}
	guest := asked.Guest != "" && c.shown(t).AsksGuest
	if guest && !doorcf.Mail(asked.Guest) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not valid", "detail": "the first guest is not an e-mail address"})
		return
	}
	needs := slices.Clone(kind.Needs)
	if plan, err := kind.Plan(t.Input); err == nil {
		needs = append(needs, plan.Also...)
	}
	access, giveBack, ok := c.take(w, r, needs)
	if !ok {
		return
	}
	if guest {
		access[task.TheGuest.Key()] = family.Access{Token: asked.Guest}
	}
	t, err = c.tasks.Continue(r.Context(), t.ID, access, giveBack...)
	if err != nil {
		notebookFailed(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t.Shown())
}

// taskGiveUp ends a stopped task that will not be continued. It takes no
// access and touches no vendor.
func (c *connections) taskGiveUp(w http.ResponseWriter, r *http.Request) {
	t, err := c.tasks.GiveUp(r.Context(), r.PathValue("id"))
	if err != nil {
		notebookFailed(w, err)
		return
	}
	writeJSON(w, http.StatusOK, t.Shown())
}

// taskWake is the queue's call. It has no session: it is accepted only
// when what it carries opens with the service's key. Any answer but 2xx
// makes the queue call again later.
func (c *connections) taskWake(w http.ResponseWriter, r *http.Request) {
	var body cloudtasks.Body
	var call cloudtasks.Call
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&body); err != nil || c.Sealer.Open(cloudtasks.WakeSeal, body.Wake, &call) != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "refused"})
		return
	}
	// The step goes on even if the caller gives up waiting.
	err := c.tasks.Advance(context.WithoutCancel(r.Context()), call.ID, call.At)
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, task.ErrBusy):
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "busy"})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "notebook unavailable"})
	}
}

// notebookFailed answers an error of the engine or of the notebook.
func notebookFailed(w http.ResponseWriter, err error) {
	var held *task.Held
	switch {
	case errors.As(err, &held):
		by := held.By
		writeJSON(w, http.StatusConflict, map[string]any{"error": "held", "detail": "another task works on the same thing",
			"task": map[string]string{"id": by.ID, "name": by.Name, "state": by.State, "project": by.Project, "environment": by.Environment}})
	case errors.Is(err, task.ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	case errors.Is(err, task.ErrNotStopped), errors.Is(err, task.ErrChanged):
		writeJSON(w, http.StatusConflict, map[string]string{"error": "not stopped", "detail": "only a stopped task is continued or given up"})
	case errors.Is(err, task.ErrBadInput):
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "not valid", "detail": err.Error()})
	default:
		writeJSON(w, vendorFailed, map[string]string{"error": "notebook unavailable", "detail": err.Error()})
	}
}
