package devwatch

import (
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// helper: write a file, creating parent dirs as needed.
func writeFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
	return path
}

// helper: set up theme and content dirs with initial files.
func setupDirs(t *testing.T) (themeDir, contentDir string) {
	t.Helper()
	themeDir = filepath.Join(t.TempDir(), "theme")
	contentDir = filepath.Join(t.TempDir(), "content")
	require.NoError(t, os.MkdirAll(themeDir, 0o755))
	require.NoError(t, os.MkdirAll(contentDir, 0o755))

	writeFile(t, themeDir, "base.html", "<html></html>")
	writeFile(t, contentDir, "index.md", "# Hello")

	return themeDir, contentDir
}

func TestWatcher_DetectsTemplateChange(t *testing.T) {
	themeDir, contentDir := setupDirs(t)

	themeFired := make(chan struct{}, 1)
	cb := Callbacks{
		OnThemeChange: func() error {
			select {
			case themeFired <- struct{}{}:
			default:
			}
			return nil
		},
		OnContentChange: func(_ string) error { return nil },
	}

	w, err := New(themeDir, contentDir, cb)
	require.NoError(t, err)
	require.NoError(t, w.Start())
	defer w.Stop()

	// Give the watcher time to initialize.
	time.Sleep(200 * time.Millisecond)

	// Modify the HTML file.
	writeFile(t, themeDir, "base.html", "<html><body>updated</body></html>")

	select {
	case <-themeFired:
		// Success.
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for theme change callback")
	}
}

func TestWatcher_DetectsCSSChange(t *testing.T) {
	themeDir, contentDir := setupDirs(t)

	// Create a static subdir with CSS.
	staticDir := filepath.Join(themeDir, "static")
	require.NoError(t, os.MkdirAll(staticDir, 0o755))
	writeFile(t, themeDir, "static/style.css", "body{}")

	themeFired := make(chan struct{}, 1)
	cb := Callbacks{
		OnThemeChange: func() error {
			select {
			case themeFired <- struct{}{}:
			default:
			}
			return nil
		},
		OnContentChange: func(_ string) error { return nil },
	}

	w, err := New(themeDir, contentDir, cb)
	require.NoError(t, err)
	require.NoError(t, w.Start())
	defer w.Stop()

	time.Sleep(200 * time.Millisecond)

	// Modify the CSS file.
	writeFile(t, themeDir, "static/style.css", "body{color:red}")

	select {
	case <-themeFired:
		// Success.
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for CSS change callback")
	}
}

func TestWatcher_DetectsContentChange(t *testing.T) {
	themeDir, contentDir := setupDirs(t)

	contentFired := make(chan string, 1)
	cb := Callbacks{
		OnThemeChange: func() error { return nil },
		OnContentChange: func(path string) error {
			select {
			case contentFired <- path:
			default:
			}
			return nil
		},
	}

	w, err := New(themeDir, contentDir, cb)
	require.NoError(t, err)
	require.NoError(t, w.Start())
	defer w.Stop()

	time.Sleep(200 * time.Millisecond)

	// Modify the Markdown file.
	writeFile(t, contentDir, "index.md", "# Updated")

	select {
	case path := <-contentFired:
		assert.Contains(t, path, "index.md")
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for content change callback")
	}
}

func TestWatcher_IgnoresNonWatchedExtensions(t *testing.T) {
	themeDir, contentDir := setupDirs(t)

	writeFile(t, themeDir, "notes.txt", "ignore me")

	var callCount atomic.Int32
	cb := Callbacks{
		OnThemeChange: func() error {
			callCount.Add(1)
			return nil
		},
		OnContentChange: func(_ string) error {
			callCount.Add(1)
			return nil
		},
	}

	w, err := New(themeDir, contentDir, cb)
	require.NoError(t, err)
	require.NoError(t, w.Start())
	defer w.Stop()

	time.Sleep(200 * time.Millisecond)

	// Modify a .txt file (should be ignored).
	writeFile(t, themeDir, "notes.txt", "still ignore me")

	// Wait a bit to make sure no callback fires.
	time.Sleep(500 * time.Millisecond)
	assert.Equal(t, int32(0), callCount.Load(), "expected no callbacks for .txt file")
}

func TestWatcher_Stop(t *testing.T) {
	themeDir, contentDir := setupDirs(t)

	cb := Callbacks{
		OnThemeChange:   func() error { return nil },
		OnContentChange: func(_ string) error { return nil },
	}

	w, err := New(themeDir, contentDir, cb)
	require.NoError(t, err)
	require.NoError(t, w.Start())

	// Get goroutine count before stop.
	goroutinesBefore := runtime.NumGoroutine()

	err = w.Stop()
	require.NoError(t, err)

	// Give goroutines time to wind down.
	time.Sleep(200 * time.Millisecond)

	goroutinesAfter := runtime.NumGoroutine()
	// The watcher goroutine should have exited. Allow some slack for
	// runtime goroutines but the count should not have grown.
	assert.LessOrEqual(t, goroutinesAfter, goroutinesBefore,
		"goroutine count should not increase after Stop()")
}

func TestWatcher_DetectsContentInSubdir(t *testing.T) {
	themeDir, contentDir := setupDirs(t)

	// Create a subdirectory with content.
	postsDir := filepath.Join(contentDir, "posts")
	require.NoError(t, os.MkdirAll(postsDir, 0o755))
	writeFile(t, contentDir, "posts/hello.md", "# Hello")

	contentFired := make(chan string, 1)
	cb := Callbacks{
		OnThemeChange: func() error { return nil },
		OnContentChange: func(path string) error {
			select {
			case contentFired <- path:
			default:
			}
			return nil
		},
	}

	w, err := New(themeDir, contentDir, cb)
	require.NoError(t, err)
	require.NoError(t, w.Start())
	defer w.Stop()

	time.Sleep(200 * time.Millisecond)

	// Modify the file in subdirectory.
	writeFile(t, contentDir, "posts/hello.md", "# Hello Updated")

	select {
	case path := <-contentFired:
		assert.Contains(t, path, "hello.md")
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for subdirectory content change callback")
	}
}
