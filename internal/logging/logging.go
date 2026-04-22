package logging

import (
	"log/slog"
	"os"
)

// Setup configures the global slog logger.
// Dev mode: text handler, debug level.
// Prod mode: JSON handler, info level.
func Setup(dev bool) {
	var handler slog.Handler
	if dev {
		handler = slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelDebug})
	} else {
		handler = slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})
	}
	slog.SetDefault(slog.New(handler))
}
