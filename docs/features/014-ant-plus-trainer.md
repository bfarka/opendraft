# 012: ANT+ Smart Trainer (Power & Cadence) & Workout Storage

- **Status:** Implemented
- **Created:** 2026-12-02
- **Updated:** 2026-12-02

## Problem

`opendraft` currently reads heart rate (BLE / ANT+) and controls the fan, and records 1 Hz workout metrics (`hr_bpm`, `effective_bpm`, `fan_target_pct`, `fan_applied_pct`) to JSONL files. Cyclists using an ANT+ smart trainer (or ANT+ power meter) also want live **watts (power)** and **cadence (RPM)** displayed in the UI and stored in their workout activity files.

## User Story

As an indoor cyclist with an ANT+ smart trainer and an ANT+ USB stick, I want `opendraft` to discover and connect to my smart trainer alongside my HR strap so that live power (W) and cadence (RPM) are shown in the dashboard and recorded in my saved workouts.

## Acceptance Criteria

- [ ] A single ANT+ USB stick (`ant.Radio`) multiplexes ANT+ channels cleanly: Channel 0 for HR (`DeviceType 120`) and Channel 1 for Smart Trainer FE-C (`DeviceType 17`) / Bike Power (`DeviceType 11`).
- [ ] ANT+ FE-C Page 25 (`0x19`, Specific Trainer Data) and Bike Power Page 16 (`0x10`, Standard Power-Only) are parsed for instantaneous power (W) and cadence (RPM).
- [ ] `config.Config` persists `trainer_device_id` and `trainer_device_name` for auto-connect on startup (TUI, WebUI, headless).
- [ ] Live `power_w` and `cadence_rpm` are recorded at 1 Hz in `workout.Sample.Metrics` and aggregated in `workout.Summary.Stats` when a trainer is connected.
- [ ] WebUI and TUI display live Power (W) and Cadence (RPM), allow scanning/connecting a trainer, and `--debug-scan` prints discovered ANT+ trainers.

## Design & Architecture

- **`internal/domain`**: Adds `TrainerDevice`, `TrainerReading`, and `TrainerSource` interface.
- **`internal/hr/ant`**:
  - `radio.go`: Shared `Radio` managing the single USB `Transport` and dispatching frames across channels (`HRSource()`, `TrainerSource()`).
  - `trainer.go`: FE-C (`DeviceType 17`, period `8192`) & Bike Power (`DeviceType 11`, period `8182`) channel configuration and Page `0x19` / `0x10` parser.
- **`internal/workout` & `internal/web/bridge.go`**:
  - `Bridge` tracks live `TrainerReading` and populates `SessionMeta.ExtraMetrics` (`"power_w"`, `"cadence_rpm"`) for `Recorder` 1 Hz sampling.
  - `web.State` exposes `power_w`, `cadence_rpm`, `trainer_connected`, `trainer_device`, and `discovery.trainer_devices`.
- **`internal/tui`**: Displays live `Power` (W) and `Cadence` (RPM) on the Dashboard and supports trainer discovery/selection.

## Out of Scope

- Sending ERG / target resistance commands to the trainer (read-only telemetry).
- BLE FTMS / Cycling Power Service (CPS) trainer support (ANT+ only in this feature).
