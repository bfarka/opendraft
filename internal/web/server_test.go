package web

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bfarka/opendraft/internal/config"
	"github.com/bfarka/opendraft/internal/control"
	"github.com/bfarka/opendraft/internal/domain"
	"github.com/bfarka/opendraft/internal/telemetry"
	"github.com/bfarka/opendraft/internal/version"
	"github.com/bfarka/opendraft/internal/workout"
)

type stubFan struct {
	mu     sync.Mutex
	dev    domain.FanDevice
	speeds []int
	offs   int
}

func (s *stubFan) SetSpeed(_ context.Context, percent int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.speeds = append(s.speeds, percent)
	return nil
}

func (s *stubFan) Off(_ context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.offs++
	return nil
}

func (s *stubFan) Info() domain.FanDevice { return s.dev }

func newTestBridge(t *testing.T) (*Bridge, *control.Loop, *stubFan, string) {
	t.Helper()
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.Default()
	mapper := control.LinearMapper{
		MinHR:    cfg.MinHR,
		MaxHR:    cfg.MaxHR,
		MinSpeed: cfg.MinSpeed,
		MaxSpeed: cfg.MaxSpeed,
	}
	fan := &stubFan{
		dev: domain.FanDevice{ID: "shelly-1", Name: "Fan Dimmer", IP: "192.168.1.50", Port: 80, Model: "shelly"},
	}
	loop := control.NewLoop(mapper, fan)
	bridge := NewBridge(context.Background(), loop, cfgPath, cfg)
	bridge.SetDevices(&domain.HRDevice{ID: "hr-1", Name: "TICKR"}, &fan.dev)
	return bridge, loop, fan, cfgPath
}

func TestWebUIServesIndexAndAPIState(t *testing.T) {
	bridge, loop, _, _ := newTestBridge(t)
	loop.HandleHR(context.Background(), domain.HRReading{BPM: 142, Timestamp: time.Now()})

	h := NewHandler(bridge)

	// Index page
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "opendraft") {
		t.Fatalf("GET / body missing opendraft title")
	}
	if !strings.Contains(rec.Body.String(), `id="app-version"`) {
		t.Fatalf("GET / body missing app-version element")
	}

	// API state
	req = httptest.NewRequest(http.MethodGet, "/api/state", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/state status = %d, want 200", rec.Code)
	}
	var st State
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("decode state: %v", err)
	}
	if st.Version != version.String() {
		t.Fatalf("got Version=%q, want %q", st.Version, version.String())
	}
	if st.BPM != 142 || st.EffectiveBPM != 142 {
		t.Fatalf("got BPM=%d EffectiveBPM=%d, want 142/142", st.BPM, st.EffectiveBPM)
	}
	if len(st.History) == 0 || st.History[len(st.History)-1] != 142 {
		t.Fatalf("expected History ending with 142 as JSON int array, got %v", st.History)
	}
	if st.HRDevice == nil || st.HRDevice.Name != "TICKR" {
		t.Fatalf("unexpected HRDevice: %+v", st.HRDevice)
	}
	if st.FanDevice == nil || st.FanDevice.Host != "192.168.1.50" {
		t.Fatalf("unexpected FanDevice: %+v", st.FanDevice)
	}
}

