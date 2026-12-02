# 017: Workout ECG Analysis & Rhythm Strip Viewer

- **Status:** Implemented
- **Created:** 2026-12-02
- **Updated:** 2026-12-02

## Problem

Workouts recorded with a Polar H10 store hundreds of thousands of 130 Hz ECG samples (`"type": "series"`, `"stream": "ecg"`) in the workout JSONL file, but the workout detail view does not expose or analyze them. Plotting an entire 60–90 minute 130 Hz ECG as one giant chart is unreadable and uninformative; cyclists need actionable highlights (peak intensity, HRV, potential irregular/premature beats) paired with a focused 10-second rhythm strip viewer.

## User Story

As an indoor cyclist using a Polar H10, I want `opendraft` to analyze my recorded 130 Hz ECG for R-peaks, HRV, peak intensity moments, and potential irregular beats (R-R outliers / candidate extrasystoles), and let me inspect any 10-second ECG strip, so that I can meaningfully review my heart rhythm without drowning in raw samples.

## Acceptance Criteria

- [x] `internal/workout` parses `"type": "series"` (`stream: "ecg"`) to detect R-peaks, compute R-R intervals, HRV (RMSSD, SDNN, pNN50), peak HR/power timestamps, and candidate irregular/premature beats (`rr_ms < 0.78 * localMedianRR`).
- [x] `GET /api/workouts/{id}/ecg/summary` returns ECG summary metrics, rolling HRV timeline, peak intensity timestamps, and candidate irregular beat events.
- [x] `GET /api/workouts/{id}/ecg/strip?start_s=...&duration_s=...` returns the raw 130 Hz ECG waveform and detected R-peaks for a focused window (default 10s, max 30s).
- [x] WebUI displays an **ECG Analysis & Rhythm Strip** section (when `has_ecg` is true) with KPIs, quick-jump bookmark chips (Peak HR, Peak Power, Irregular Beat candidates, Cooldown), Prev/Next 10s navigation, and a clinical-grid 10s ECG strip canvas with beat-to-beat R-R/BPM annotations.
- [x] Clicking on a workout chart track jumps the ECG strip viewer to that timestamp.
- [x] Clear non-medical disclaimer is shown alongside algorithmic irregular beat detection.

## Design & Architecture

- **`internal/workout/ecg.go`**: Streaming JSONL parser for `Header`, `Sample`, and `Series` (`ecg`), adaptive derivative-energy R-peak detector with 280 ms refractory period, HRV calculator, irregular beat detector, and windowed strip extractor.
- **`internal/web/server.go`**: Adds `GET /api/workouts/{id}/ecg/summary` and `GET /api/workouts/{id}/ecg/strip`.
- **`internal/web/static/`**: Adds `#workout-ecg-section` with KPIs, bookmark chips, 10s `<canvas>` strip renderer, and click-to-jump integration with the stacked workout charts.

## Out of Scope

- Clinical ECG diagnosis (e.g., AFib/ST-segment classification) or multi-lead ECG support.
- Exporting ECG to EDF/MIT-BIH formats.

## Open Questions

- None.
