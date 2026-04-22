package api

import "net/http"

// getSettings returns all settings from the store.
func (a *API) getSettings(w http.ResponseWriter, r *http.Request) {
	jsonError(w, http.StatusNotImplemented, "not implemented")
}

// updateSettings writes key-value pairs to the store and site.toml.
func (a *API) updateSettings(w http.ResponseWriter, r *http.Request) {
	jsonError(w, http.StatusNotImplemented, "not implemented")
}
