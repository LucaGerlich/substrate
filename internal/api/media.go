package api

import "net/http"

// listMedia returns all files in the media directory.
func (a *API) listMedia(w http.ResponseWriter, r *http.Request) {
	jsonError(w, http.StatusNotImplemented, "not implemented")
}

// uploadMedia handles multipart file upload to the media directory.
func (a *API) uploadMedia(w http.ResponseWriter, r *http.Request) {
	jsonError(w, http.StatusNotImplemented, "not implemented")
}

// deleteMedia removes a file from the media directory.
func (a *API) deleteMedia(w http.ResponseWriter, r *http.Request) {
	jsonError(w, http.StatusNotImplemented, "not implemented")
}
