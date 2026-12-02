package telemetry

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	otellog "go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/metric"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/resource"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
)

// LoopState is a decoupled snapshot of the control loop state for observable gauges.
type LoopState struct {
	Running      bool
	Mode         string
	BPM          uint8
	EffectiveBPM uint8
	WindowCount  int
	HRConnected  bool
	TargetSpeed  int
	AppliedSpeed int
}

// Config configures the OTLP/HTTP telemetry Manager.
type Config struct {
	Endpoint        string
	Token           string
	IntervalSeconds int
	ServiceVersion  string
}

// Status describes the current runtime state of OTel ingestion.
type Status struct {
	Enabled         bool       `json:"enabled"`
	Endpoint        string     `json:"endpoint,omitempty"`
	IntervalSeconds int        `json:"interval_seconds"`
	LastExportAt    *time.Time `json:"last_export_at,omitempty"`
	LastErr         string     `json:"last_err,omitempty"`
}

// Manager manages on-demand OpenTelemetry metrics and logs ingestion over OTLP/HTTP.
type Manager struct {
	mu          sync.RWMutex
	cfg         Config
	stateFn     func() LoopState
	enabled     bool
	meterProv   *sdkmetric.MeterProvider
	loggerProv  *sdklog.LoggerProvider
	logger      otellog.Logger
	fanDuration metric.Float64Histogram
	fanErrors   metric.Int64Counter
	bleRSSI     int64
	hasBLERSSI  bool

	statusMu     sync.RWMutex
	lastExportAt *time.Time
	lastErr      string
}

// NewManager creates a Manager (initially disabled until Enable is called).
func NewManager(cfg Config, stateFn func() LoopState) *Manager {
	if cfg.IntervalSeconds <= 0 {
		cfg.IntervalSeconds = 2
	}
	return &Manager{
		cfg:     cfg,
		stateFn: stateFn,
	}
}

// ResolveOptions merges config values with environment variable overrides.
// Precedence: OPENDRAFT_OTEL_TOKEN > DT_API_TOKEN > cfg.Token;
// cfg.Endpoint > OTEL_EXPORTER_OTLP_ENDPOINT.
func ResolveOptions(cfg Config) (endpoint string, headers map[string]string) {
	endpoint = strings.TrimSpace(cfg.Endpoint)
	if endpoint == "" {
		endpoint = strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
	}

	headers = parseHeaders(os.Getenv("OTEL_EXPORTER_OTLP_HEADERS"))

	token := strings.TrimSpace(os.Getenv("OPENDRAFT_OTEL_TOKEN"))
	if token == "" {
		token = strings.TrimSpace(os.Getenv("DT_API_TOKEN"))
	}
	if token == "" {
		token = strings.TrimSpace(cfg.Token)
	}
	if token != "" {
		if _, exists := headers["Authorization"]; !exists {
			headers["Authorization"] = "Api-Token " + token
		}
	}
	return endpoint, headers
}

func parseHeaders(raw string) map[string]string {
	out := make(map[string]string)
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if k != "" && v != "" {
			out[k] = v
		}
	}
	return out
}

// UpdateConfig updates the stored config. If currently enabled, it restarts the providers.
func (m *Manager) UpdateConfig(ctx context.Context, cfg Config) error {
	if cfg.IntervalSeconds <= 0 {
		cfg.IntervalSeconds = 2
	}
	m.mu.Lock()
	wasEnabled := m.enabled
	m.cfg = cfg
	m.mu.Unlock()
	if wasEnabled {
		if err := m.Disable(ctx); err != nil {
			return err
		}
		return m.Enable(ctx)
	}
	return nil
}

