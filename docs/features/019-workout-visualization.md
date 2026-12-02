# 016: Strava/Garmin-Style Workout Analysis & Visualization

- **Status:** Implemented
- **Created:** 2026-12-02
- **Updated:** 2026-12-02

## Problem

The initial workout detail view in the WebUI renders all recorded metrics (Heart Rate, Fan Speed, Power, Cadence) into a single small SVG chart without Y-axes for Power/Cadence, without smoothing or downsampling for multi-hour 1 Hz sessions, and without interactive scrubbing, zoom, or zone breakdowns. Compared to Strava or Garmin Connect, long indoor cycling workouts look cluttered and are difficult to analyze.

## User Story

As an indoor cyclist, I want my recorded workouts in the WebUI to display Strava/Garmin-style stacked metric charts, cycling & cooling summary KPIs, interactive crosshair scrubbing, range zoom, and zone distributions, so that I can clearly inspect intervals and understand how my fan responded to my effort.

## Acceptance Criteria

- [x] Workout detail renders **stacked, synchronized SVG chart tracks** (Power, Heart Rate + Effective HR, Cadence, Fan Speed) with dedicated Y-axes, gridlines, translucent area fills, and a shared time X-axis.
- [x] **Smoothing selector** (`Raw`, `5s`, `15s`, `30s`) and automatic bucketed downsampling keep 1+ hour workouts crisp and readable.
- [x] **Interactive synchronized crosshair** across all tracks updates a live readout bar with exact elapsed time and per-metric values on pointer hover/touch.
- [x] **Drag-to-zoom range selection** allows inspecting any interval with live interval stats (duration, avg/max power, avg/max HR, avg cadence, avg fan) and a Reset Zoom control.
- [x] **Enhanced summary KPIs** include Total Work (kJ), Normalized Power (NP), Variability Index (VI), Max Cadence, Efficiency Factor (EF), Aerobic Decoupling (Pw:HR), 60s HR Recovery (HRR), and Avg Crank Torque when power/cadence/HR data is present.
- [x] **Training State & Trends** summary card on the Workouts tab aggregates 7-day and 28-day volume, work (kJ), acute-to-chronic load ratio, and an Efficiency Factor trend sparkline across recorded workouts.
- [x] **Zone distribution bars** show time and percentage across Heart Rate / Fan Curve zones and Power bands.
- [x] Responsive layout with `tabular-nums`, light/dark theme support, and zero horizontal overflow on desktop and mobile viewports.

## Design & Architecture

- **`internal/web/static/index.html`**: Adds workout chart toolbar (smoothing controls, zoom reset, live scrub readout), interval selection banner, stacked chart container, and zone distribution cards inside `#workout-detail-card`.
- **`internal/web/static/app.js`**:
  - Computes cycling analytics (Normalized Power via 30s rolling average, Total Work in kJ, Variability Index) and zone distributions client-side from the `/api/workouts/{id}` payload (no backend breaking changes required).
  - Implements moving-average smoothing, bucketed downsampling for large sample counts, synchronized multi-track SVG rendering, pointer crosshair scrubbing, and drag-to-zoom selection.
- **`internal/web/static/style.css`**: Styles stacked chart tracks, scrub readout, smoothing segmented control, zone distribution bars, and responsive mobile layout.

## Out of Scope

- Backend `.fit` / `.tcx` export or external Strava/Garmin upload.
- High-frequency 130 Hz ECG waveform playback inside the workout detail view.

## Open Questions

- None.