func TestAPIControlsAndValidation(t *testing.T) {
	bridge, loop, _, cfgPath := newTestBridge(t)
	defer loop.Close()
	h := NewHandler(bridge)

	doPost := func(path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// Start
	if rec := doPost("/api/start", ""); rec.Code != http.StatusOK {
		t.Fatalf("POST /api/start status = %d", rec.Code)
	}
	if !bridge.Snapshot().Running {
		t.Fatalf("expected Running=true after start")
	}

	// Set manual speed
	if rec := doPost("/api/speed", `{"speed":65}`); rec.Code != http.StatusOK {
		t.Fatalf("POST /api/speed status = %d: %s", rec.Code, rec.Body.String())
	}
	loop.WaitIdle()
	st := bridge.Snapshot()
	if st.Mode != "MANUAL" || st.TargetSpeed != 65 || st.AppliedSpeed != 65 {
		t.Fatalf("unexpected state after speed=65: %+v", st)
	}

	// Invalid speed
	if rec := doPost("/api/speed", `{"speed":150}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("POST /api/speed 150 status = %d, want 400", rec.Code)
	}

	// Switch back to AUTO
	if rec := doPost("/api/mode", `{"mode":"auto"}`); rec.Code != http.StatusOK {
		t.Fatalf("POST /api/mode auto status = %d", rec.Code)
	}
	if bridge.Snapshot().Mode != "AUTO" {
		t.Fatalf("expected Mode=AUTO")
	}

	// Invalid mode
	if rec := doPost("/api/mode", `{"mode":"turbo"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("POST /api/mode turbo status = %d, want 400", rec.Code)
	}

	// Update curve & persist
	curveBody := `{"min_hr":115,"max_hr":170,"min_speed":20,"max_speed":95,"window_seconds":90,"percentile":75}`
	if rec := doPost("/api/curve", curveBody); rec.Code != http.StatusOK {
		t.Fatalf("POST /api/curve status = %d: %s", rec.Code, rec.Body.String())
	}
	saved, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("load saved config: %v", err)
	}
	if saved.MinHR != 115 || saved.MaxHR != 170 || saved.MinSpeed != 20 || saved.MaxSpeed != 95 || saved.WindowSeconds != 90 || saved.Percentile != 75 {
		t.Fatalf("unexpected saved config: %+v", saved)
	}

	// Invalid curve
	if rec := doPost("/api/curve", `{"min_hr":180,"max_hr":160,"min_speed":10,"max_speed":90,"window_seconds":60,"percentile":80}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("POST /api/curve invalid status = %d, want 400", rec.Code)
	}

	// Stop
	if rec := doPost("/api/stop", ""); rec.Code != http.StatusOK {
		t.Fatalf("POST /api/stop status = %d", rec.Code)
	}
	if bridge.Snapshot().Running {
		t.Fatalf("expected Running=false after stop")
	}
}

type pipeResponseWriter struct {
	header http.Header
	pw     *io.PipeWriter
}

func (p *pipeResponseWriter) Header() http.Header         { return p.header }
func (p *pipeResponseWriter) WriteHeader(int)             {}
func (p *pipeResponseWriter) Write(b []byte) (int, error) { return p.pw.Write(b) }
func (p *pipeResponseWriter) Flush()                      {}

func TestSSEStreamReceivesUpdates(t *testing.T) {
	bridge, loop, _, _ := newTestBridge(t)
	h := NewHandler(bridge)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	pr, pw := io.Pipe()
	defer func() { _ = pr.Close() }()

	req := httptest.NewRequest(http.MethodGet, "/api/events", nil).WithContext(ctx)
	w := &pipeResponseWriter{header: make(http.Header), pw: pw}

	go func() {
		defer func() { _ = pw.Close() }()
		h.ServeHTTP(w, req)
	}()

	scanner := bufio.NewScanner(pr)
	readEvent := func() State {
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "data: ") {
				var st State
				if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &st); err != nil {
					t.Fatalf("unmarshal SSE: %v", err)
				}
				return st
			}
		}
		t.Fatalf("SSE stream ended unexpectedly: %v", scanner.Err())
		return State{}
	}

	first := readEvent()
	if first.BPM != 0 {
		t.Fatalf("expected initial BPM=0, got %d", first.BPM)
	}

	loop.HandleHR(context.Background(), domain.HRReading{BPM: 155, Timestamp: time.Now()})
	bridge.Notify()

	second := readEvent()
	if second.BPM != 155 {
		t.Fatalf("expected updated BPM=155, got %d", second.BPM)
	}
}

type stubHRSource struct {
	devices []domain.HRDevice
}

func (s *stubHRSource) Scan(_ context.Context) (<-chan domain.HRDevice, error) {
	ch := make(chan domain.HRDevice, len(s.devices))
	for _, d := range s.devices {
		ch <- d
	}
	close(ch)
	return ch, nil
}

func (s *stubHRSource) Connect(ctx context.Context, _ string) (<-chan domain.HRReading, error) {
	ch := make(chan domain.HRReading, 1)
	ch <- domain.HRReading{BPM: 148, Timestamp: time.Now()}
	go func() {
		<-ctx.Done()
		close(ch)
	}()
	return ch, nil
}

func (s *stubHRSource) Close() error { return nil }

type stubFanDiscoverer struct {
	devices []domain.FanDevice
}

func (s *stubFanDiscoverer) Scan(_ context.Context) (<-chan domain.FanDevice, error) {
	ch := make(chan domain.FanDevice, len(s.devices))
	for _, d := range s.devices {
		ch <- d
	}
	close(ch)
	return ch, nil
}

func TestWebUIDiscoveryAndSelection(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.Default()
	mapper := control.LinearMapper{
		MinHR:    cfg.MinHR,
		MaxHR:    cfg.MaxHR,
		MinSpeed: cfg.MinSpeed,
		MaxSpeed: cfg.MaxSpeed,
	}
	loop := control.NewLoop(mapper, nil)
	bridge := NewBridge(ctx, loop, cfgPath, cfg)
	h := NewHandler(bridge)

	// Without hardware configured, /api/scan fails cleanly.
	req := httptest.NewRequest(http.MethodPost, "/api/scan", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST /api/scan without hardware = %d, want 400", rec.Code)
	}

	hrSrc := &stubHRSource{
		devices: []domain.HRDevice{{ID: "hr-tickr-1", Name: "TICKR FIT 1", RSSI: -54}},
	}
	fanDisc := &stubFanDiscoverer{
		devices: []domain.FanDevice{{ID: "shelly-dimmer-1", Name: "Shelly Dimmer 1", IP: "192.168.1.88", Port: 80, Model: "shelly"}},
	}
	var newFan *stubFan
	bridge.SetHardware(hrSrc, fanDisc, func(dev domain.FanDevice) domain.FanController {
		newFan = &stubFan{dev: dev}
		return newFan
	})

	var syncCalls int
	bridge.SetOnDeviceSync(func(_ *domain.HRDevice, _ *domain.FanDevice, _ config.Config, _ domain.FanController) {
		syncCalls++
	})

	// Trigger scan
	req = httptest.NewRequest(http.MethodPost, "/api/scan", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/scan status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}

	// Wait briefly for scan goroutines to populate discovery results
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		st := bridge.Snapshot()
		if len(st.Discovery.HRDevices) == 1 && len(st.Discovery.FanDevices) == 1 && !st.Discovery.BLEScanning && !st.Discovery.FanScanning {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	st := bridge.Snapshot()
	if len(st.Discovery.HRDevices) != 1 || st.Discovery.HRDevices[0].ID != "hr-tickr-1" {
		t.Fatalf("unexpected discovered HR devices: %+v", st.Discovery.HRDevices)
	}
	if len(st.Discovery.FanDevices) != 1 || st.Discovery.FanDevices[0].ID != "shelly-dimmer-1" {
		t.Fatalf("unexpected discovered fan devices: %+v", st.Discovery.FanDevices)
	}

	// Select fan dimmer
	req = httptest.NewRequest(http.MethodPost, "/api/devices/fan", bytes.NewBufferString(`{"id":"shelly-dimmer-1"}`))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/devices/fan status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var fanState State
	if err := json.Unmarshal(rec.Body.Bytes(), &fanState); err != nil {
		t.Fatalf("decode fan state: %v", err)
	}
	if fanState.FanDevice == nil || fanState.FanDevice.ID != "shelly-dimmer-1" {
		t.Fatalf("expected FanDevice shelly-dimmer-1, got %+v", fanState.FanDevice)
	}
	if newFan == nil {
		t.Fatalf("expected fanFactory to be invoked")
	}

	// Unknown fan returns 400
	req = httptest.NewRequest(http.MethodPost, "/api/devices/fan", bytes.NewBufferString(`{"id":"missing"}`))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("POST /api/devices/fan unknown = %d, want 400", rec.Code)
	}

	// Connect HR monitor
	req = httptest.NewRequest(http.MethodPost, "/api/devices/hr", bytes.NewBufferString(`{"id":"hr-tickr-1"}`))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/devices/hr status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}

	// Wait for streamed HR reading (148 BPM) to arrive in loop
	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if bridge.Snapshot().BPM == 148 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := bridge.Snapshot().BPM; got != 148 {
		t.Fatalf("expected streamed BPM=148, got %d", got)
	}

	saved, err := config.Load(cfgPath)
	if err != nil {
		t.Fatalf("load saved config: %v", err)
	}
	if saved.SavedHRDeviceID() != "hr-tickr-1" || saved.FanDeviceID != "shelly-dimmer-1" || saved.FanHost != "192.168.1.88:80" {
		t.Fatalf("unexpected saved config: %+v", saved)
	}
	if syncCalls != 2 {
		t.Fatalf("expected 2 onDeviceSync calls, got %d", syncCalls)
	}

	// Stop scan endpoint
	req = httptest.NewRequest(http.MethodPost, "/api/scan/stop", nil)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/scan/stop status = %d, want 200", rec.Code)
	}
}

func TestTelemetryToggleAPI(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	otlpSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer otlpSrv.Close()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.Default()
	cfg.OTELEndpoint = otlpSrv.URL
	cfg.OTELToken = "dt0c01.test"

	bridge := NewBridge(ctx, nil, cfgPath, cfg)
	telMgr := telemetry.NewManager(telemetry.Config{
		Endpoint:        cfg.OTELEndpoint,
		Token:           cfg.OTELToken,
		IntervalSeconds: 1,
	}, nil)
	bridge.SetTelemetry(telMgr)
	h := NewHandler(bridge)

	// Enable on demand
	req := httptest.NewRequest(http.MethodPost, "/api/telemetry", strings.NewReader(`{"enabled":true}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/telemetry enable status = %d (%s), want 200", rec.Code, rec.Body.String())
	}
	var st State
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}
	if !st.Telemetry.Enabled {
		t.Fatalf("expected telemetry enabled=true")
	}

	// Disable on demand
	req = httptest.NewRequest(http.MethodPost, "/api/telemetry", strings.NewReader(`{"enabled":false}`))
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/telemetry disable status = %d, want 200", rec.Code)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &st); err != nil {
		t.Fatalf("unmarshal state: %v", err)
	}
	if st.Telemetry.Enabled {
		t.Fatalf("expected telemetry enabled=false")
	}
}