// Enable starts OTLP/HTTP metric and log export using the resolved endpoint and headers.
func (m *Manager) Enable(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.enabled {
		return nil
	}

	endpoint, headers := ResolveOptions(m.cfg)
	if endpoint == "" {
		return errors.New("otel endpoint is not configured (set otel_endpoint or OTEL_EXPORTER_OTLP_ENDPOINT)")
	}
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("invalid otel endpoint %q: must be http(s) URL", endpoint)
	}

	metricsURL := signalURL(endpoint, "/v1/metrics")
	logsURL := signalURL(endpoint, "/v1/logs")

	httpClient := &http.Client{
		Timeout:   5 * time.Second,
		Transport: &trackingTransport{base: http.DefaultTransport, mgr: m},
	}

	metricOpts := []otlpmetrichttp.Option{
		otlpmetrichttp.WithEndpointURL(metricsURL),
		otlpmetrichttp.WithHTTPClient(httpClient),
		otlpmetrichttp.WithTemporalitySelector(deltaTemporalitySelector),
	}
	logOpts := []otlploghttp.Option{
		otlploghttp.WithEndpointURL(logsURL),
		otlploghttp.WithHTTPClient(httpClient),
	}
	if len(headers) > 0 {
		metricOpts = append(metricOpts, otlpmetrichttp.WithHeaders(headers))
		logOpts = append(logOpts, otlploghttp.WithHeaders(headers))
	}

	metricExp, err := otlpmetrichttp.New(ctx, metricOpts...)
	if err != nil {
		return fmt.Errorf("create otlp metric exporter: %w", err)
	}
	logExp, err := otlploghttp.New(ctx, logOpts...)
	if err != nil {
		_ = metricExp.Shutdown(ctx)
		return fmt.Errorf("create otlp log exporter: %w", err)
	}

	res := m.buildResource(ctx)
	interval := time.Duration(m.cfg.IntervalSeconds) * time.Second
	if interval <= 0 {
		interval = 2 * time.Second
	}

	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithResource(res),
		sdkmetric.WithReader(sdkmetric.NewPeriodicReader(metricExp, sdkmetric.WithInterval(interval))),
	)
	lp := sdklog.NewLoggerProvider(
		sdklog.WithResource(res),
		sdklog.WithProcessor(sdklog.NewBatchProcessor(logExp, sdklog.WithExportInterval(interval))),
	)

	meter := mp.Meter("github.com/bfarka/opendraft")
	if err := m.registerInstruments(meter); err != nil {
		_ = mp.Shutdown(ctx)
		_ = lp.Shutdown(ctx)
		return fmt.Errorf("register otel instruments: %w", err)
	}

	m.meterProv = mp
	m.loggerProv = lp
	m.logger = lp.Logger("github.com/bfarka/opendraft")
	m.enabled = true

	m.statusMu.Lock()
	m.lastErr = ""
	m.statusMu.Unlock()

	m.emitLogLocked(ctx, otellog.SeverityInfo, "telemetry_enabled", "OpenTelemetry ingestion enabled",
		attribute.String("otel.endpoint", endpoint),
		attribute.Int("otel.interval_seconds", m.cfg.IntervalSeconds),
	)
	return nil
}

