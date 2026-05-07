package forms

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/lucagerlich/substrate/internal/content"
)

// Handler returns an http.HandlerFunc that handles form POST submissions.
// It looks up the form schema from the site's pages, validates input, and
// saves to the database via the provided FormStore.
//
// The handler is intended to be registered at POST /forms/{formID}.
func Handler(site *content.Site, formStore *FormStore) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		formID := r.PathValue("formID")

		schema, page := findForm(site, formID)
		if schema == nil {
			http.Error(w, "form not found", http.StatusNotFound)
			return
		}

		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid form data", http.StatusBadRequest)
			return
		}

		// Honeypot spam protection: if the hidden "website_url" field is filled,
		// it's a bot. Accept silently (200 OK) but don't save the submission.
		if honeypot := r.FormValue("website_url"); honeypot != "" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusOK)
			fmt.Fprintf(w, `<!DOCTYPE html>
<html><head><title>Thank you</title></head>
<body><h1>Thank you!</h1><p>Your submission has been received.</p>
<p><a href="%s">Go back</a></p></body></html>`, page.Permalink)
			return
		}

		data, validationErr := validateForm(schema, r)
		if validationErr != "" {
			http.Error(w, validationErr, http.StatusBadRequest)
			return
		}

		sub := &Submission{
			FormID:    schema.ID,
			PagePath:  page.Permalink,
			Data:      data,
			IPAddress: clientIP(r),
		}

		if err := formStore.SaveSubmission(r.Context(), sub); err != nil {
			http.Error(w, "failed to save submission", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		fmt.Fprintf(w, `<!DOCTYPE html>
<html><head><title>Thank you</title></head>
<body><h1>Thank you!</h1><p>Your submission has been received.</p>
<p><a href="%s">Go back</a></p></body></html>`, page.Permalink)
	}
}

// findForm iterates the site's pages to find one whose Extra contains a form
// with the matching ID.
func findForm(site *content.Site, formID string) (*FormSchema, *content.Page) {
	for _, page := range site.Pages {
		schema := ParseSchema(page)
		if schema != nil && schema.ID == formID {
			return schema, page
		}
	}
	return nil, nil
}

// validateForm checks required fields and basic email format. It returns the
// collected form data and an empty string on success, or an error message
// on failure.
func validateForm(schema *FormSchema, r *http.Request) (map[string]string, string) {
	data := make(map[string]string)

	for _, field := range schema.Fields {
		value := strings.TrimSpace(r.FormValue(field.Name))
		data[field.Name] = value

		if field.Required && value == "" {
			return nil, fmt.Sprintf("field %q is required", field.Name)
		}

		if field.Type == "email" && value != "" && !isValidEmail(value) {
			return nil, fmt.Sprintf("field %q must be a valid email address", field.Name)
		}
	}

	return data, ""
}

// isValidEmail performs a basic email format check: non-empty local part,
// an '@' sign, and a domain containing at least one dot.
func isValidEmail(email string) bool {
	at := strings.LastIndex(email, "@")
	if at < 1 {
		return false
	}
	domain := email[at+1:]
	if len(domain) < 3 {
		return false
	}
	return strings.Contains(domain, ".")
}

// clientIP extracts the client IP from the request, stripping the port if
// present.
func clientIP(r *http.Request) string {
	addr := r.RemoteAddr
	if idx := strings.LastIndex(addr, ":"); idx != -1 {
		return addr[:idx]
	}
	return addr
}
