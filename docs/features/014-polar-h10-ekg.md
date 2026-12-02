# 014: Polar H10 EKG Streaming & Workout Recording

- **Status:** Implemented
- **Created:** 2026-12-02
- **Updated:** 2026-12-02

## Problem

`opendraft` reads standard Bluetooth SIG Heart Rate Measurement (`0x2A37`) BPM values from BLE heart rate straps and records 1 Hz workout samples to JSONL. When a Polar H10 sensor is connected, users also want access to its high-resolution 130 Hz EKG (ECG) signal—both as a live stream in the WebUI and recorded alongside BPM in the workout activity file.

## User Story

As an indoor cyclist using a Polar H10 chest strap, I want `opendraft` to automatically stream my live EKG waveform and record both BPM and EKG data into my workout session whenever I start and stop training, so that I can monitor and review my cardiac telemetry.

## Acceptance Criteria

- [x] BLE discovery recognizes Polar H10 devices (via `0x180D` service UUID and `POLAR` name fallback).
- [x] Connecting to a Polar H10 automatically detects the Polar Measurement Data (PMD) GATT service (`FB005C80-02E7-F387-1CAD-8ACD2D8DF0C8`), enables notifications on PMD Data (`FB005C82-...`), and starts 130 Hz / 14-bit ECG streaming via PMD Control Point (`FB005C81-...`).
- [x] Raw PMD ECG packets (10-byte header + 3-byte signed little-endian microvolt samples) are decoded into `domain.EKGPacket` values and streamed via an optional `domain.EKGSource` interface (forwarded by `multi.Source`) without breaking non-EKG HR straps.
- [x] Starting a training session (`Start` in WebUI, TUI, or headless mode) records EKG packets as `series` records (`stream: "ecg"`, `sample_rate_hz: 130`, `unit: "uV"`) into the active `internal/workout` JSONL file alongside the 1 Hz BPM/fan `sample` records.
- [x] The WebUI exposes a dedicated `/api/ekg` SSE endpoint, includes `ekg_active` in `/api/state` and `/api/events`, and renders a live EKG waveform canvas only when Polar H10 EKG data is actively streaming.
- [x] `--mock` mode includes a `Polar H10 Mock` device that emits synthetic 130 Hz PQRST EKG packets for end-to-end testing without physical hardware.

## Design & Architecture

- **Domain (`internal/domain/domain.go`):**
  - `EKGPacket` struct (`Timestamp`, `SensorTSNs`, `SampleRate`, `SamplesUV []int32`).
  - Optional `EKGSource` interface (`EKG() <-chan EKGPacket`) implemented by `ble.Source`, `multi.Source`, and `mockHRSource`.
- **BLE PMD (`internal/hr/ble/pmd.go`, `scanner.go`):**
  - PMD UUID constants and `StartECGCommand` (`0x02, 0x00, 0x00, 0x01, 0x82, 0x00, 0x01, 0x01, 0x0E, 0x00`).
  - `ParsePMDECGPacket` decodes 10-byte header (`0x00` ECG type, 64-bit LE nanosecond timestamp, `0x00` raw frame type) and 24-bit signed little-endian µV samples.
- **Workout Recording (`internal/workout/recorder.go`):**
  - `Recorder.RecordSeries` and `Recorder.RecordEKGPacket` append `type: "series"` JSONL lines to the active workout session whenever Polar H10 EKG packets arrive.
- **WebUI (`internal/web/`):**
  - `GET /api/ekg` SSE stream for low-latency EKG packet delivery.
  - `EKGActive` in `web.State`.
  - Live `<canvas>` EKG strip chart in `static/index.html` & `static/app.js`, hidden when no EKG stream is active.

## Out of Scope

- PPG, accelerometer (ACC), or offline internal Polar H10 memory download.
- Automated arrhythmia / medical diagnosis or FIT/EDF file export.

## Open Questions

- None.
