package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/aleogr/aleogr/api/internal/family"
	"github.com/aleogr/aleogr/api/internal/task"
)

// testKind is a task that changes nothing anywhere: it reads the account
// at GitHub with the access it took, then waits, step by step. It exists
// to check the notebook and the queue (roadmap step 2.3): that a task goes
// on with the tab closed, stops, and is continued.
const testKind = "test"

type testInput struct {
	Steps   int `json:"steps"`   // how many waiting steps
	Seconds int `json:"seconds"` // how long each one waits
	Stop    int `json:"stop"`    // the waiting step that stops once, on purpose; 0: none
}

func (c *connections) testTask() task.Kind {
	github := task.Need{Vendor: "github"}
	return task.Kind{Needs: []task.Need{github}, Plan: func(raw json.RawMessage) (task.Plan, error) {
		var in testInput
		if err := json.Unmarshal(raw, &in); err != nil {
			return task.Plan{}, errors.New("the test task takes steps, seconds and stop, as numbers")
		}
		if in.Steps < 1 || in.Steps > 12 || in.Seconds < 0 || in.Seconds > 300 || in.Stop < 0 || in.Stop > in.Steps {
			return task.Plan{}, errors.New("the test task takes 1 to 12 steps of 0 to 300 seconds, and stops at one of them or at none")
		}
		plan := task.Plan{Name: "Test task"}
		plan.Steps = append(plan.Steps, task.StepDef{Name: "Read the account with the access the task took", Vendor: "github",
			Do: func(ctx context.Context, run *task.Run) (task.Result, error) {
				access, err := run.Access(github)
				if err != nil {
					return task.Result{}, err
				}
				if c.github.read.lender == nil {
					return task.Result{}, &family.Error{Kind: family.NotConnected}
				}
				_, err = c.github.read.lender.Account(ctx, access.Token)
				return task.Result{}, err
			}})
		for n := 1; n <= in.Steps; n++ {
			plan.Steps = append(plan.Steps, task.StepDef{Name: fmt.Sprintf("Wait %d seconds (%d of %d)", in.Seconds, n, in.Steps),
				Do: func(_ context.Context, run *task.Run) (task.Result, error) {
					if in.Stop == n && run.Task.Continued == 0 {
						return task.Result{}, errors.New("stopped on purpose, to try Continue; nothing was made")
					}
					key, now := "until "+strconv.Itoa(n), c.Now()
					until, err := time.Parse(time.RFC3339, run.Note(key))
					if err != nil {
						until = now.Add(time.Duration(in.Seconds) * time.Second)
						run.SetNote(key, until.UTC().Format(time.RFC3339))
					}
					if wait := until.Sub(now); wait > 0 {
						return task.Result{Wait: wait}, nil
					}
					return task.Result{}, nil
				}})
		}
		return plan, nil
	}}
}
