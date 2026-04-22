package api

import "net/http"

// listSubmissions returns all submissions from the database.
func (a *API) listSubmissions(w http.ResponseWriter, r *http.Request) {
	jsonError(w, http.StatusNotImplemented, "not implemented")
}

// deleteSubmission removes a submission by ID.
func (a *API) deleteSubmission(w http.ResponseWriter, r *http.Request) {
	jsonError(w, http.StatusNotImplemented, "not implemented")
}
