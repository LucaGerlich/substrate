package api

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// createMultipartBody builds a multipart/form-data body with a single file field.
func createMultipartBody(t *testing.T, fieldName, fileName string, content []byte) (*bytes.Buffer, string) {
	t.Helper()

	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)

	part, err := writer.CreateFormFile(fieldName, fileName)
	require.NoError(t, err)

	_, err = io.Copy(part, bytes.NewReader(content))
	require.NoError(t, err)

	require.NoError(t, writer.Close())
	return &buf, writer.FormDataContentType()
}

func TestUploadMedia_Success(t *testing.T) {
	_, mux, tmpDir := setupTestAPI(t)

	// Create media directory.
	require.NoError(t, os.MkdirAll(filepath.Join(tmpDir, "media"), 0o755))

	fileContent := []byte("fake image data for testing")
	body, contentType := createMultipartBody(t, "file", "photo.jpg", fileContent)

	req := httptest.NewRequest(http.MethodPost, "/api/media", body)
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)

	var result map[string]string
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	assert.Contains(t, result, "filename")
	assert.Contains(t, result, "url")
	assert.True(t, strings.HasSuffix(result["filename"], ".jpg"))
	assert.True(t, strings.HasPrefix(result["url"], "/media/"))

	// Verify file exists on disk.
	_, err := os.Stat(filepath.Join(tmpDir, "media", result["filename"]))
	assert.NoError(t, err)
}

func TestUploadMedia_Deduplication(t *testing.T) {
	_, mux, tmpDir := setupTestAPI(t)

	require.NoError(t, os.MkdirAll(filepath.Join(tmpDir, "media"), 0o755))

	fileContent := []byte("identical content for dedup test")

	// Upload first time.
	body1, ct1 := createMultipartBody(t, "file", "img1.png", fileContent)
	req1 := httptest.NewRequest(http.MethodPost, "/api/media", body1)
	req1.Header.Set("Content-Type", ct1)
	rec1 := httptest.NewRecorder()
	mux.ServeHTTP(rec1, req1)
	assert.Equal(t, http.StatusOK, rec1.Code)

	var result1 map[string]string
	require.NoError(t, json.Unmarshal(rec1.Body.Bytes(), &result1))

	// Upload second time with same content.
	body2, ct2 := createMultipartBody(t, "file", "img2.png", fileContent)
	req2 := httptest.NewRequest(http.MethodPost, "/api/media", body2)
	req2.Header.Set("Content-Type", ct2)
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, req2)
	assert.Equal(t, http.StatusOK, rec2.Code)

	var result2 map[string]string
	require.NoError(t, json.Unmarshal(rec2.Body.Bytes(), &result2))

	// Same hash-based filename should be returned (extension matches first upload's ext).
	assert.Equal(t, result1["filename"], result2["filename"])
}

func TestUploadMedia_TooLarge(t *testing.T) {
	_, mux, tmpDir := setupTestAPI(t)

	require.NoError(t, os.MkdirAll(filepath.Join(tmpDir, "media"), 0o755))

	// Create a file > 10MB.
	largeContent := make([]byte, 11<<20)
	body, ct := createMultipartBody(t, "file", "huge.bin", largeContent)

	req := httptest.NewRequest(http.MethodPost, "/api/media", body)
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
}

func TestListMedia(t *testing.T) {
	_, mux, tmpDir := setupTestAPI(t)

	mediaDir := filepath.Join(tmpDir, "media")
	require.NoError(t, os.MkdirAll(mediaDir, 0o755))

	// Write sample files directly.
	require.NoError(t, os.WriteFile(filepath.Join(mediaDir, "abc123.jpg"), []byte("data1"), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(mediaDir, "def456.png"), []byte("data22"), 0o644))

	req := httptest.NewRequest(http.MethodGet, "/api/media", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)

	var items []map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &items))
	assert.Len(t, items, 2)

	for _, item := range items {
		assert.Contains(t, item, "filename")
		assert.Contains(t, item, "url")
		assert.Contains(t, item, "size")
	}
}

func TestDeleteMedia(t *testing.T) {
	_, mux, tmpDir := setupTestAPI(t)

	mediaDir := filepath.Join(tmpDir, "media")
	require.NoError(t, os.MkdirAll(mediaDir, 0o755))

	// Create a file to delete.
	require.NoError(t, os.WriteFile(filepath.Join(mediaDir, "to-delete.jpg"), []byte("data"), 0o644))

	req := httptest.NewRequest(http.MethodDelete, "/api/media/to-delete.jpg", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNoContent, rec.Code)

	// Verify file is gone.
	_, err := os.Stat(filepath.Join(mediaDir, "to-delete.jpg"))
	assert.True(t, os.IsNotExist(err))
}