type reconnectStubHRSource struct {
	mu       sync.Mutex
	connects int
	firstCh  chan domain.HRReading
}

func (s *reconnectStubHRSource) Scan(_ context.Context) (<-chan domain.HRDevice, error) {
	ch := make(chan domain.HRDevice)
	close(ch)
	return ch, nil
}

func (s *reconnectStubHRSource) Connect(ctx context.Context, _ string) (<-chan domain.HRReading, error) {
	s.mu.Lock()
	s.connects++
	attempt := s.connects
	s.mu.Unlock()

	ch := make(chan domain.HRReading, 2)
	if attempt == 1 {
		s.mu.Lock()
		s.firstCh = ch
		s.mu.Unlock()
		ch <- domain.HRReading{BPM: 120, Timestamp: time.Now()}
		return ch, nil
	}
	ch <- domain.HRReading{BPM: 155, Timestamp: time.Now()}
	go func() {
		<-ctx.Done()
		close(ch)
	}()
	return ch, nil
}

func (s *reconnectStubHRSource) Close() error { return nil }

func TestHRAutoReconnectOnStreamDrop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.Default()
	loop := control.NewLoop(control.LinearMapper{MinHR: 120, MaxHR: 165, MinSpeed: 15, MaxSpeed: 100}, nil)
	bridge := NewBridge(ctx, loop, cfgPath, cfg)
	hrSrc := &reconnectStubHRSource{}
	bridge.SetHardware(hrSrc, nil, nil)

	if _, err := bridge.ConnectHR("hr-1"); err != nil {
		t.Fatalf("initial ConnectHR failed: %v", err)
	}

	// Simulate BLE drop by closing the first stream channel.
	hrSrc.mu.Lock()
	first := hrSrc.firstCh
	hrSrc.mu.Unlock()
	close(first)

	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		if bridge.Snapshot().BPM == 155 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if got := bridge.Snapshot().BPM; got != 155 {
		t.Fatalf("expected BPM=155 after auto-reconnect, got %d", got)
	}

	// Manual reconnect endpoint should also succeed.
	h := NewHandler(bridge)
	req := httptest.NewRequest(http.MethodPost, "/api/hr/reconnect", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /api/hr/reconnect status = %d (%s), want 200", rec.Code, rec.Body.String())
	}
}

