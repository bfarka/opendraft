package logging

import (
	"io"
	"log/slog"
	"os"
	"sync/atomic"
)

var current atomic.Pointer[slog.Logger]

func init() {
	current.Store(slog.New(slog.NewTextHandler(io.Discard, nil)))
}

// EnableStderr configures structured text logging with timestamps to os.Stderr.
// Call this in headless/server modes; TUI mode leaves logging disabled to avoid
// corrupting the terminal alt-screen.
func EnableStderr(level slog.Level) {
	SetOutput(os.Stderr, level)
}

// SetOutput configures structured text logging with timestamps to w.
func SetOutput(w io.Writer, level slog.Level) {
	if w == nil {
		w = io.Discard
	}
	h := slog.NewTextHandler(w, &slog.HandlerOptions{Level: level})
	current.Store(slog.New(h))
}

// Logger returns the active process-wide structured logger.
func Logger() *slog.Logger {
	return current.Load()
}

// Debug logs a debug message with optional structured key-value attributes.
func Debug(msg string, args ...any) {
	current.Load().Debug(msg, args...)
}

// Info logs an informational message with optional structured key-value attributes.
func Info(msg string, args ...any) {
	current.Load().Info(msg, args...)
}

// Warn logs a warning message with optional structured key-value attributes.
func Warn(msg string, args ...any) {
	current.Load().Warn(msg, args...)
}

// Error logs an error message with optional structured key-value attributes.
func Error(msg string, args ...any) {
	current.Load().Error(msg, args...)
}
