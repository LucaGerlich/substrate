package api

import (
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"time"
)

// submission is the JSON shape for a single form submission.
type submission struct {
	ID        int64  `json:"id"`
	FormID    string `json:"form_id"`
	PagePath  string `json:"page_path"`
	Data      string `json:"data"`
	IPAddress string `json:"ip_address,omitempty"`
	CreatedAt string `json:"created_at"`
}

// listSubmissions returns all submissions from the database.
func (a *API) listSubmissions(w http.ResponseWriter, r *http.Request) {
	db := a.store.DB()

	rows, err := db.QueryContext(r.Context(),
		"SELECT id, form_id, page_path, data, COALESCE(ip_address, ''), created_at FROM submissions ORDER BY created_at DESC",
	)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to query submissions")
		return
	}
	defer rows.Close()

	items := make([]submission, 0)
	for rows.Next() {
		var s submission
		var createdAt time.Time
		if err := rows.Scan(&s.ID, &s.FormID, &s.PagePath, &s.Data, &s.IPAddress, &createdAt); err != nil {
			jsonError(w, http.StatusInternalServerError, "failed to scan submission")
			return
		}
		s.CreatedAt = createdAt.Format(time.RFC3339)
		items = append(items, s)
	}

	if err := rows.Err(); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to iterate submissions")
		return
	}

	jsonResponse(w, http.StatusOK, items)
}

// deleteSubmission removes a submission by ID.
func (a *API) deleteSubmission(w http.ResponseWriter, r *http.Request) {
	idStr := r.PathValue("id")
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		jsonError(w, http.StatusBadRequest, "invalid submission ID")
		return
	}

	db := a.store.DB()

	// Verify the submission exists.
	var exists bool
	err = db.QueryRowContext(r.Context(), "SELECT EXISTS(SELECT 1 FROM submissions WHERE id = ?)", id).Scan(&exists)
	if err != nil && err != sql.ErrNoRows {
		jsonError(w, http.StatusInternalServerError, "failed to check submission")
		return
	}
	if !exists {
		jsonError(w, http.StatusNotFound, fmt.Sprintf("submission %d not found", id))
		return
	}

	_, err = db.ExecContext(r.Context(), "DELETE FROM submissions WHERE id = ?", id)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to delete submission")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