type leadingEdgeStubFan struct {
	stubFan
	calls int
	err   error
}

func (l *leadingEdgeStubFan) ConfigureLeadingEdge(_ context.Context) error {
	l.calls++
	return l.err
}

func TestSelectFanConfiguresLeadingEdge(t *testing.T) {
	bridge, _, _, _ := newTestBridge(t)
	fan := &leadingEdgeStubFan{}
	bridge.SetHardware(nil, nil, func(dev domain.FanDevice) domain.FanController {
		fan.dev = dev
		return fan
	})

	bridge.mu.Lock()
	bridge.discoveredFan = []domain.FanDevice{
		{ID: "shellydimmer2-1", Name: "shellydimmer2-1 (Shelly)", IP: "192.168.1.90", Port: 80, Model: "shelly"},
	}
	bridge.mu.Unlock()

	st, err := bridge.SelectFan("shellydimmer2-1")
	if err != nil {
		t.Fatalf("SelectFan failed: %v", err)
	}
	if fan.calls != 1 {
		t.Fatalf("expected ConfigureLeadingEdge called once, got %d", fan.calls)
	}
	if st.ErrMsg != "" {
		t.Fatalf("expected no error, got %q", st.ErrMsg)
	}

	// Non-fatal warning when ConfigureLeadingEdge returns an error.
	fan.err = context.DeadlineExceeded
	st, err = bridge.SelectFan("shellydimmer2-1")
	if err != nil {
		t.Fatalf("SelectFan should not fail on leading-edge warning: %v", err)
	}
	if !strings.Contains(st.ErrMsg, "Leading-edge mode warning") {
		t.Fatalf("expected leading-edge warning in state error, got %q", st.ErrMsg)
	}
}

