package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetSettings_Empty(t *testing.T) {
	_, mux, _ := setupTestAPI(t)

	req := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)

	var result map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	assert.Empty(t, result)
}

func TestUpdateSettings(t *testing.T) {
	api, mux, tmpDir := setupTestAPI(t)

	// Pre-create a site.toml so update can modify it.
	require.NoError(t, os.WriteFile(filepath.Join(tmpDir, "site.toml"), []byte("title = \"Old\"\n"), 0o644))

	// Seed initial commit with site.toml.
	require.NoError(t, api.gitRepo.CommitAll("add site.toml"))

	payload := map[string]string{
		"site_title":       "My CMS",
		"site_description": "A substrate site",
	}
	body, err := json.Marshal(payload)
	require.NoError(t, err)

	req := httptest.NewRequest(http.MethodPut, "/api/settings", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)

	// Verify settings were stored.
	val, err := api.store.GetSetting(context.Background(), "site_title")
	require.NoError(t, err)
	assert.Equal(t, "My CMS", val)

	val, err = api.store.GetSetting(context.Background(), "site_description")
	require.NoError(t, err)
	assert.Equal(t, "A substrate site", val)

	// Verify they appear in GET response.
	getReq := httptest.NewRequest(http.MethodGet, "/api/settings", nil)
	getRec := httptest.NewRecorder()
	mux.ServeHTTP(getRec, getReq)

	var settings map[string]string
	require.NoError(t, json.Unmarshal(getRec.Body.Bytes(), &settings))
	assert.Equal(t, "My CMS", settings["site_title"])
	assert.Equal(t, "A substrate site", settings["site_description"])
}
