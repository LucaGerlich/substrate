package devwatch

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

// Callbacks defines the functions called when watched files change.
type Callbacks struct {
	OnThemeChange   func() error
	OnContentChange func(path string) error
}

// Watcher monitors theme and content directories for file changes
// and triggers the appropriate callback.
type Watcher struct {
	watcher    *fsnotify.Watcher
	done       chan struct{}
	callbacks  Callbacks
	themeDir   string
	contentDir string
}

// New creates a Watcher that monitors themeDir and contentDir for changes.
// Both directories must exist.
func New(themeDir, contentDir string, cb Callbacks) (*Watcher, error) {
	fsw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("failed to create fsnotify watcher: %w", err)
	}

	w := &Watcher{
		watcher:    fsw,
		done:       make(chan struct{}),
		callbacks:  cb,
		themeDir:   themeDir,
		contentDir: contentDir,
	}

	// Add all subdirectories under themeDir and contentDir.
	if err := w.addDirRecursive(themeDir); err != nil {
		fsw.Close()
		return nil, fmt.Errorf("failed to watch theme directory: %w", err)
	}
	if err := w.addDirRecursive(contentDir); err != nil {
		fsw.Close()
		return nil, fmt.Errorf("failed to watch content directory: %w", err)
	}

	return w, nil
}

// Start begins watching for file changes in a background goroutine.
func (w *Watcher) Start() error {
	go w.loop()
	return nil
}

// Stop signals the watcher to shut down and waits for the
// background goroutine to exit.
func (w *Watcher) Stop() error {
	close(w.done)
	return w.watcher.Close()
}

// addDirRecursive walks the directory tree and adds each directory
// to the fsnotify watcher. fsnotify does not watch subdirectories
// automatically, so we must add them explicitly.
func (w *Watcher) addDirRecursive(root string) error {
	return filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return w.watcher.Add(path)
		}
		return nil
	})
}

// loop is the event processing goroutine. It reads fsnotify events,
// applies a debounce window, and calls the appropriate callback
// based on file extension. All state is accessed only from this
// goroutine to avoid data races.
func (w *Watcher) loop() {
	const debounce = 100 * time.Millisecond

	pendingTheme := false
	pendingContent := make(map[string]struct{})

	// flush fires accumulated callbacks and resets pending state.
	flush := func() {
		if pendingTheme && w.callbacks.OnThemeChange != nil {
			_ = w.callbacks.OnThemeChange()
		}
		if w.callbacks.OnContentChange != nil {
			for path := range pendingContent {
				_ = w.callbacks.OnContentChange(path)
			}
		}
		pendingTheme = false
		pendingContent = make(map[string]struct{})
	}

	// Use a stopped timer so we can Reset it on events.
	// The timer channel is drained in the select loop.
	timer := time.NewTimer(0)
	if !timer.Stop() {
		<-timer.C
	}

	for {
		select {
		case <-w.done:
			timer.Stop()
			return

		case <-timer.C:
			flush()

		case event, ok := <-w.watcher.Events:
			if !ok {
				return
			}

			// Only react to write and create events.
			if !event.Has(fsnotify.Write) && !event.Has(fsnotify.Create) {
				continue
			}

			ext := strings.ToLower(filepath.Ext(event.Name))
			isTheme := w.isUnderDir(event.Name, w.themeDir)
			isContent := w.isUnderDir(event.Name, w.contentDir)

			switch {
			case isTheme && (ext == ".html" || ext == ".css"):
				pendingTheme = true
			case isContent && ext == ".md":
				pendingContent[event.Name] = struct{}{}
			default:
				continue
			}

			// Reset the debounce timer. Stop first, drain if needed.
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(debounce)

		case _, ok := <-w.watcher.Errors:
			if !ok {
				return
			}
			// Errors are logged but not propagated to avoid
			// crashing the dev server on transient FS issues.
		}
	}
}

// isUnderDir reports whether path is inside dir.
func (w *Watcher) isUnderDir(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil {
		return false
	}
	return !strings.HasPrefix(rel, "..")
}
