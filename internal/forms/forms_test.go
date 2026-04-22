package forms

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/lucagerlich/substrate/internal/content"
	"github.com/lucagerlich/substrate/internal/store"
	"github.com/lucagerlich/substrate/migrations"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	_ "modernc.org/sqlite"
)

// ---------------------------------------------------------------------------
// Test helpers
// ---------------------------------------------------------------------------

func setupTestDB(t *testing.T) *sql.DB {
	t.Helper()

	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)

	ctx := context.Background()
	err = store.RunMigrations(ctx, db, migrations.SQLiteFS, "sqlite", "?")
	require.NoError(t, err)

	t.Cleanup(func() {
		db.Close()
	})

	return db
}

func pageWithForm(formMap map[string]any) *content.Page {
	return &content.Page{
		Title:     "Contact",
		Slug:      "contact",
		Permalink: "/contact",
		Extra:     map[string]any{"form": formMap},
	}
}

func contactFormMap() map[string]any {
	return map[string]any{
		"id": "contact",
		"fields": []any{
			map[string]any{
				"name":     "name",
				"type":     "text",
				"required": true,
			},
			map[string]any{
				"name":     "email",
				"type":     "email",
				"required": true,
			},
			map[string]any{
				"name":     "message",
				"type":     "textarea",
				"required": true,
			},
		},
		"submit": "Send Message",
	}
}

// ---------------------------------------------------------------------------
// Schema parsing tests
// ---------------------------------------------------------------------------

func TestParseSchema_ValidForm(t *testing.T) {
	page := pageWithForm(contactFormMap())

	schema := ParseSchema(page)

	require.NotNil(t, schema)
	assert.Equal(t, "contact", schema.ID)
	assert.Equal(t, "Send Message", schema.Submit)
	assert.Len(t, schema.Fields, 3)
}

func TestParseSchema_NoForm(t *testing.T) {
	page := &content.Page{
		Title: "About",
		Extra: map[string]any{},
	}

	schema := ParseSchema(page)

	assert.Nil(t, schema)
}

func TestParseSchema_NilExtra(t *testing.T) {
	page := &content.Page{
		Title: "About",
		Extra: nil,
	}

	schema := ParseSchema(page)

	assert.Nil(t, schema)
}

func TestParseSchema_MultipleFields(t *testing.T) {
	formMap := map[string]any{
		"id": "survey",
		"fields": []any{
			map[string]any{
				"name":     "name",
				"type":     "text",
				"required": true,
			},
			map[string]any{
				"name":     "email",
				"type":     "email",
				"required": true,
			},
			map[string]any{
				"name":     "feedback",
				"type":     "textarea",
				"required": false,
			},
			map[string]any{
				"name":    "category",
				"type":    "select",
				"options": []any{"bug", "feature", "other"},
			},
		},
		"submit": "Submit",
	}
	page := pageWithForm(formMap)

	schema := ParseSchema(page)

	require.NotNil(t, schema)
	assert.Len(t, schema.Fields, 4)

	assert.Equal(t, "name", schema.Fields[0].Name)
	assert.Equal(t, "text", schema.Fields[0].Type)

	assert.Equal(t, "email", schema.Fields[1].Name)
	assert.Equal(t, "email", schema.Fields[1].Type)

	assert.Equal(t, "feedback", schema.Fields[2].Name)
	assert.Equal(t, "textarea", schema.Fields[2].Type)

	assert.Equal(t, "category", schema.Fields[3].Name)
	assert.Equal(t, "select", schema.Fields[3].Type)
	assert.Equal(t, []string{"bug", "feature", "other"}, schema.Fields[3].Options)
}

func TestParseSchema_RequiredFlag(t *testing.T) {
	formMap := map[string]any{
		"id": "test",
		"fields": []any{
			map[string]any{
				"name":     "required_field",
				"type":     "text",
				"required": true,
			},
			map[string]any{
				"name": "optional_field",
				"type": "text",
			},
		},
		"submit": "Go",
	}
	page := pageWithForm(formMap)

	schema := ParseSchema(page)

	require.NotNil(t, schema)
	require.Len(t, schema.Fields, 2)
	assert.True(t, schema.Fields[0].Required)
	assert.False(t, schema.Fields[1].Required)
}

