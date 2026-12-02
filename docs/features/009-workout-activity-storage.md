# 009: Workout Activity & Metrics Storage

- **Status:** Implemented
- **Created:** 2026-12-02
- **Updated:** 2026-12-02

## Problem

`opendraft` currently only tracks live heart rate and fan speed in memory (for the rolling percentile window and live UI chart). Once a session ends or the process exits, all workout data is lost, making it impossible to review past sessions or analyze metrics externally.

## User Story

As an indoor cyclist, I want `opendraft` to automatically record my workouts as activity files with heart rate, fan speed, and any future sensor metrics, so that I can review past workouts in the WebUI and analyze or export the data with external tools.

## Acceptance Criteria

- [x] Workouts are stored as crash-safe JSONL files (`<timestamp>_<id>.jsonl`) under `~/.local/share/opendraft/workouts/` (or `$XDG_DATA_HOME/opendraft/workouts/`, configurable via `workouts_dir` in `config.json`).
- [x] Every workout file contains a `header` line, 1 Hz `sample` lines, and a `summary` line written on clean stop/exit.
- [x] Each `sample` uses a generic `metrics` map (`map[string]float64`) so all current (`hr_bpm`, `effective_bpm`, `fan_target_pct`, `fan_applied_pct`) and future metrics (ANT+ power, cadence, speed, etc.) are recorded and aggregated into `summary.stats` automatically.
- [x] The JSONL format reserves `"type": "series"` for future high-frequency waveform streams (e.g., Polar H10 130 Hz ECG, R-R intervals) in the same file.
- [x] Recording starts automatically when fan control starts (`Running: false -> true`) and finishes when stopped (`Running: true -> false` or process exit).
- [x] Sessions shorter than 10 seconds are automatically discarded so quick fan tests do not clutter workout history.
- [x] Uncleanly terminated files (missing a `summary` line) still load cleanly by computing summary stats on the fly from recorded `sample` lines.
- [x] WebUI provides a **Workouts** tab listing past workouts, displaying summary stats and a dual-series SVG chart (HR BPM + Fan Speed %), and supporting `.jsonl` / `.csv` download and deletion.

## Design & Architecture

- **`internal/workout`**:
  - `types.go`: `Header`, `Sample`, `Summary`, `MetricStats`, `WorkoutOverview`, `WorkoutDetail` (with `SchemaVersion = 1`).
  - `store.go`: `Store` for listing, reading, deleting, and exporting (`.jsonl` / `.csv`) workouts, with path-traversal-safe ID validation and fallback summary computation.
  - `recorder.go`: `Recorder` managing the active workout file, 1 Hz sampling ticker, running `MetricStats` accumulators, `< 10s` discard, and clean `Close()`.
- **`internal/config`**: Adds `WorkoutsDir` to `Config` and `DefaultWorkoutsDir()`.
- **`internal/web`**:
  - `bridge.go`: Hooks `Recorder.Sync` on state transitions and exposes active recording metadata (`recording_workout_id`, `recording_elapsed_s`) in `web.State`.
  - `server.go`: Adds `GET /api/workouts`, `GET /api/workouts/{id}`, `GET /api/workouts/{id}/export?format=jsonl|csv`, and `DELETE /api/workouts/{id}`.
  - `static/`: Adds **Live** / **Workouts** tab switcher, workout list, detail summary, and dual-series SVG chart.
- **Extensibility rule:** Any new metric added to `opendraft` in the future (e.g., ANT+ smart trainer power/cadence/speed, Polar H10 ECG/R-R) must be recorded in the workout activity stream (`Sample.Metrics` for 1 Hz scalars, `"series"` records for high-frequency waveforms).

## Out of Scope

- Binary `.fit` / `.tcx` / `.gpx` export or direct Strava/Garmin/Intervals.icu upload.
- TUI workouts browser (WebUI + raw JSONL/CSV files cover browsing and analysis).
- Live ANT+ or Polar H10 ECG ingestion (covered by future features; schema is ready for them).

## Open Questions

- None.
