// Package cloudtasks asks the cloud's queue to call the service again for
// a step of a task (decision 60). The call carries only which task and
// which step, sealed with the service's key: the service accepts a call
// only when it opens, so nobody else can make one.
package cloudtasks

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/aleogr/aleogr/api/internal/own"
	"github.com/aleogr/aleogr/api/internal/seal"
)

// WakeSeal is the name under which a call is sealed.
const WakeSeal = "task wake"

// Call is what a call of the queue carries.
type Call struct {
	ID string `json:"i"`
	At int    `json:"a"`
}

// Body is what the queue posts to the service.
type Body struct {
	Wake string `json:"wake"`
}

var queueName = regexp.MustCompile(`^projects/[^/]+/locations/[^/]+/queues/[^/]+$`)

// Queue is the queue at the vendor.
type Queue struct {
	identity *own.Identity
	sealer   *seal.Sealer
	queue    string // projects/…/locations/…/queues/…: a setting, never in the repository
	target   string // the address the queue calls
	base     string
	now      func() time.Time
}

// Config says which queue, and which address of the service it calls.
type Config struct {
	Identity *own.Identity
	Sealer   *seal.Sealer
	Queue    string
	Target   string
	BaseURL  string           // empty outside tests
	Now      func() time.Time // nil: time.Now
}

// New returns the queue.
func New(c Config) *Queue {
	if c.BaseURL == "" {
		c.BaseURL = "https://cloudtasks.googleapis.com"
	}
	if c.Now == nil {
		c.Now = time.Now
	}
	return &Queue{identity: c.Identity, sealer: c.Sealer, queue: c.Queue, target: c.Target, base: c.BaseURL, now: c.Now}
}

// Configured tells whether the queue's name has the form the vendor uses.
func (q *Queue) Configured() bool { return queueName.MatchString(q.queue) && q.target != "" }

func (q *Queue) Wake(ctx context.Context, id string, at int, after time.Duration) error {
	sealed, err := q.sealer.Seal(WakeSeal, Call{ID: id, At: at})
	if err != nil {
		return err
	}
	body, err := json.Marshal(Body{Wake: sealed})
	if err != nil {
		return err
	}
	item := map[string]any{"httpRequest": map[string]any{
		"url": q.target, "httpMethod": "POST",
		"headers": map[string]string{"Content-Type": "application/json"},
		"body":    base64.StdEncoding.EncodeToString(body),
	}}
	if after > 0 {
		item["scheduleTime"] = q.now().Add(after).UTC().Format(time.RFC3339)
	}
	status, answer, err := q.identity.Do(ctx, http.MethodPost, q.base+"/v2/"+q.queue+"/tasks", map[string]any{"task": item})
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		if said := own.Said(answer); said != "" {
			return fmt.Errorf("the queue answered %d (%s)", status, said)
		}
		return fmt.Errorf("the queue answered %d", status)
	}
	return nil
}
