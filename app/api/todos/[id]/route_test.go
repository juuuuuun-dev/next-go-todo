package route

// This directory name is not a valid Go import path, so run these tests in
// file-list mode from this directory:
//
//	go test route.go route_test.go

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"example.com/next-go-todo/internal/todo"
)

// useTempStore points the todo store at an empty file in a fresh temp dir.
func useTempStore(t *testing.T) {
	t.Helper()
	t.Setenv("TODO_DATA_FILE", filepath.Join(t.TempDir(), "todos.json"))
}

func seed(t *testing.T, title string) todo.Todo {
	t.Helper()
	td, err := todo.Create(title, "")
	if err != nil {
		t.Fatal(err)
	}
	return td
}

func stored(t *testing.T) map[string]todo.Todo {
	t.Helper()
	list, err := todo.List()
	if err != nil {
		t.Fatal(err)
	}
	m := make(map[string]todo.Todo, len(list))
	for _, td := range list {
		m[td.ID] = td
	}
	return m
}

func do(t *testing.T, h http.HandlerFunc, method, id, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/api/todos/"+id, strings.NewReader(body))
	req.SetPathValue("id", id)
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
	return v
}

func assertError(t *testing.T, rec *httptest.ResponseRecorder, status int, msg string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, status, rec.Body.String())
	}
	if got := decode[map[string]string](t, rec)["error"]; got != msg {
		t.Errorf("error = %q, want %q", got, msg)
	}
}

func TestPATCH_Updates(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		wantTitle string
		wantDone  bool
	}{
		{"done only", `{"done":true}`, "original", true},
		{"title only", `{"title":"  renamed  "}`, "renamed", false},
		{"both", `{"title":"renamed","done":true}`, "renamed", true},
		{"empty patch", `{}`, "original", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useTempStore(t)
			target := seed(t, "original")
			other := seed(t, "other")

			rec := do(t, PATCH, http.MethodPatch, target.ID, tt.body)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200 (body %s)", rec.Code, rec.Body.String())
			}
			got := decode[todo.Todo](t, rec)
			if got.ID != target.ID || got.Title != tt.wantTitle || got.Done != tt.wantDone {
				t.Errorf("response = %+v, want id=%s title=%q done=%v", got, target.ID, tt.wantTitle, tt.wantDone)
			}
			if !got.CreatedAt.Equal(target.CreatedAt) {
				t.Errorf("createdAt changed: %v -> %v", target.CreatedAt, got.CreatedAt)
			}

			s := stored(t)
			if s[target.ID].Title != tt.wantTitle || s[target.ID].Done != tt.wantDone {
				t.Errorf("stored = %+v, want title=%q done=%v", s[target.ID], tt.wantTitle, tt.wantDone)
			}
			if s[other.ID].Title != "other" || s[other.ID].Done {
				t.Errorf("unrelated todo changed: %+v", s[other.ID])
			}
		})
	}
}

