package logging

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"
)

func TestSetOutputAndLevels(t *testing.T) {
	var buf bytes.Buffer
	SetOutput(&buf, slog.LevelInfo)
	t.Cleanup(func() { SetOutput(nil, slog.LevelInfo) })

	Debug("ignored debug", "k", "v")
	Info("ble connected", "device", "24:AC:AC:24:F1:BD")
	Warn("ble disconnected", "reason", "timeout")
	Error("shelly failed", "err", "no route to host")

	out := buf.String()
	if strings.Contains(out, "ignored debug") {
		t.Fatalf("expected debug message to be filtered out, got %q", out)
	}
	for _, want := range []string{"time=", "level=INFO", "ble connected", "24:AC:AC:24:F1:BD", "level=WARN", "ble disconnected", "level=ERROR", "shelly failed"} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in log output, got %q", want, out)
		}
	}
}

func TestEnableStderrAndLogger(t *testing.T) {
	EnableStderr(slog.LevelError)
	t.Cleanup(func() { SetOutput(nil, slog.LevelInfo) })
	if Logger() == nil {
		t.Fatal("expected non-nil logger")
	}
}