// Disable flushes and shuts down active OTLP/HTTP providers.
func (m *Manager) Disable(ctx context.Context) error {
	m.mu.Lock()
	if !m.enabled {
		m.mu.Unlock()
		return nil
	}
	m.emitLogLocked(ctx, otellog.SeverityInfo, "telemetry_disabled", "OpenTelemetry ingestion disabled")
	mp := m.meterProv
	lp := m.loggerProv
	m.meterProv = nil
	m.loggerProv = nil
	m.logger = nil
	m.fanDuration = nil
	m.fanErrors = nil
	m.enabled = false
	m.mu.Unlock()

	shutdownCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	var errs []error
	if mp != nil {
		if err := mp.Shutdown(shutdownCtx); err != nil {
			errs = append(errs, err)
		}
	}
	if lp != nil {
		if err := lp.Shutdown(shutdownCtx); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Shutdown flushes and stops any active telemetry providers.
func (m *Manager) Shutdown(ctx context.Context) error {
	return m.Disable(ctx)
}

// Status returns the current telemetry status snapshot.
func (m *Manager) Status() Status {
	m.mu.RLock()
	enabled := m.enabled
	endpoint, _ := ResolveOptions(m.cfg)
	interval := m.cfg.IntervalSeconds
	m.mu.RUnlock()

	m.statusMu.RLock()
	lastErr := m.lastErr
	var lastExport *time.Time
	if m.lastExportAt != nil {
		t := *m.lastExportAt
		lastExport = &t
	}
	m.statusMu.RUnlock()

	return Status{
		Enabled:         enabled,
		Endpoint:        endpoint,
		IntervalSeconds: interval,
		LastExportAt:    lastExport,
		LastErr:         lastErr,
	}
}

// SetBLERSSI updates the latest observed BLE RSSI for the active heart rate monitor.
func (m *Manager) SetBLERSSI(rssi int16) {
	m.mu.Lock()
	m.bleRSSI = int64(rssi)
	m.hasBLERSSI = true
	m.mu.Unlock()
}

// RecordFanHTTP records the duration and optional error of a Shelly fan HTTP call.
func (m *Manager) RecordFanHTTP(ctx context.Context, d time.Duration, err error) {
	m.mu.RLock()
	enabled := m.enabled
	durHist := m.fanDuration
	errCnt := m.fanErrors
	m.mu.RUnlock()

	if !enabled {
		return
	}
	statusAttr := attribute.String("status", "ok")
	if err != nil {
		statusAttr = attribute.String("status", "error")
	}
	if durHist != nil {
		durHist.Record(ctx, float64(d.Milliseconds()), metric.WithAttributes(statusAttr))
	}
	if err != nil && errCnt != nil {
		errCnt.Add(ctx, 1)
	}
}

// LogEvent emits a structured OTel log record if telemetry is enabled.
func (m *Manager) LogEvent(ctx context.Context, sev otellog.Severity, eventName, body string, attrs ...attribute.KeyValue) {
	m.mu.RLock()
	enabled := m.enabled
	logger := m.logger
	m.mu.RUnlock()
	if !enabled || logger == nil {
		return
	}
	emitWithLogger(ctx, logger, sev, eventName, body, attrs...)
}

func (m *Manager) emitLogLocked(ctx context.Context, sev otellog.Severity, eventName, body string, attrs ...attribute.KeyValue) {
	if m.logger == nil {
		return
	}
	emitWithLogger(ctx, m.logger, sev, eventName, body, attrs...)
}

func emitWithLogger(ctx context.Context, logger otellog.Logger, sev otellog.Severity, eventName, body string, attrs ...attribute.KeyValue) {
	var rec otellog.Record
	rec.SetTimestamp(time.Now())
	rec.SetSeverity(sev)
	rec.SetBody(attribute.StringValue(body))
	if eventName != "" {
		rec.SetEventName(eventName)
	}
	if len(attrs) > 0 {
		rec.AddAttributes(attrs...)
	}
	logger.Emit(ctx, rec)
}

func (m *Manager) buildResource(ctx context.Context) *resource.Resource {
	ver := m.cfg.ServiceVersion
	if ver == "" {
		ver = "dev"
	}
	attrs := []attribute.KeyValue{
		semconv.ServiceName("opendraft"),
		semconv.ServiceVersion(ver),
	}
	if host, err := os.Hostname(); err == nil && host != "" {
		attrs = append(attrs, semconv.HostName(host))
	}
	res, err := resource.New(ctx, resource.WithAttributes(attrs...), resource.WithOS(), resource.WithHost())
	if err != nil {
		return resource.NewWithAttributes(semconv.SchemaURL, attrs...)
	}
	return res
}

func (m *Manager) registerInstruments(meter metric.Meter) error {
	var err error
	m.fanDuration, err = meter.Float64Histogram(
		"opendraft.fan.http.duration",
		metric.WithDescription("Duration of Shelly fan HTTP requests in milliseconds"),
		metric.WithUnit("ms"),
	)
	if err != nil {
		return err
	}
	m.fanErrors, err = meter.Int64Counter(
		"opendraft.fan.http.errors",
		metric.WithDescription("Total number of Shelly fan HTTP errors"),
	)
	if err != nil {
		return err
	}

	bpmGauge, err := meter.Int64ObservableGauge("opendraft.hr.bpm", metric.WithDescription("Raw heart rate in BPM"), metric.WithUnit("{beat}/min"))
	if err != nil {
		return err
	}
	effBPMGauge, err := meter.Int64ObservableGauge("opendraft.hr.effective_bpm", metric.WithDescription("Effective rolling percentile heart rate in BPM"), metric.WithUnit("{beat}/min"))
	if err != nil {
		return err
	}
	winCountGauge, err := meter.Int64ObservableGauge("opendraft.hr.window_count", metric.WithDescription("Number of HR samples in rolling window"))
	if err != nil {
		return err
	}
	hrConnGauge, err := meter.Int64ObservableGauge("opendraft.hr.connected", metric.WithDescription("Whether HR monitor is connected (1) or not (0)"))
	if err != nil {
		return err
	}
	targetSpeedGauge, err := meter.Int64ObservableGauge("opendraft.fan.target_speed", metric.WithDescription("Target fan speed percentage (0-100)"), metric.WithUnit("%"))
	if err != nil {
		return err
	}
	appliedSpeedGauge, err := meter.Int64ObservableGauge("opendraft.fan.applied_speed", metric.WithDescription("Applied fan speed percentage (0-100)"), metric.WithUnit("%"))
	if err != nil {
		return err
	}
	runningGauge, err := meter.Int64ObservableGauge("opendraft.loop.running", metric.WithDescription("Whether control loop is running (1) or stopped (0)"))
	if err != nil {
		return err
	}
	rssiGauge, err := meter.Int64ObservableGauge("opendraft.ble.rssi", metric.WithDescription("Latest BLE RSSI for HR monitor"), metric.WithUnit("dBm"))
	if err != nil {
		return err
	}
	tempGauge, err := meter.Float64ObservableGauge("opendraft.host.temperature", metric.WithDescription("Host CPU / SoC temperature in degrees Celsius"), metric.WithUnit("Cel"))
	if err != nil {
		return err
	}

	_, err = meter.RegisterCallback(func(_ context.Context, o metric.Observer) error {
		if m.stateFn != nil {
			st := m.stateFn()
			o.ObserveInt64(bpmGauge, int64(st.BPM))
			o.ObserveInt64(effBPMGauge, int64(st.EffectiveBPM))
			o.ObserveInt64(winCountGauge, int64(st.WindowCount))
			o.ObserveInt64(hrConnGauge, boolInt64(st.HRConnected))
			o.ObserveInt64(targetSpeedGauge, int64(st.TargetSpeed))
			o.ObserveInt64(appliedSpeedGauge, int64(st.AppliedSpeed))
			o.ObserveInt64(runningGauge, boolInt64(st.Running), metric.WithAttributes(attribute.String("mode", st.Mode)))
		}
		m.mu.RLock()
		hasRSSI := m.hasBLERSSI
		rssi := m.bleRSSI
		m.mu.RUnlock()
		if hasRSSI {
			o.ObserveInt64(rssiGauge, rssi)
		}
		if tempC, ok := readCPUTempCelsius(defaultThermalZonePath); ok {
			o.ObserveFloat64(tempGauge, tempC)
		}
		return nil
	}, bpmGauge, effBPMGauge, winCountGauge, hrConnGauge, targetSpeedGauge, appliedSpeedGauge, runningGauge, rssiGauge, tempGauge)
	return err
}

func boolInt64(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func signalURL(base, suffix string) string {
	trimmed := strings.TrimRight(base, "/")
	if strings.HasSuffix(trimmed, suffix) {
		return trimmed
	}
	return trimmed + suffix
}

func deltaTemporalitySelector(kind sdkmetric.InstrumentKind) metricdata.Temporality {
	switch kind {
	case sdkmetric.InstrumentKindCounter, sdkmetric.InstrumentKindObservableCounter, sdkmetric.InstrumentKindHistogram:
		return metricdata.DeltaTemporality
	default:
		return metricdata.CumulativeTemporality
	}
}

type trackingTransport struct {
	base http.RoundTripper
	mgr  *Manager
}

func (t *trackingTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	now := time.Now()
	t.mgr.statusMu.Lock()
	defer t.mgr.statusMu.Unlock()
	if err != nil {
		t.mgr.lastErr = err.Error()
		return nil, err
	}
	if resp.StatusCode >= 300 {
		t.mgr.lastErr = fmt.Sprintf("OTLP HTTP %d", resp.StatusCode)
	} else {
		t.mgr.lastErr = ""
		t.mgr.lastExportAt = &now
	}
	return resp, nil
}
