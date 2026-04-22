package forms

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

// Submission represents a single form submission persisted to the database.
type Submission struct {
	ID        int64
	FormID    string
	PagePath  string
	Data      map[string]string
	IPAddress string
	CreatedAt time.Time
}

// FormStore provides persistence operations for form submissions.
type FormStore struct {
	db *sql.DB
}

// NewFormStore creates a FormStore backed by the given database connection.
func NewFormStore(db *sql.DB) *FormStore {
	return &FormStore{db: db}
}

// SaveSubmission inserts a new submission and sets the ID and CreatedAt on
// the provided struct.
func (s *FormStore) SaveSubmission(ctx context.Context, sub *Submission) error {
	dataJSON, err := json.Marshal(sub.Data)
	if err != nil {
		return fmt.Errorf("forms: marshal submission data: %w", err)
	}

	result, err := s.db.ExecContext(ctx,
		"INSERT INTO submissions (form_id, page_path, data, ip_address) VALUES (?, ?, ?, ?)",
		sub.FormID, sub.PagePath, string(dataJSON), sub.IPAddress,
	)
	if err != nil {
		return fmt.Errorf("forms: save submission: %w", err)
	}

	id, err := result.LastInsertId()
	if err != nil {
		return fmt.Errorf("forms: get last insert id: %w", err)
	}
	sub.ID = id

	return nil
}

// ListSubmissions returns all submissions for a given form ID, ordered by
// creation time descending.
func (s *FormStore) ListSubmissions(ctx context.Context, formID string) ([]*Submission, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT id, form_id, page_path, data, ip_address, created_at FROM submissions WHERE form_id = ? ORDER BY created_at DESC",
		formID,
	)
	if err != nil {
		return nil, fmt.Errorf("forms: list submissions for %q: %w", formID, err)
	}
	defer rows.Close()

	return scanSubmissions(rows)
}

// ListAllSubmissions returns every submission across all forms, ordered by
// creation time descending.
func (s *FormStore) ListAllSubmissions(ctx context.Context) ([]*Submission, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT id, form_id, page_path, data, ip_address, created_at FROM submissions ORDER BY created_at DESC",
	)
	if err != nil {
		return nil, fmt.Errorf("forms: list all submissions: %w", err)
	}
	defer rows.Close()

	return scanSubmissions(rows)
}

// DeleteSubmission removes a submission by its ID.
func (s *FormStore) DeleteSubmission(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM submissions WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("forms: delete submission %d: %w", id, err)
	}
	return nil
}

// CountSubmissions returns the total number of submissions across all forms.
func (s *FormStore) CountSubmissions(ctx context.Context) (int, error) {
	var count int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM submissions").Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("forms: count submissions: %w", err)
	}
	return count, nil
}

// scanSubmissions is a shared helper that converts SQL rows into Submission
// structs, deserialising the JSON data column.
func scanSubmissions(rows *sql.Rows) ([]*Submission, error) {
	var subs []*Submission
	for rows.Next() {
		sub := &Submission{}
		var dataJSON string
		var ipAddr sql.NullString

		if err := rows.Scan(&sub.ID, &sub.FormID, &sub.PagePath, &dataJSON, &ipAddr, &sub.CreatedAt); err != nil {
			return nil, fmt.Errorf("forms: scan submission: %w", err)
		}

		if ipAddr.Valid {
			sub.IPAddress = ipAddr.String
		}

		if err := json.Unmarshal([]byte(dataJSON), &sub.Data); err != nil {
			return nil, fmt.Errorf("forms: unmarshal submission data: %w", err)
		}

		subs = append(subs, sub)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("forms: iterate submissions: %w", err)
	}

	return subs, nil
}
