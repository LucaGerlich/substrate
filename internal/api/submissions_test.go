package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestListSubmissions_Empty(t *testing.T) {
	_, mux, _ := setupTestAPI(t)

	req := httptest.NewRequest(http.MethodGet, "/api/submissions", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)

	var items []map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &items))
	assert.Empty(t, items)
}

func TestListSubmissions_WithData(t *testing.T) {
	api, mux, _ := setupTestAPI(t)

	// Insert test submissions directly into the database.
	db := api.store.DB()
	_, err := db.ExecContext(context.Background(),
		`INSERT INTO submissions (form_id, page_path, data, ip_address) VALUES (?, ?, ?, ?)`,
		"contact", "/contact", `{"name":"Alice","message":"Hello"}`, "127.0.0.1",
	)
	require.NoError(t, err)

	_, err = db.ExecContext(context.Background(),
		`INSERT INTO submissions (form_id, page_path, data, ip_address) VALUES (?, ?, ?, ?)`,
		"newsletter", "/", `{"email":"bob@example.com"}`, "192.168.1.1",
	)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodGet, "/api/submissions", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)

	var items []map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &items))
	assert.Len(t, items, 2)

	for _, item := range items {
		assert.Contains(t, item, "id")
		assert.Contains(t, item, "form_id")
		assert.Contains(t, item, "page_path")
		assert.Contains(t, item, "data")
		assert.Contains(t, item, "created_at")
	}
}

func TestDeleteSubmission(t *testing.T) {
	api, mux, _ := setupTestAPI(t)

	db := api.store.DB()
	result, err := db.ExecContext(context.Background(),
		`INSERT INTO submissions (form_id, page_path, data) VALUES (?, ?, ?)`,
		"contact", "/contact", `{"name":"Test"}`,
	)
	require.NoError(t, err)
	id, err := result.LastInsertId()
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/submissions/%d", id), nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNoContent, rec.Code)

	// Verify it is gone.
	listReq := httptest.NewRequest(http.MethodGet, "/api/submissions", nil)
	listRec := httptest.NewRecorder()
	mux.ServeHTTP(listRec, listReq)

	var items []map[string]any
	require.NoError(t, json.Unmarshal(listRec.Body.Bytes(), &items))
	assert.Empty(t, items)
}

func TestDeleteSubmission_NotFound(t *testing.T) {
	_, mux, _ := setupTestAPI(t)

	req := httptest.NewRequest(http.MethodDelete, "/api/submissions/99999", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)
}