func TestWorkoutsEndpoints(t *testing.T) {
	dir := t.TempDir()
	store := workout.NewStore(dir)
	rec := workout.NewRecorder(store)

	id := "2026-12-02T12-00-00Z_abc123"
	content := strings.Join([]string{
		`{"type":"header","schema_version":1,"id":"` + id + `","started_at":"2026-12-02T12:00:00Z"}`,
		`{"type":"sample","ts":"2026-12-02T12:00:00Z","elapsed_s":0,"mode":"AUTO","hr_connected":true,"metrics":{"hr_bpm":135,"effective_bpm":135,"fan_target_pct":45,"fan_applied_pct":45}}`,
		`{"type":"summary","ended_at":"2026-12-02T12:00:30Z","duration_s":30,"sample_count":1,"stats":{"hr_bpm":{"min":135,"max":135,"avg":135,"count":1}}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(dir, id+".jsonl"), []byte(content), 0o644); err != nil {
		t.Fatalf("write workout fixture: %v", err)
	}

	bridge := NewBridge(context.Background(), nil, "", config.Default())
	bridge.SetWorkout(store, rec)
	h := NewHandler(bridge)

	// List
	req := httptest.NewRequest(http.MethodGet, "/api/workouts", nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /api/workouts = %d, want 200", rr.Code)
	}
	var listResp struct {
		Workouts []workout.WorkoutOverview `json:"workouts"`
	}
	if err := json.Unmarshal(rr.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(listResp.Workouts) != 1 || listResp.Workouts[0].ID != id {
		t.Fatalf("unexpected workouts list: %+v", listResp.Workouts)
	}

	// Get detail
	req = httptest.NewRequest(http.MethodGet, "/api/workouts/"+id, nil)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("GET /api/workouts/{id} = %d, want 200", rr.Code)
	}
	var detail workout.WorkoutDetail
	if err := json.Unmarshal(rr.Body.Bytes(), &detail); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	if len(detail.Samples) != 1 {
		t.Fatalf("expected 1 sample, got %d", len(detail.Samples))
	}

	// Export CSV
	req = httptest.NewRequest(http.MethodGet, "/api/workouts/"+id+"/export?format=csv", nil)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), "hr_bpm") {
		t.Fatalf("GET export csv failed: code=%d body=%q", rr.Code, rr.Body.String())
	}

	// Export JSONL
	req = httptest.NewRequest(http.MethodGet, "/api/workouts/"+id+"/export?format=jsonl", nil)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK || !strings.Contains(rr.Body.String(), `"type":"header"`) {
		t.Fatalf("GET export jsonl failed: code=%d", rr.Code)
	}

	// Bad format
	req = httptest.NewRequest(http.MethodGet, "/api/workouts/"+id+"/export?format=fit", nil)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("GET export unsupported format = %d, want 400", rr.Code)
	}

	// Delete
	req = httptest.NewRequest(http.MethodDelete, "/api/workouts/"+id, nil)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("DELETE /api/workouts/{id} = %d, want 200", rr.Code)
	}

	// Missing returns 404
	req = httptest.NewRequest(http.MethodGet, "/api/workouts/"+id, nil)
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("GET deleted workout = %d, want 404", rr.Code)
	}
}

type stubTrainerSource struct {
	devices []domain.TrainerDevice
	reading domain.TrainerReading
}

func (s *stubTrainerSource) Scan(_ context.Context) (<-chan domain.TrainerDevice, error) {
	ch := make(chan domain.TrainerDevice, len(s.devices))
	for _, d := range s.devices {
		ch <- d
	}
	close(ch)
	return ch, nil
}

func (s *stubTrainerSource) Connect(ctx context.Context, _ string) (<-chan domain.TrainerReading, error) {
	ch := make(chan domain.TrainerReading, 1)
	ch <- s.reading
	go func() {
		<-ctx.Done()
		close(ch)
	}()
	return ch, nil
}

func (s *stubTrainerSource) Close() error { return nil }

func TestTrainerConnectAndWorkoutMetricsStorage(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.Default()
	store := workout.NewStore(filepath.Join(t.TempDir(), "workouts"))
	rec := workout.NewRecorder(store)
	rec.SetMinDuration(0)
	defer func() { _ = rec.Close() }()

	loop := control.NewLoop(control.LinearMapper{MinHR: 120, MaxHR: 165, MinSpeed: 15, MaxSpeed: 100}, nil)
	bridge := NewBridge(context.Background(), loop, cfgPath, cfg)
	bridge.SetWorkout(store, rec)
	bridge.SetTrainerSource(&stubTrainerSource{
		devices: []domain.TrainerDevice{{ID: "fec:555", Name: "KICKR CORE", RSSI: -55, Transport: "ant", DeviceType: "fec"}},
		reading: domain.TrainerReading{PowerWatts: 245, CadenceRPM: 91, HasPower: true, HasCadence: true, Timestamp: time.Now()},
	})

	h := NewHandler(bridge)

	// Connect trainer via API
	req := httptest.NewRequest(http.MethodPost, "/api/devices/trainer", strings.NewReader(`{"id":"fec:555"}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("POST /api/devices/trainer = %d, want 200 (%s)", rr.Code, rr.Body.String())
	}

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		snap := bridge.Snapshot()
		if snap.TrainerConnected && snap.PowerWatts == 245 && snap.CadenceRPM == 91 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	snap := bridge.Snapshot()
	if !snap.TrainerConnected || snap.PowerWatts != 245 || snap.CadenceRPM != 91 {
		t.Fatalf("unexpected trainer snapshot: %+v", snap)
	}

	// Verify power_w and cadence_rpm are stored in workout samples
	bridge.Start()
	active, ok := rec.Active()
	if !ok {
		t.Fatal("expected active workout after Start()")
	}
	s, meta := bridge.workoutState()
	if err := rec.RecordSample(s, meta); err != nil {
		t.Fatalf("RecordSample() error: %v", err)
	}
	bridge.Stop()

	detail, err := store.Get(active.ID)
	if err != nil {
		t.Fatalf("store.Get() error: %v", err)
	}
	if len(detail.Samples) == 0 {
		t.Fatal("expected at least 1 workout sample")
	}
	gotSample := detail.Samples[0]
	if gotSample.Metrics["power_w"] != 245 || gotSample.Metrics["cadence_rpm"] != 91 {
		t.Fatalf("expected power_w=245, cadence_rpm=91 in sample metrics, got %+v", gotSample.Metrics)
	}
	if detail.Summary.Stats["power_w"].Avg != 245 || detail.Summary.Stats["cadence_rpm"].Avg != 91 {
		t.Fatalf("expected power_w and cadence_rpm stats in summary, got %+v", detail.Summary.Stats)
	}
}

func TestBridgeEKGStreamAndRecordingState(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	loop := control.NewLoop(control.LinearMapper{MinHR: 120, MaxHR: 165, MinSpeed: 15, MaxSpeed: 100}, nil)
	bridge := NewBridge(ctx, loop, "", config.Default())

	ch, unsub := bridge.SubscribeEKG()
	defer unsub()

	pkt := domain.EKGPacket{
		Timestamp:  time.Now(),
		SensorTSNs: 42000,
		SampleRate: 130,
		SamplesUV:  []int32{100, 250, -80},
	}
	bridge.PublishEKG(pkt)

	select {
	case got := <-ch:
		if len(got.SamplesUV) != 3 || got.SamplesUV[1] != 250 {
			t.Fatalf("unexpected EKG packet: %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for EKG packet")
	}

	st := bridge.Snapshot()
	if !st.EKGActive {
		t.Fatal("expected EKGActive=true after PublishEKG")
	}

	// Verify GET /api/ekg SSE endpoint streams published EKG packets.
	h := NewHandler(bridge)
	srv := httptest.NewServer(h)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/api/ekg")
	if err != nil {
		t.Fatalf("GET /api/ekg: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/ekg status = %d, want 200", resp.StatusCode)
	}

	bridge.PublishEKG(pkt)

	buf := make([]byte, 2048)
	var body string
	for !strings.Contains(body, "event: ekg") {
		n, err := resp.Body.Read(buf)
		if err != nil {
			t.Fatalf("read /api/ekg SSE: %v (got %q)", err, body)
		}
		body += string(buf[:n])
	}
	if !strings.Contains(body, `"sample_rate":130`) {
		t.Fatalf("unexpected /api/ekg SSE payload: %q", body)
	}
}

func TestBridgeEKGActiveClearedOnSensorSwitch(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	loop := control.NewLoop(control.LinearMapper{MinHR: 120, MaxHR: 165, MinSpeed: 15, MaxSpeed: 100}, nil)
	bridge := NewBridge(ctx, loop, "", config.Default())
	bridge.SetHardware(&stubHRSource{
		devices: []domain.HRDevice{
			{ID: "ant:1234", Name: "Polar H10 ANT+", Transport: "ant"},
		},
	}, nil, nil)

	pkt := domain.EKGPacket{
		Timestamp:  time.Now(),
		SensorTSNs: 42000,
		SampleRate: 130,
		SamplesUV:  []int32{100, 250, -80},
	}

	// Simulate active EKG stream, then switch via StartHRAutoConnect (e.g. to ANT+ or non-H10).
	bridge.PublishEKG(pkt)
	if !bridge.Snapshot().EKGActive {
		t.Fatal("expected EKGActive=true after PublishEKG")
	}

	bridge.StartHRAutoConnect(domain.HRDevice{ID: "ant:1234", Name: "Polar H10 ANT+", Transport: "ant"})
	if bridge.Snapshot().EKGActive {
		t.Fatal("expected EKGActive=false immediately after StartHRAutoConnect")
	}

	// Simulate active EKG stream again, then switch via ConnectHR.
	bridge.PublishEKG(pkt)
	if !bridge.Snapshot().EKGActive {
		t.Fatal("expected EKGActive=true after PublishEKG")
	}

	if _, err := bridge.ConnectHR("ant:1234"); err != nil {
		t.Fatalf("ConnectHR: %v", err)
	}
	if bridge.Snapshot().EKGActive {
		t.Fatal("expected EKGActive=false immediately after ConnectHR")
	}
}

func TestHRBatteryPersistenceAndScanTransportAPI(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	cfg := config.Default()
	loop := control.NewLoop(control.LinearMapper{MinHR: 120, MaxHR: 165, MinSpeed: 15, MaxSpeed: 100}, nil)
	bridge := NewBridge(context.Background(), loop, cfgPath, cfg)

	bridge.updateHRBattery(87)
	bridge.SetDevices(&domain.HRDevice{ID: "ble:tickr", Name: "TICKR"}, nil)

	snap := bridge.Snapshot()
	if snap.HRDevice == nil || snap.HRDevice.BatteryPct == nil || *snap.HRDevice.BatteryPct != 87 {
		t.Fatalf("expected HRDevice.BatteryPct=87, got %+v", snap.HRDevice)
	}
	loaded, err := config.Load(cfgPath)
	if err != nil || loaded.HRBatteryPct == nil || *loaded.HRBatteryPct != 87 {
		t.Fatalf("expected persisted HRBatteryPct=87, got %+v (err=%v)", loaded.HRBatteryPct, err)
	}

	h := NewHandler(bridge)
	req := httptest.NewRequest(http.MethodPost, "/api/scan", strings.NewReader(`{"transport":"invalid"}`))
	req.Header.Set("Content-Type", "application/json")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("POST /api/scan invalid transport = %d, want 400", rr.Code)
	}
}

func TestBridgeSnapshotSyncsStatusMsgOnHRTimeoutAndReconnectFallback(t *testing.T) {
	cfg := config.Default()
	cfg.HRDeviceID = "ble:24:AC:AC:24:F1:BD"
	cfg.HRDeviceName = "Polar H10"

	loop := control.NewLoop(control.LinearMapper{MinHR: 120, MaxHR: 165, MinSpeed: 15, MaxSpeed: 100}, nil)
	bridge := NewBridge(context.Background(), loop, "", cfg)
	bridge.SetDevices(&domain.HRDevice{ID: cfg.HRDeviceID, Name: cfg.HRDeviceName}, nil)
	bridge.SetStatus("Connected HR: Polar H10", "")

	// Simulate an HR reading from 30s ago followed by CheckTimeout.
	loop.HandleHR(context.Background(), domain.HRReading{
		BPM:       135,
		Timestamp: time.Now().Add(-30 * time.Second),
	})
	loop.CheckTimeout(context.Background())

	st := bridge.Snapshot()
	if st.HRConnected {
		t.Fatal("expected HRConnected=false after timeout")
	}
	if strings.HasPrefix(st.StatusMsg, "Connected HR:") {
		t.Fatalf("expected StatusMsg not to claim Connected HR when HRConnected=false, got %q", st.StatusMsg)
	}

	// Verify ReconnectHR uses SavedHRDeviceID() (not only legacy BLEDeviceID).
	src := &stubHRSource{}
	bridge.SetHardware(src, nil, nil)
	st, err := bridge.ReconnectHR()
	if err != nil {
		t.Fatalf("ReconnectHR failed: %v", err)
	}
	if st.HRDevice == nil || st.HRDevice.ID != cfg.HRDeviceID {
		t.Fatalf("expected HRDevice.ID=%q, got %+v", cfg.HRDeviceID, st.HRDevice)
	}
}

type scriptedHRSource struct {
	stubHRSource
	mu       sync.Mutex
	calls    int
	failAll  bool
	firstCh  chan domain.HRReading
	connects chan struct{}
}

func (s *scriptedHRSource) Connect(ctx context.Context, _ string) (<-chan domain.HRReading, error) {
	s.mu.Lock()
	s.calls++
	n := s.calls
	s.mu.Unlock()
	select {
	case s.connects <- struct{}{}:
	default:
	}
	if s.failAll {
		return nil, errors.New("Not Connected")
	}
	if n == 1 {
		return s.firstCh, nil
	}
	ch := make(chan domain.HRReading, 1)
	ch <- domain.HRReading{BPM: 140, Timestamp: time.Now()}
	go func() {
		<-ctx.Done()
		close(ch)
	}()
	return ch, nil
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestBridgeReconnectsAfterHRStreamCloses(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	loop := control.NewLoop(control.LinearMapper{MinHR: 120, MaxHR: 165, MinSpeed: 15, MaxSpeed: 100}, nil)
	bridge := NewBridge(ctx, loop, "", config.Default())
	src := &scriptedHRSource{firstCh: make(chan domain.HRReading, 1), connects: make(chan struct{}, 8)}
	bridge.SetHardware(src, nil, nil)

	bridge.StartHRAutoConnect(domain.HRDevice{ID: "ble:aa", Name: "Polar"})
	waitFor(t, "first connect", func() bool {
		src.mu.Lock()
		defer src.mu.Unlock()
		return src.calls >= 1
	})
	close(src.firstCh) // simulate peripheral drop
	waitFor(t, "reconnect", func() bool {
		return bridge.Snapshot().StatusMsg == "Connected HR: Polar" && bridge.Snapshot().BPM == 140
	})
	bridge.CancelHRStream()
}

func TestBridgeReconnectLoopReportsFailures(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	bridge := NewBridge(ctx, control.NewLoop(control.LinearMapper{MinHR: 120, MaxHR: 165, MinSpeed: 15, MaxSpeed: 100}, nil), "", config.Default())
	bridge.SetHardware(&scriptedHRSource{failAll: true, connects: make(chan struct{}, 8)}, nil, nil)

	bridge.StartHRAutoConnect(domain.HRDevice{ID: "ble:aa", Name: "Polar"})
	waitFor(t, "connect error", func() bool {
		return strings.Contains(bridge.Snapshot().ErrMsg, "Not Connected")
	})
	bridge.CancelHRStream()

	if _, err := bridge.ConnectHR("ble:aa"); err == nil {
		t.Fatal("expected ConnectHR error from failing source")
	}
}
