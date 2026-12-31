package task

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"sync"
	"time"
)

// Memory is a notebook kept in the service's memory: for tests, and for a
// console started without one. It is lost when the service restarts.
type Memory struct {
	mu      sync.Mutex
	entries map[string]entry
}

type entry struct {
	body    []byte
	version int
}

// NewMemory returns an empty notebook.
func NewMemory() *Memory { return &Memory{entries: map[string]entry{}} }

func (m *Memory) Create(_ context.Context, t Task) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	body, err := json.Marshal(t)
	if err != nil {
		return err
	}
	m.entries[t.ID] = entry{body: body, version: 1}
	return nil
}

func (m *Memory) Get(_ context.Context, id string) (Task, string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[id]
	if !ok {
		return Task{}, "", ErrNotFound
	}
	var t Task
	if err := json.Unmarshal(e.body, &t); err != nil {
		return Task{}, "", err
	}
	return t, strconv.Itoa(e.version), nil
}

func (m *Memory) Update(_ context.Context, t Task, version string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[t.ID]
	if !ok {
		return ErrNotFound
	}
	if strconv.Itoa(e.version) != version {
		return ErrChanged
	}
	body, err := json.Marshal(t)
	if err != nil {
		return err
	}
	m.entries[t.ID] = entry{body: body, version: e.version + 1}
	return nil
}

func (m *Memory) List(_ context.Context, limit int) ([]Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	tasks := []Task{}
	for _, e := range m.entries {
		var t Task
		if err := json.Unmarshal(e.body, &t); err != nil {
			return nil, err
		}
		tasks = append(tasks, t)
	}
	sort.Slice(tasks, func(i, j int) bool {
		if tasks[i].Started.Equal(tasks[j].Started) {
			return tasks[i].ID > tasks[j].ID
		}
		return tasks[i].Started.After(tasks[j].Started)
	})
	if limit > 0 && len(tasks) > limit {
		tasks = tasks[:limit]
	}
	return tasks, nil
}

func (m *Memory) Open(ctx context.Context) ([]Task, error) {
	all, err := m.List(ctx, 0)
	if err != nil {
		return nil, err
	}
	open := []Task{}
	for _, t := range all {
		if t.State == Running || t.State == Stopped {
			open = append(open, t)
		}
	}
	return open, nil
}

// Erase empties the notebook.
func (m *Memory) Erase() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.entries = map[string]entry{}
}

// Local wakes the service from inside itself: for tests, and for a console
// started without a queue. It works only while the service is awake, so a
// task does not go on with the tab closed on a service that sleeps.
type Local struct {
	Engine *Engine
	// Later runs a call after a while; nil: time.AfterFunc.
	Later func(after time.Duration, call func())
}

func (l *Local) Wake(_ context.Context, id string, at int, after time.Duration) error {
	call := func() {
		for try := 0; try < 5; try++ {
			if err := l.Engine.Advance(context.Background(), id, at); err == nil {
				return
			}
			time.Sleep(time.Second)
		}
	}
	if l.Later != nil {
		l.Later(after, call)
		return nil
	}
	time.AfterFunc(after, call)
	return nil
}