func TestPATCH_UndoDone(t *testing.T) {
	useTempStore(t)
	target := seed(t, "task")
	do(t, PATCH, http.MethodPatch, target.ID, `{"done":true}`)

	rec := do(t, PATCH, http.MethodPatch, target.ID, `{"done":false}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if stored(t)[target.ID].Done {
		t.Error("done = true after setting false")
	}
}

func TestPATCH_NotFound(t *testing.T) {
	useTempStore(t)
	seed(t, "task")

	rec := do(t, PATCH, http.MethodPatch, "missing", `{"done":true}`)

	assertError(t, rec, http.StatusNotFound, todo.ErrNotFound.Error())
}

func TestPATCH_BadRequest(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{"empty title", `{"title":""}`, todo.ErrInvalidTitle.Error()},
		{"blank title", `{"title":"   ","done":true}`, todo.ErrInvalidTitle.Error()},
		{"title too long", `{"title":"` + strings.Repeat("あ", 201) + `"}`, todo.ErrInvalidTitle.Error()},
		{"invalid JSON", `{"done":`, "invalid JSON body"},
		{"empty body", ``, "invalid JSON body"},
		{"wrong type", `{"done":"yes"}`, "invalid JSON body"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useTempStore(t)
			target := seed(t, "original")

			rec := do(t, PATCH, http.MethodPatch, target.ID, tt.body)

			assertError(t, rec, http.StatusBadRequest, tt.want)
			// A rejected patch must not partially apply (e.g. done without title).
			if got := stored(t)[target.ID]; got.Title != "original" || got.Done {
				t.Errorf("stored = %+v, want unchanged", got)
			}
		})
	}
}

func TestPATCH_InvalidTitleOnMissingID(t *testing.T) {
	useTempStore(t)

	// Validation runs before lookup, so a bad title wins over a missing id.
	rec := do(t, PATCH, http.MethodPatch, "missing", `{"title":""}`)

	assertError(t, rec, http.StatusBadRequest, todo.ErrInvalidTitle.Error())
}

func TestDELETE_Removes(t *testing.T) {
	useTempStore(t)
	target := seed(t, "delete me")
	keep := seed(t, "keep me")

	rec := do(t, DELETE, http.MethodDelete, target.ID, "")

	if rec.Code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("body = %q, want empty", rec.Body.String())
	}
	s := stored(t)
	if _, ok := s[target.ID]; ok {
		t.Error("deleted todo still stored")
	}
	if _, ok := s[keep.ID]; !ok || len(s) != 1 {
		t.Errorf("stored = %+v, want only %s", s, keep.ID)
	}
}

func TestDELETE_NotFound(t *testing.T) {
	useTempStore(t)
	seed(t, "task")

	rec := do(t, DELETE, http.MethodDelete, "missing", "")

	assertError(t, rec, http.StatusNotFound, todo.ErrNotFound.Error())
	if n := len(stored(t)); n != 1 {
		t.Errorf("store has %d todos, want 1", n)
	}
}

func TestDELETE_Twice(t *testing.T) {
	useTempStore(t)
	target := seed(t, "task")

	if rec := do(t, DELETE, http.MethodDelete, target.ID, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("first delete: status = %d, want 204", rec.Code)
	}
	rec := do(t, DELETE, http.MethodDelete, target.ID, "")

	assertError(t, rec, http.StatusNotFound, todo.ErrNotFound.Error())
}

func TestPATCH_Priority(t *testing.T) {
	useTempStore(t)
	target := seed(t, "task")
	if target.Priority != todo.PriorityMedium {
		t.Fatalf("seed priority = %q, want medium", target.Priority)
	}

	rec := do(t, PATCH, http.MethodPatch, target.ID, `{"priority":"high"}`)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body %s)", rec.Code, rec.Body.String())
	}
	if got := decode[todo.Todo](t, rec); got.Priority != todo.PriorityHigh || got.Title != "task" {
		t.Errorf("response = %+v, want priority high, title unchanged", got)
	}
	if got := stored(t)[target.ID].Priority; got != todo.PriorityHigh {
		t.Errorf("stored priority = %q, want high", got)
	}

	// A patch without priority leaves it unchanged.
	do(t, PATCH, http.MethodPatch, target.ID, `{"done":true}`)
	if got := stored(t)[target.ID].Priority; got != todo.PriorityHigh {
		t.Errorf("priority after done-only patch = %q, want high", got)
	}
}

func TestPATCH_InvalidPriority(t *testing.T) {
	for _, body := range []string{
		`{"priority":"urgent"}`,
		`{"priority":""}`,
		`{"priority":"x","done":true}`,
	} {
		t.Run(body, func(t *testing.T) {
			useTempStore(t)
			target := seed(t, "task")

			rec := do(t, PATCH, http.MethodPatch, target.ID, body)

			assertError(t, rec, http.StatusBadRequest, todo.ErrInvalidPriority.Error())
			if got := stored(t)[target.ID]; got.Priority != todo.PriorityMedium || got.Done {
				t.Errorf("stored = %+v, want unchanged", got)
			}
		})
	}
}
