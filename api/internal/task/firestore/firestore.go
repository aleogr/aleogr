// Package firestore keeps the notebook of tasks in the free document
// database of the console's own box (decision 60). One document per task,
// in the collection "tasks": the whole entry as text, plus when it started
// and its state, for sorting. Erasing the collection loses nothing about
// the projects.
package firestore

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/aleogr/aleogr/api/internal/own"
	"github.com/aleogr/aleogr/api/internal/task"
)

// Store is the notebook at the vendor.
type Store struct {
	identity *own.Identity
	base     string
}

// New returns the notebook. baseURL is empty outside tests.
func New(identity *own.Identity, baseURL string) *Store {
	if baseURL == "" {
		baseURL = "https://firestore.googleapis.com"
	}
	return &Store{identity: identity, base: baseURL}
}

type document struct {
	Name       string           `json:"name,omitempty"`
	Fields     map[string]value `json:"fields"`
	UpdateTime string           `json:"updateTime,omitempty"`
}

type value struct {
	String *string `json:"stringValue,omitempty"`
	Time   *string `json:"timestampValue,omitempty"`
}

func (s *Store) documents(ctx context.Context) (string, error) {
	project, err := s.identity.Project(ctx)
	if err != nil {
		return "", err
	}
	return s.base + "/v1/projects/" + url.PathEscape(project) + "/databases/(default)/documents", nil
}

func fields(t task.Task) (map[string]value, error) {
	body, err := json.Marshal(t)
	if err != nil {
		return nil, err
	}
	text, started, state := string(body), t.Started.UTC().Format(time.RFC3339Nano), t.State
	return map[string]value{"body": {String: &text}, "started": {Time: &started}, "state": {String: &state}}, nil
}

func read(d document) (task.Task, error) {
	var t task.Task
	body := d.Fields["body"].String
	if body == nil {
		return t, fmt.Errorf("the notebook holds an entry without its text")
	}
	return t, json.Unmarshal([]byte(*body), &t)
}

func failed(what string, status int, body []byte) error {
	if said := own.Said(body); said != "" {
		return fmt.Errorf("the notebook answered %d to %s (%s)", status, what, said)
	}
	return fmt.Errorf("the notebook answered %d to %s", status, what)
}

func (s *Store) Create(ctx context.Context, t task.Task) error {
	docs, err := s.documents(ctx)
	if err != nil {
		return err
	}
	f, err := fields(t)
	if err != nil {
		return err
	}
	status, body, err := s.identity.Do(ctx, http.MethodPost, docs+"/tasks?documentId="+url.QueryEscape(t.ID), document{Fields: f})
	if err != nil {
		return err
	}
	if status != http.StatusOK {
		return failed("a new entry", status, body)
	}
	return nil
}

func (s *Store) Get(ctx context.Context, id string) (task.Task, string, error) {
	docs, err := s.documents(ctx)
	if err != nil {
		return task.Task{}, "", err
	}
	status, body, err := s.identity.Do(ctx, http.MethodGet, docs+"/tasks/"+url.PathEscape(id), nil)
	if err != nil {
		return task.Task{}, "", err
	}
	if status == http.StatusNotFound {
		return task.Task{}, "", task.ErrNotFound
	}
	if status != http.StatusOK {
		return task.Task{}, "", failed("reading an entry", status, body)
	}
	var d document
	if err := json.Unmarshal(body, &d); err != nil {
		return task.Task{}, "", err
	}
	t, err := read(d)
	return t, d.UpdateTime, err
}

func (s *Store) Update(ctx context.Context, t task.Task, version string) error {
	docs, err := s.documents(ctx)
	if err != nil {
		return err
	}
	f, err := fields(t)
	if err != nil {
		return err
	}
	// Written only if nobody wrote since it was read.
	q := url.Values{"currentDocument.updateTime": {version}}
	status, body, err := s.identity.Do(ctx, http.MethodPatch, docs+"/tasks/"+url.PathEscape(t.ID)+"?"+q.Encode(), document{Fields: f})
	if err != nil {
		return err
	}
	switch {
	case status == http.StatusOK:
		return nil
	case status == http.StatusNotFound:
		return task.ErrNotFound
	case status == http.StatusBadRequest || status == http.StatusConflict || status == http.StatusPreconditionFailed:
		if said := own.Said(body); strings.HasPrefix(said, "FAILED_PRECONDITION") || strings.HasPrefix(said, "ABORTED") {
			return task.ErrChanged
		}
	}
	return failed("writing an entry", status, body)
}

func (s *Store) List(ctx context.Context, limit int) ([]task.Task, error) {
	docs, err := s.documents(ctx)
	if err != nil {
		return nil, err
	}
	query := map[string]any{
		"from":    []map[string]string{{"collectionId": "tasks"}},
		"orderBy": []map[string]any{{"field": map[string]string{"fieldPath": "started"}, "direction": "DESCENDING"}},
	}
	if limit > 0 {
		query["limit"] = limit
	}
	return s.query(ctx, docs, query)
}

// Open asks by the state alone and sorts here: asked to sort by another
// field too, the vendor would want an index made for it.
func (s *Store) Open(ctx context.Context) ([]task.Task, error) {
	docs, err := s.documents(ctx)
	if err != nil {
		return nil, err
	}
	tasks, err := s.query(ctx, docs, map[string]any{
		"from": []map[string]string{{"collectionId": "tasks"}},
		"where": map[string]any{"fieldFilter": map[string]any{"field": map[string]string{"fieldPath": "state"}, "op": "IN",
			"value": map[string]any{"arrayValue": map[string]any{"values": []map[string]string{{"stringValue": task.Running}, {"stringValue": task.Stopped}}}}}},
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].ID > tasks[j].ID })
	return tasks, nil
}

func (s *Store) query(ctx context.Context, docs string, query map[string]any) ([]task.Task, error) {
	status, body, err := s.identity.Do(ctx, http.MethodPost, docs+":runQuery", map[string]any{"structuredQuery": query})
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK {
		return nil, failed("listing", status, body)
	}
	var rows []struct {
		Document *document `json:"document"`
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, err
	}
	tasks := []task.Task{}
	for _, row := range rows {
		if row.Document == nil {
			continue // the vendor answers one empty row for an empty list
		}
		t, err := read(*row.Document)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	return tasks, nil
}