// ---------------------------------------------------------------------------
// Store tests
// ---------------------------------------------------------------------------

func TestSaveSubmission_Success(t *testing.T) {
	db := setupTestDB(t)
	fs := NewFormStore(db)
	ctx := context.Background()

	sub := &Submission{
		FormID:    "contact",
		PagePath:  "/contact",
		Data:      map[string]string{"name": "Alice", "email": "alice@example.com"},
		IPAddress: "127.0.0.1",
	}

	err := fs.SaveSubmission(ctx, sub)
	require.NoError(t, err)
	assert.NotZero(t, sub.ID)

	subs, err := fs.ListSubmissions(ctx, "contact")
	require.NoError(t, err)
	require.Len(t, subs, 1)
	assert.Equal(t, "contact", subs[0].FormID)
	assert.Equal(t, "/contact", subs[0].PagePath)
	assert.Equal(t, "Alice", subs[0].Data["name"])
	assert.Equal(t, "alice@example.com", subs[0].Data["email"])
	assert.Equal(t, "127.0.0.1", subs[0].IPAddress)
	assert.False(t, subs[0].CreatedAt.IsZero())
}

func TestListSubmissions_ByFormID(t *testing.T) {
	db := setupTestDB(t)
	fs := NewFormStore(db)
	ctx := context.Background()

	sub1 := &Submission{
		FormID:   "contact",
		PagePath: "/contact",
		Data:     map[string]string{"name": "Alice"},
	}
	sub2 := &Submission{
		FormID:   "feedback",
		PagePath: "/feedback",
		Data:     map[string]string{"comment": "Great!"},
	}
	sub3 := &Submission{
		FormID:   "contact",
		PagePath: "/contact",
		Data:     map[string]string{"name": "Bob"},
	}

	require.NoError(t, fs.SaveSubmission(ctx, sub1))
	require.NoError(t, fs.SaveSubmission(ctx, sub2))
	require.NoError(t, fs.SaveSubmission(ctx, sub3))

	contactSubs, err := fs.ListSubmissions(ctx, "contact")
	require.NoError(t, err)
	assert.Len(t, contactSubs, 2)

	feedbackSubs, err := fs.ListSubmissions(ctx, "feedback")
	require.NoError(t, err)
	assert.Len(t, feedbackSubs, 1)
}

func TestListAllSubmissions(t *testing.T) {
	db := setupTestDB(t)
	fs := NewFormStore(db)
	ctx := context.Background()

	sub1 := &Submission{
		FormID:   "contact",
		PagePath: "/contact",
		Data:     map[string]string{"name": "Alice"},
	}
	sub2 := &Submission{
		FormID:   "feedback",
		PagePath: "/feedback",
		Data:     map[string]string{"comment": "Nice"},
	}

	require.NoError(t, fs.SaveSubmission(ctx, sub1))
	require.NoError(t, fs.SaveSubmission(ctx, sub2))

	all, err := fs.ListAllSubmissions(ctx)
	require.NoError(t, err)
	assert.Len(t, all, 2)
}

func TestDeleteSubmission(t *testing.T) {
	db := setupTestDB(t)
	fs := NewFormStore(db)
	ctx := context.Background()

	sub := &Submission{
		FormID:   "contact",
		PagePath: "/contact",
		Data:     map[string]string{"name": "Alice"},
	}
	require.NoError(t, fs.SaveSubmission(ctx, sub))
	require.NotZero(t, sub.ID)

	err := fs.DeleteSubmission(ctx, sub.ID)
	require.NoError(t, err)

	subs, err := fs.ListSubmissions(ctx, "contact")
	require.NoError(t, err)
	assert.Empty(t, subs)
}

