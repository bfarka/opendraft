# 009: On-Demand Dynatrace OpenTelemetry Ingestion

- **Status:** Implemented
- **Created:** 2026-11-26
- **Updated:** 2026-11-26

## Problem

When diagnosing heart rate (HR) readings, rolling percentile calculations, fan speed transitions, BLE connection drops, or Shelly HTTP failures, `opendraft` only exposes ephemeral in-memory state in the TUI/WebUI. Exporting structured telemetry to a Dynatrace tenant enables historical analysis, alerting, and root-cause diagnostics.

## User Story

As a `opendraft` user with a Dynatrace tenant, I want to toggle OpenTelemetry (OTLP/HTTP) ingestion on demand so that I can stream high-frequency metrics and diagnostic logs into my Dynatrace account whenever I want to inspect behavior.

## Acceptance Criteria

- [ ] Feature is **off by default** (`otel_enabled: false`) and can be toggled on/off on demand at runtime without restarting `opendraft` via:
  - WebUI toggle + `POST /api/telemetry`
  - TUI keybinding (`o`)
  - Startup CLI flag (`--otel-enabled`) or `config.json`
- [ ] Supports direct OTLP/HTTP (`application/x-protobuf`) ingestion to Dynatrace (`/api/v2/otlp/v1/metrics` and `/api/v2/otlp/v1/logs`) as well as any standard OTLP/HTTP endpoint.
- [ ] Configuration supports `otel_enabled`, `otel_endpoint`, `otel_interval_seconds` (default `2`s), and `otel_token` in `config.json` + CLI flags (`--otel-enabled`, `--otel-endpoint`, `--otel-interval`), with environment variable precedence (`OPENDRAFT_OTEL_TOKEN`, `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_EXPORTER_OTLP_HEADERS`).
- [ ] Exports high-frequency metrics (`opendraft.hr.bpm`, `opendraft.hr.effective_bpm`, `opendraft.hr.window_count`, `opendraft.hr.connected`, `opendraft.fan.target_speed`, `opendraft.fan.applied_speed`, `opendraft.loop.running`, `opendraft.ble.rssi`, `opendraft.host.temperature`, `opendraft.fan.http.duration`, `opendraft.fan.http.errors`) using Delta temporality for Dynatrace compatibility.
- [ ] Exports structured OTel logs for lifecycle and diagnostic events (start/stop, mode switches, HR connect/disconnect/timeout, BLE scan/parse errors, Shelly HTTP errors, mDNS discovery).
- [ ] Export is strictly non-blocking and best-effort: failures never stall the HR/fan control loop, and the last export error/status is surfaced in the TUI and WebUI.
- [ ] Unit tests verify config/env precedence, runtime enable/disable lifecycle, OTLP/HTTP protobuf payloads, `Api-Token` header injection, and non-blocking error handling.

## Design & Architecture

- **`internal/config/config.go`:** Add `OTELEnabled`, `OTELEndpoint`, `OTELToken`, `OTELIntervalSeconds` to `Config` with `Default()` setting `OTELIntervalSeconds: 2`.
- **`internal/telemetry/`:**
  - `Manager`: thread-safe controller holding the active `sdkmetric.MeterProvider` and `sdklog.LoggerProvider` (or nil when disabled).
  - `Enable(ctx)` / `Disable(ctx)`: dynamically creates or shuts down the OTLP/HTTP exporters and providers at runtime.
  - `Status()`: returns `Enabled`, `Endpoint`, `IntervalSeconds`, `LastErr`, `LastExportAt`.
  - Instrumentation methods (`RecordFanHTTP`, `RecordBLERSSI`, `LogEvent`, plus observable gauge callbacks reading `control.Loop.State()`).
- **`internal/control/loop.go`, `internal/hr/ble/`, `internal/fan/shelly/`:** Lightweight optional telemetry hooks that are safe when nil or disabled.
- **`internal/web/` & `internal/tui/`:** Expose `TelemetryStatus` in `web.State`, `POST /api/telemetry`, WebUI toggle, and TUI `o` keybinding.

## Out of Scope

- Distributed tracing spans (OTLP traces).
- OTLP/gRPC transport.
- Automatic `dtctl` installation or provisioning inside `opendraft` itself.
