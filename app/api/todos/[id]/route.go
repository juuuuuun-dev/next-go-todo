package route

import (
	"net/http"

	"example.com/next-go-todo/internal/todo"
)

// PATCH /api/todos/:id  {"title"?: "...", "done"?: true, "priority"?: "high"|"medium"|"low"}
func PATCH(w http.ResponseWriter, r *http.Request) {
	var p todo.Patch
	if !todo.DecodeJSON(w, r, &p) {
		return
	}
	t, err := todo.Update(r.PathValue("id"), p)
	if err != nil {
		todo.WriteError(w, err)
		return
	}
	todo.WriteJSON(w, http.StatusOK, t)
}

// DELETE /api/todos/:id
func DELETE(w http.ResponseWriter, r *http.Request) {
	if err := todo.Delete(r.PathValue("id")); err != nil {
		todo.WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
