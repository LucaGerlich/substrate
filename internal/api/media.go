package api

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/disintegration/imaging"
)

// mediaItem is the JSON shape for a single media file.
type mediaItem struct {
	Filename string `json:"filename"`
	URL      string `json:"url"`
	Size     int64  `json:"size"`
}

// maxUploadSize is the maximum allowed upload size (10 MB).
const maxUploadSize = 10 << 20

// imageExtensions lists extensions eligible for resize.
var imageExtensions = map[string]bool{
	".jpg":  true,
	".jpeg": true,
	".png":  true,
	".gif":  true,
}

// maxImageWidth is the maximum width for uploaded images.
const maxImageWidth = 2000

// uploadMedia handles multipart file upload with content-hashed filenames.
func (a *API) uploadMedia(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize)

	if err := r.ParseMultipartForm(maxUploadSize); err != nil {
		jsonError(w, http.StatusRequestEntityTooLarge, "file too large (max 10MB)")
		return
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		jsonError(w, http.StatusBadRequest, "missing file field")
		return
	}
	defer file.Close()

	fileBytes, err := io.ReadAll(file)
	if err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to read uploaded file")
		return
	}

	// Compute content hash for filename.
	hash := sha256.Sum256(fileBytes)
	hashHex := hex.EncodeToString(hash[:8]) // first 8 bytes = 16 hex chars

	ext := strings.ToLower(filepath.Ext(header.Filename))
	filename := hashHex + ext

	mediaDir := filepath.Join(a.siteDir, "media")
	if err := os.MkdirAll(mediaDir, 0o755); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to create media directory")
		return
	}

	destPath := filepath.Join(mediaDir, filename)

	// Check for deduplication: if file already exists, skip writing.
	if _, statErr := os.Stat(destPath); statErr == nil {
		jsonResponse(w, http.StatusOK, map[string]string{
			"filename": filename,
			"url":      "/media/" + filename,
		})
		return
	}

	if err := os.WriteFile(destPath, fileBytes, 0o644); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to write file")
		return
	}

	// Resize images if wider than maxImageWidth, and generate thumbnails.
	var thumbnails map[string]string
	if imageExtensions[ext] {
		if resizeErr := resizeIfNeeded(destPath); resizeErr != nil {
			// Non-fatal: log but don't fail the upload.
			fmt.Fprintf(os.Stderr, "media: resize warning: %v\n", resizeErr)
		}
		thumbnails = generateThumbnails(destPath, mediaDir, hashHex, ext)
	}

	if err := a.gitRepo.CommitAll("media: upload " + filename); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to commit media")
		return
	}

	resp := map[string]any{
		"filename": filename,
		"url":      "/media/" + filename,
	}
	if thumbnails != nil {
		resp["thumbnails"] = thumbnails
	}
	jsonResponse(w, http.StatusOK, resp)
}

// listMedia returns all files in the media/ directory.
func (a *API) listMedia(w http.ResponseWriter, r *http.Request) {
	mediaDir := filepath.Join(a.siteDir, "media")

	entries, err := os.ReadDir(mediaDir)
	if err != nil {
		if os.IsNotExist(err) {
			jsonResponse(w, http.StatusOK, []mediaItem{})
			return
		}
		jsonError(w, http.StatusInternalServerError, "failed to read media directory")
		return
	}

	items := make([]mediaItem, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		info, infoErr := entry.Info()
		if infoErr != nil {
			continue
		}

		items = append(items, mediaItem{
			Filename: entry.Name(),
			URL:      "/media/" + entry.Name(),
			Size:     info.Size(),
		})
	}

	jsonResponse(w, http.StatusOK, items)
}

// deleteMedia removes a file from the media/ directory and commits.
func (a *API) deleteMedia(w http.ResponseWriter, r *http.Request) {
	filename := r.PathValue("filename")
	if filename == "" {
		jsonError(w, http.StatusBadRequest, "filename is required")
		return
	}

	// Prevent path traversal.
	if strings.Contains(filename, "/") || strings.Contains(filename, "..") {
		jsonError(w, http.StatusBadRequest, "invalid filename")
		return
	}

	absPath := filepath.Join(a.siteDir, "media", filename)

	if _, err := os.Stat(absPath); os.IsNotExist(err) {
		jsonError(w, http.StatusNotFound, "file not found")
		return
	}

	if err := os.Remove(absPath); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to delete file")
		return
	}

	if err := a.gitRepo.CommitAll("media: delete " + filename); err != nil {
		jsonError(w, http.StatusInternalServerError, "failed to commit deletion")
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

// thumbnailWidths are the widths at which thumbnails are generated.
var thumbnailWidths = []int{300, 600}

// generateThumbnails creates resized variants of an image.
// Returns a map of width -> URL for the generated thumbnails.
// Non-fatal: if any thumbnail fails, it is simply omitted from the result.
func generateThumbnails(srcPath, mediaDir, hashHex, ext string) map[string]string {
	img, err := imaging.Open(srcPath)
	if err != nil {
		return nil
	}

	result := make(map[string]string)
	for _, width := range thumbnailWidths {
		// Don't upscale: skip if original is smaller than thumbnail width.
		if img.Bounds().Dx() <= width {
			continue
		}

		thumb := imaging.Resize(img, width, 0, imaging.Lanczos)
		thumbName := fmt.Sprintf("%s_%d%s", hashHex, width, ext)
		thumbPath := filepath.Join(mediaDir, thumbName)

		if err := imaging.Save(thumb, thumbPath); err != nil {
			continue
		}
		result[fmt.Sprintf("%d", width)] = "/media/" + thumbName
	}

	if len(result) == 0 {
		return nil
	}
	return result
}

// resizeIfNeeded opens an image and resizes it if the width exceeds maxImageWidth.
func resizeIfNeeded(path string) error {
	img, err := imaging.Open(path)
	if err != nil {
		return fmt.Errorf("open image: %w", err)
	}

	bounds := img.Bounds()
	if bounds.Dx() <= maxImageWidth {
		return nil
	}

	resized := imaging.Resize(img, maxImageWidth, 0, imaging.Lanczos)

	if err := imaging.Save(resized, path); err != nil {
		return fmt.Errorf("save resized image: %w", err)
	}

	return nil
}
