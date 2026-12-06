package route

import (
	"net/http"

	"example.com/next-go-todo/internal/todo"
)

// GET /api/todos
func GET(w http.ResponseWriter, r *http.Request) {
	todos, err := todo.List()
	if err != nil {
		todo.WriteError(w, err)
		return
	}
	todo.WriteJSON(w, http.StatusOK, todos)
}

// POST /api/todos  {"title": "..."}
func POST(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Title string `json:"title"`
	}
	if !todo.DecodeJSON(w, r, &body) {
		return
	}
	t, err := todo.Create(body.Title)
	if err != nil {
		todo.WriteError(w, err)
		return
	}
	todo.WriteJSON(w, http.StatusCreated, t)
}
