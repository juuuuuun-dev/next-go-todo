// Package todo stores todos in a JSON file.
//
// In development each Go route runs in its own process, so in-memory state
// would not be shared between /api/todos and /api/todos/[id]. Every operation
// therefore reads the file and writes it back atomically.
package todo

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Priority is a todo's priority label.
type Priority string

const (
	PriorityHigh   Priority = "high"
	PriorityMedium Priority = "medium"
	PriorityLow    Priority = "low"
)

type Todo struct {
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Done      bool      `json:"done"`
	Priority  Priority  `json:"priority"`
	CreatedAt time.Time `json:"createdAt"`
}

var (
	ErrNotFound        = errors.New("todo not found")
	ErrInvalidTitle    = errors.New("title must be 1-200 characters")
	ErrInvalidPriority = errors.New("priority must be one of high, medium, low")
)

const maxTitleLen = 200

var mu sync.Mutex

func dataFile() string {
	if p := os.Getenv("TODO_DATA_FILE"); p != "" {
		return p
	}
	return filepath.Join("data", "todos.json")
}

func load() ([]Todo, error) {
	b, err := os.ReadFile(dataFile())
	if errors.Is(err, os.ErrNotExist) {
		return []Todo{}, nil
	}
	if err != nil {
		return nil, err
	}
	var todos []Todo
	if err := json.Unmarshal(b, &todos); err != nil {
		return nil, err
	}
	// Todos saved before priorities existed default to medium.
	for i := range todos {
		if todos[i].Priority == "" {
			todos[i].Priority = PriorityMedium
		}
	}
	return todos, nil
}

func save(todos []Todo) error {
	path := dataFile()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(todos, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".todos-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

func normalizeTitle(title string) (string, error) {
	title = strings.TrimSpace(title)
	if title == "" || len([]rune(title)) > maxTitleLen {
		return "", ErrInvalidTitle
	}
	return title, nil
}

// normalizePriority validates p; the empty string means the default (medium).
func normalizePriority(p Priority) (Priority, error) {
	switch p {
	case "":
		return PriorityMedium, nil
	case PriorityHigh, PriorityMedium, PriorityLow:
		return p, nil
	}
	return "", ErrInvalidPriority
}

func newID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// List returns all todos, oldest first.
func List() ([]Todo, error) {
	mu.Lock()
	defer mu.Unlock()
	todos, err := load()
	if err != nil {
		return nil, err
	}
	sort.SliceStable(todos, func(i, j int) bool {
		return todos[i].CreatedAt.Before(todos[j].CreatedAt)
	})
	return todos, nil
}

// Create adds a todo. An empty priority defaults to medium.
func Create(title string, priority Priority) (Todo, error) {
	title, err := normalizeTitle(title)
	if err != nil {
		return Todo{}, err
	}
	if priority, err = normalizePriority(priority); err != nil {
		return Todo{}, err
	}
	mu.Lock()
	defer mu.Unlock()
	todos, err := load()
	if err != nil {
		return Todo{}, err
	}
	t := Todo{ID: newID(), Title: title, Priority: priority, CreatedAt: time.Now().UTC()}
	todos = append(todos, t)
	return t, save(todos)
}

// Patch describes a partial update; nil fields are left unchanged.
type Patch struct {
	Title    *string   `json:"title"`
	Done     *bool     `json:"done"`
	Priority *Priority `json:"priority"`
}

func Update(id string, p Patch) (Todo, error) {
	var title string
	if p.Title != nil {
		var err error
		if title, err = normalizeTitle(*p.Title); err != nil {
			return Todo{}, err
		}
	}
	var priority Priority
	if p.Priority != nil {
		// An explicit "" is rejected so a PATCH cannot silently reset it.
		if *p.Priority == "" {
			return Todo{}, ErrInvalidPriority
		}
		var err error
		if priority, err = normalizePriority(*p.Priority); err != nil {
			return Todo{}, err
		}
	}
	mu.Lock()
	defer mu.Unlock()
	todos, err := load()
	if err != nil {
		return Todo{}, err
	}
	for i := range todos {
		if todos[i].ID != id {
			continue
		}
		if p.Title != nil {
			todos[i].Title = title
		}
		if p.Done != nil {
			todos[i].Done = *p.Done
		}
		if p.Priority != nil {
			todos[i].Priority = priority
		}
		return todos[i], save(todos)
	}
	return Todo{}, ErrNotFound
}

func Delete(id string) error {
	mu.Lock()
	defer mu.Unlock()
	todos, err := load()
	if err != nil {
		return err
	}
	for i := range todos {
		if todos[i].ID == id {
			return save(append(todos[:i], todos[i+1:]...))
		}
	}
	return ErrNotFound
}
