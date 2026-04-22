package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// getSettings returns all settings from the store as a JSON object.
func (a *API) getSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := a.store.ListSettings(r.Context())
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to list settings")
		return
	}

	jsonResponse(w, http.StatusOK, settings)
}

// updateSettings writes key-value pairs to the store and updates site.toml.
func (a *API) updateSettings(w http.ResponseWriter, r *http.Request) {
	var payload map[string]string
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		jsonError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	ctx := r.Context()

	for key, value := range payload {
		if err := a.store.SetSetting(ctx, key, value); err != nil {
			jsonError(w, http.StatusInternalServerError, "failed to save setting: "+key)
			return
		}
	}

	// Update site.toml with the new settings.
	if err := a.writeSiteToml(ctx); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to update site.toml")
		return
	}

	if err := a.gitRepo.CommitAll("settings: update"); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to commit settings")
		return
	}

	// Return updated settings.
	settings, err := a.store.ListSettings(ctx)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to list settings")
		return
	}

	jsonResponse(w, http.StatusOK, settings)
}

// writeSiteToml reads all settings from the store and writes them to site.toml.
func (a *API) writeSiteToml(ctx context.Context) error {
	settings, err := a.store.ListSettings(ctx)
	if err != nil {
		return err
	}

	return writeSiteTomlFile(filepath.Join(a.siteDir, "site.toml"), settings)
}

// writeSiteTomlFile writes settings as a TOML file.
func writeSiteTomlFile(path string, settings map[string]string) error {
	var b strings.Builder
	for key, value := range settings {
		b.WriteString(key)
		b.WriteString(" = \"")
		b.WriteString(escapeTomlString(value))
		b.WriteString("\"\n")
	}

	return os.WriteFile(path, []byte(b.String()), 0o644)
}

// escapeTomlString escapes special characters in a TOML string value.
func escapeTomlString(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	s = strings.ReplaceAll(s, "\n", "\\n")
	s = strings.ReplaceAll(s, "\r", "\\r")
	s = strings.ReplaceAll(s, "\t", "\\t")
	return s
}