func TestCountSubmissions(t *testing.T) {
	db := setupTestDB(t)
	fs := NewFormStore(db)
	ctx := context.Background()

	count, err := fs.CountSubmissions(ctx)
	require.NoError(t, err)
	assert.Equal(t, 0, count)

	require.NoError(t, fs.SaveSubmission(ctx, &Submission{
		FormID:   "contact",
		PagePath: "/contact",
		Data:     map[string]string{"name": "Alice"},
	}))
	require.NoError(t, fs.SaveSubmission(ctx, &Submission{
		FormID:   "feedback",
		PagePath: "/feedback",
		Data:     map[string]string{"comment": "Hi"},
	}))

	count, err = fs.CountSubmissions(ctx)
	require.NoError(t, err)
	assert.Equal(t, 2, count)
}

// ---------------------------------------------------------------------------
// Handler tests
// ---------------------------------------------------------------------------

func newTestSite() *content.Site {
	return &content.Site{
		Pages: []*content.Page{
			{
				Title:     "Contact",
				Slug:      "contact",
				Permalink: "/contact",
				Extra: map[string]any{
					"form": contactFormMap(),
				},
			},
			{
				Title:     "About",
				Slug:      "about",
				Permalink: "/about",
				Extra:     map[string]any{},
			},
		},
	}
}

func postForm(t *testing.T, handler http.Handler, formID string, values url.Values) *httptest.ResponseRecorder {
	t.Helper()

	body := values.Encode()
	req := httptest.NewRequest(http.MethodPost, "/forms/"+formID, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetPathValue("formID", formID)
	req.RemoteAddr = "192.168.1.1:12345"

	rr := httptest.NewRecorder()
	handler.ServeHTTP(rr, req)
	return rr
}

func TestFormHandler_ValidSubmission(t *testing.T) {
	db := setupTestDB(t)
	fs := NewFormStore(db)
	site := newTestSite()

	handler := Handler(site, fs)

	values := url.Values{
		"name":    {"Alice"},
		"email":   {"alice@example.com"},
		"message": {"Hello!"},
	}

	rr := postForm(t, handler, "contact", values)

	assert.Equal(t, http.StatusOK, rr.Code)

	// Verify submission was persisted.
	subs, err := fs.ListSubmissions(context.Background(), "contact")
	require.NoError(t, err)
	require.Len(t, subs, 1)
	assert.Equal(t, "Alice", subs[0].Data["name"])
	assert.Equal(t, "alice@example.com", subs[0].Data["email"])
	assert.Equal(t, "Hello!", subs[0].Data["message"])
}

func TestFormHandler_MissingRequiredField(t *testing.T) {
	db := setupTestDB(t)
	fs := NewFormStore(db)
	site := newTestSite()

	handler := Handler(site, fs)

	values := url.Values{
		"name":  {"Alice"},
		"email": {"alice@example.com"},
		// "message" is missing but required
	}

	rr := postForm(t, handler, "contact", values)

	assert.Equal(t, http.StatusBadRequest, rr.Code)

	// No submission should be persisted.
	subs, err := fs.ListSubmissions(context.Background(), "contact")
	require.NoError(t, err)
	assert.Empty(t, subs)
}

func TestFormHandler_InvalidEmail(t *testing.T) {
	db := setupTestDB(t)
	fs := NewFormStore(db)
	site := newTestSite()

	handler := Handler(site, fs)

	values := url.Values{
		"name":    {"Alice"},
		"email":   {"not-an-email"},
		"message": {"Hello!"},
	}

	rr := postForm(t, handler, "contact", values)

	assert.Equal(t, http.StatusBadRequest, rr.Code)
}

func TestFormHandler_UnknownFormID(t *testing.T) {
	db := setupTestDB(t)
	fs := NewFormStore(db)
	site := newTestSite()

	handler := Handler(site, fs)

	values := url.Values{
		"name": {"Alice"},
	}

	rr := postForm(t, handler, "nonexistent", values)

	assert.Equal(t, http.StatusNotFound, rr.Code)
}

// ---------------------------------------------------------------------------
// Submission Data JSON round-trip test
// ---------------------------------------------------------------------------

func TestSubmissionDataJSON(t *testing.T) {
	data := map[string]string{"name": "Alice", "email": "alice@example.com"}

	encoded, err := json.Marshal(data)
	require.NoError(t, err)

	var decoded map[string]string
	err = json.Unmarshal(encoded, &decoded)
	require.NoError(t, err)

	assert.Equal(t, data, decoded)
}
