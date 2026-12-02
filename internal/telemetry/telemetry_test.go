package telemetry

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	otellog "go.opentelemetry.io/otel/log"
)

func TestResolveOptionsPrecedence(t *testing.T) {
	t.Setenv("OPENDRAFT_OTEL_TOKEN", "env-token")
	t.Setenv("DT_API_TOKEN", "dt-token")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "https://env.live.dynatrace.com/api/v2/otlp")
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "X-Custom=abc")

	endpoint, headers := ResolveOptions(Config{
		Endpoint: "https://cfg.live.dynatrace.com/api/v2/otlp",
		Token:    "cfg-token",
	})
	if endpoint != "https://cfg.live.dynatrace.com/api/v2/otlp" {
		t.Fatalf("expected config endpoint to win, got %q", endpoint)
	}
	if headers["Authorization"] != "Api-Token env-token" {
		t.Fatalf("expected OPENDRAFT_OTEL_TOKEN to win, got %q", headers["Authorization"])
	}
	if headers["X-Custom"] != "abc" {
		t.Fatalf("expected custom header preserved, got %q", headers["X-Custom"])
	}
}

func TestManagerEnableDisableAndExport(t *testing.T) {
	var mu sync.Mutex
	var metricHits, logHits int
	var gotAuth string
	var gotContentType string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		mu.Lock()
		gotAuth = r.Header.Get("Authorization")
		gotContentType = r.Header.Get("Content-Type")
		switch r.URL.Path {
		case "/v1/metrics":
			metricHits++
		case "/v1/logs":
			logHits++
		}
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	mgr := NewManager(Config{
		Endpoint:        srv.URL,
		Token:           "dt0c01.testtoken",
		IntervalSeconds: 1,
		ServiceVersion:  "v1.2.3",
	}, func() LoopState {
		return LoopState{
			Running:      true,
			Mode:         "AUTO",
			BPM:          142,
			EffectiveBPM: 145,
			WindowCount:  12,
			HRConnected:  true,
			TargetSpeed:  60,
			AppliedSpeed: 60,
		}
	})

	if st := mgr.Status(); st.Enabled {
		t.Fatalf("expected manager to start disabled")
	}

	ctx := context.Background()
	if err := mgr.Enable(ctx); err != nil {
		t.Fatalf("Enable() failed: %v", err)
	}
	if st := mgr.Status(); !st.Enabled {
		t.Fatalf("expected manager to be enabled")
	}

	mgr.SetBLERSSI(-58)
	mgr.RecordFanHTTP(ctx, 25*time.Millisecond, nil)
	mgr.LogEvent(ctx, otellog.SeverityInfo, "test_event", "hello dynatrace")

	// Disable flushes buffered metrics and logs immediately.
	if err := mgr.Disable(ctx); err != nil {
		t.Fatalf("Disable() failed: %v", err)
	}
	if st := mgr.Status(); st.Enabled {
		t.Fatalf("expected manager to be disabled after Disable()")
	}

	mu.Lock()
	defer mu.Unlock()
	if metricHits == 0 {
		t.Fatalf("expected at least 1 OTLP metrics request, got 0")
	}
	if logHits == 0 {
		t.Fatalf("expected at least 1 OTLP logs request, got 0")
	}
	if gotAuth != "Api-Token dt0c01.testtoken" {
		t.Fatalf("expected Api-Token header, got %q", gotAuth)
	}
	if !strings.Contains(gotContentType, "application/x-protobuf") {
		t.Fatalf("expected protobuf content-type, got %q", gotContentType)
	}
}

func TestManagerEnableRequiresValidEndpoint(t *testing.T) {
	mgr := NewManager(Config{}, nil)
	if err := mgr.Enable(context.Background()); err == nil {
		t.Fatalf("expected error when endpoint is missing")
	}
	mgr2 := NewManager(Config{Endpoint: "not-a-url"}, nil)
	if err := mgr2.Enable(context.Background()); err == nil {
		t.Fatalf("expected error when endpoint is invalid")
	}
}

func TestReadCPUTempCelsius(t *testing.T) {
	dir := t.TempDir()
	validPath := filepath.Join(dir, "temp")
	if err := os.WriteFile(validPath, []byte("47250\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, ok := readCPUTempCelsius(validPath)
	if !ok || got != 47.25 {
		t.Fatalf("expected (47.25, true), got (%v, %v)", got, ok)
	}

	if _, ok := readCPUTempCelsius(filepath.Join(dir, "missing")); ok {
		t.Fatalf("expected false for missing thermal zone file")
	}

	invalidPath := filepath.Join(dir, "bad")
	if err := os.WriteFile(invalidPath, []byte("not-a-number"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, ok := readCPUTempCelsius(invalidPath); ok {
		t.Fatalf("expected false for invalid thermal zone content")
	}
}
