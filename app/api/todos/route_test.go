package route

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"example.com/next-go-todo/internal/todo"
)

// useTempStore points the todo store at an empty file in a fresh temp dir.
func useTempStore(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "todos.json")
	t.Setenv("TODO_DATA_FILE", path)
	return path
}

func do(t *testing.T, h http.HandlerFunc, method, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "/api/todos", strings.NewReader(body))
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

func TestGET_Empty(t *testing.T) {
	useTempStore(t)

	rec := do(t, GET, http.MethodGet, "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	// An empty store must serialize as [] rather than null.
	if got := strings.TrimSpace(rec.Body.String()); got != "[]" {
		t.Errorf("body = %s, want []", got)
	}
}

func TestGET_SortedByCreatedAt(t *testing.T) {
	path := useTempStore(t)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	stored := []todo.Todo{
		{ID: "c", Title: "third", CreatedAt: base.Add(2 * time.Hour)},
		{ID: "a", Title: "first", CreatedAt: base},
		{ID: "b", Title: "second", Done: true, CreatedAt: base.Add(time.Hour)},
	}
	b, _ := json.Marshal(stored)
	if err := os.WriteFile(path, b, 0o644); err != nil {
		t.Fatal(err)
	}

	rec := do(t, GET, http.MethodGet, "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	got := decode[[]todo.Todo](t, rec)
	var ids []string
	for _, td := range got {
		ids = append(ids, td.ID)
	}
	if strings.Join(ids, ",") != "a,b,c" {
		t.Errorf("order = %v, want [a b c]", ids)
	}
	if !got[1].Done {
		t.Errorf("todo b: done = false, want true")
	}
}

func TestGET_CorruptStore(t *testing.T) {
	path := useTempStore(t)
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	rec := do(t, GET, http.MethodGet, "")

	assertError(t, rec, http.StatusInternalServerError, "internal error")
}

func TestPOST_Creates(t *testing.T) {
	useTempStore(t)

	rec := do(t, POST, http.MethodPost, `{"title":"  buy milk  "}`)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want 201 (body %s)", rec.Code, rec.Body.String())
	}
	created := decode[todo.Todo](t, rec)
	if created.Title != "buy milk" {
		t.Errorf("title = %q, want trimmed %q", created.Title, "buy milk")
	}
	if created.ID == "" {
		t.Error("id is empty")
	}
	if created.Done {
		t.Error("done = true, want false")
	}
	if created.CreatedAt.IsZero() {
		t.Error("createdAt is zero")
	}

	// The new todo is visible through GET.
	list := decode[[]todo.Todo](t, do(t, GET, http.MethodGet, ""))
	if len(list) != 1 || list[0].ID != created.ID {
		t.Errorf("GET after POST = %+v, want only %s", list, created.ID)
	}
}

func TestPOST_UniqueIDs(t *testing.T) {
	useTempStore(t)

	a := decode[todo.Todo](t, do(t, POST, http.MethodPost, `{"title":"a"}`))
	b := decode[todo.Todo](t, do(t, POST, http.MethodPost, `{"title":"b"}`))

	if a.ID == b.ID {
		t.Errorf("both todos got id %q", a.ID)
	}
	if n := len(decode[[]todo.Todo](t, do(t, GET, http.MethodGet, ""))); n != 2 {
		t.Errorf("len = %d, want 2", n)
	}
}

func TestPOST_TitleLength(t *testing.T) {
	useTempStore(t)

	// The limit counts characters, not bytes.
	ok := strings.Repeat("あ", 200)
	rec := do(t, POST, http.MethodPost, `{"title":"`+ok+`"}`)
	if rec.Code != http.StatusCreated {
		t.Errorf("200 chars: status = %d, want 201", rec.Code)
	}

	tooLong := strings.Repeat("あ", 201)
	rec = do(t, POST, http.MethodPost, `{"title":"`+tooLong+`"}`)
	assertError(t, rec, http.StatusBadRequest, todo.ErrInvalidTitle.Error())
}

func TestPOST_BadRequest(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{"empty title", `{"title":""}`, todo.ErrInvalidTitle.Error()},
		{"blank title", `{"title":"   "}`, todo.ErrInvalidTitle.Error()},
		{"missing title", `{}`, todo.ErrInvalidTitle.Error()},
		{"invalid JSON", `{"title":`, "invalid JSON body"},
		{"empty body", ``, "invalid JSON body"},
		{"wrong type", `{"title":123}`, "invalid JSON body"},
		{"body too large", `{"title":"` + strings.Repeat("x", 1<<16) + `"}`, "invalid JSON body"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useTempStore(t)

			rec := do(t, POST, http.MethodPost, tt.body)

			assertError(t, rec, http.StatusBadRequest, tt.want)
			if n := len(decode[[]todo.Todo](t, do(t, GET, http.MethodGet, ""))); n != 0 {
				t.Errorf("store has %d todos, want 0", n)
			}
		})
	}
}

func TestPOST_Priority(t *testing.T) {
	tests := []struct {
		name string
		body string
		want todo.Priority
	}{
		{"default is medium", `{"title":"a"}`, todo.PriorityMedium},
		{"empty is medium", `{"title":"a","priority":""}`, todo.PriorityMedium},
		{"high", `{"title":"a","priority":"high"}`, todo.PriorityHigh},
		{"medium", `{"title":"a","priority":"medium"}`, todo.PriorityMedium},
		{"low", `{"title":"a","priority":"low"}`, todo.PriorityLow},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useTempStore(t)

			rec := do(t, POST, http.MethodPost, tt.body)

			if rec.Code != http.StatusCreated {
				t.Fatalf("status = %d, want 201 (body %s)", rec.Code, rec.Body.String())
			}
			if got := decode[todo.Todo](t, rec).Priority; got != tt.want {
				t.Errorf("priority = %q, want %q", got, tt.want)
			}
			list := decode[[]todo.Todo](t, do(t, GET, http.MethodGet, ""))
			if len(list) != 1 || list[0].Priority != tt.want {
				t.Errorf("stored = %+v, want priority %q", list, tt.want)
			}
		})
	}
}

func TestPOST_InvalidPriority(t *testing.T) {
	for _, body := range []string{
		`{"title":"a","priority":"urgent"}`,
		`{"title":"a","priority":"HIGH"}`,
	} {
		t.Run(body, func(t *testing.T) {
			useTempStore(t)

			rec := do(t, POST, http.MethodPost, body)

			assertError(t, rec, http.StatusBadRequest, todo.ErrInvalidPriority.Error())
			if n := len(decode[[]todo.Todo](t, do(t, GET, http.MethodGet, ""))); n != 0 {
				t.Errorf("store has %d todos, want 0", n)
			}
		})
	}
}

func TestGET_LegacyTodoDefaultsToMedium(t *testing.T) {
	path := useTempStore(t)
	// Data saved before priorities existed has no "priority" field.
	legacy := `[{"id":"a","title":"old","done":false,"createdAt":"2026-01-01T00:00:00Z"}]`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatal(err)
	}

	got := decode[[]todo.Todo](t, do(t, GET, http.MethodGet, ""))

	if len(got) != 1 || got[0].Priority != todo.PriorityMedium {
		t.Errorf("got %+v, want priority medium", got)
	}
}
