# 021: Activity & Fan State Recovery Across Restarts

- **Status:** Implemented
- **Created:** 2026-12-04
- **Updated:** 2026-12-04

## Problem

Currently, `opendraft` treats process lifetime as session lifetime:

1. **Active workouts are lost or split on restart:** `workout.Recorder` keeps active session state in memory. On graceful exit (`SIGINT`/`SIGTERM`), `Recorder.Close()` finalizes the workout (or deletes it if `< 10s`); on a crash, the `.jsonl` file is left incomplete without a `summary` line. Restarting `opendraft` mid-ride always starts a brand-new workout file.
2. **Fan state is reset on restart:** `control.Loop` initializes to `Mode: AUTO`, `Running: false`, `ManualSpeed: 0`, and an empty `HRWindow`. In headless mode, `runHeadless()` always starts in `AUTO` mode (`MinSpeed` while waiting for HR), losing any `MANUAL` speed setting, `AUTO` target speed, or explicit user `STOPPED` state.

## User Story

As an indoor cyclist, I want my active workout and last fan state (`Running`, `AUTO`/`MANUAL`, manual/last target speed) to survive an `opendraft` restart or crash within a reasonable recovery window so that my ride continues seamlessly in a single activity without manual reconfiguration—while keeping safety guards if sensors are offline or the session is stale.

## Acceptance Criteria

### Runtime State Persistence
- [x] `opendraft` persists a lightweight runtime state file (`state.json`, separate from user `config.json`) atomically via temp-file + rename, containing:
  - `version`, `updated_at`
  - `fan`: `running`, `mode` (`AUTO` | `MANUAL`), `manual_speed` (`0–100`), `last_speed` (`0–100`), `updated_at`
  - `active_workout`: `id`, `started_at` (when a workout is active; cleared on explicit user Stop)
- [x] Explicit user Stop (`Running: true -> false` via WebUI or TUI) persists `fan.running = false` and clears `active_workout`, while preserving `mode` and `manual_speed`.

### Activity Survival & Resumption
- [x] Graceful shutdown (`SIGINT`/`SIGTERM`) detaches `workout.Recorder` (flushes and closes the `.jsonl` file **without** writing a `summary` line or deleting `< 10s` files) so the workout remains resumable.
- [x] On startup, if `active_workout` is present and the gap since its last recorded sample is within the recovery window (default: **15 minutes**, configurable):
  - `Recorder.Resume()` reopens `<id>.jsonl`, recovers `startedAt`, sample count, and stats accumulator (`min`/`max`/`sum`/`count`), truncates any crash-corrupted partial trailing line, and appends new samples to the same file.
  - `ElapsedSec` and WebUI `recording_elapsed_s` continue from the original `startedAt` wall-clock time (clamped `>= maxElapsed` for NTP clock-jump safety).
- [x] If the gap exceeds the recovery window:
  - The stale workout is finalized (`Store.FinalizeIncomplete`) with `EndedAt` set to its last recorded timestamp and is **not** resumed.
  - `fan.running` is reset to `false` so a stale session never turns the fan on unexpectedly.

### Fan State Recovery & Safety
- [x] On startup, `control.Loop` restores `mode` and `manual_speed` from `state.json` even when `running` is `false`.
- [x] If `fan.running` was `true` within the recovery window:
  - `control.Loop` starts in `running = true`.
  - In `MANUAL` mode, it immediately targets `manual_speed`.
  - In `AUTO` mode while HR has not yet reconnected, it holds `last_speed` for a brief HR reconnect grace period (e.g. **30–60s**), then drops to `0%` if HR remains offline, or resumes normal `HRWindow` + `SpeedMapper` control as soon as HR data arrives.
- [x] If the fan controller (Shelly dimmer) is unreachable at startup, `Loop.Reconcile()` retries applying the target speed with backoff until the device responds.
- [x] TUI `rebuildLoop()` preserves current `Loop` state across config/device reloads.

### UI / UX
- [x] WebUI (`/api/state`, `/api/events`) and TUI immediately reflect recovered `running`, `mode`, `manual_speed`, `target_speed`, and `recording_workout_id` / `recording_elapsed_s`.
- [x] TUI dashboard (`internal/tui/dashboard.go`) displays a compact `REC mm:ss` indicator when a workout is active, matching WebUI parity.
- [x] When `running && mode == AUTO && !hr_connected && target_speed > 0`, UI displays a clear static non-error status hint (e.g. `"Holding last speed while HR reconnects…"`).
- [x] When `Loop.Reconcile()` is retrying an unreachable dimmer, UI surfaces a non-fatal retrying message rather than a permanent failure.

## Design & Architecture

- **New package `internal/state`:** `RuntimeState`, `FanState`, `ActiveWorkoutState`, atomic `Load(path)` / `Save(path)`, `DefaultPath()` alongside `workoutsDir` (e.g. `~/.local/share/opendraft/state.json`).
- **Extensions to `internal/workout`:**
  - `Recorder.Detach()` for process shutdown (flush + close without `RecordSummary`).
  - `Recorder.Resume(id, snap, meta)` to scan existing `.jsonl`, truncate partial trailing lines, rebuild `statsAccumulator`, check staleness, and reopen for append.
  - `Store.FinalizeIncomplete(id, endedAt)` for stale unclosed workouts.
- **Extensions to `internal/control`:**
  - `Loop.Restore(RestoredState)` to seed `mode`, `manualSpeed`, and `restoredSpeed`.
  - `AUTO` startup hold (`restoredSpeed` until first HR packet or grace timeout).
  - `Loop.Reconcile(ctx)` called on the 1s tick to retry failed `SetSpeed` calls with backoff.
- **Wiring (`internal/web/bridge.go`, `cmd/opendraft/main.go`, `internal/tui/model.go`):**
  - Restore `Loop` + `Recorder` before starting HTTP/SSE server or TUI.
  - Persist `state.json` on `Start`, `Stop`, `SetMode`, `SetManualSpeed`, and debounced/delta-gated `TargetSpeed` changes in `AUTO` mode.
  - On `SIGINT`/`SIGTERM` while `fan.running == true`, leave the physical Shelly dimmer at its last hardware state (do **not** call `fanCtrl.Off()`) and preserve `fan.running = true` in `state.json` so cooling continues uninterrupted across the restart. Explicit user Stop continues to turn the fan off.
  - Configurable `recovery_window_minutes` (default `15`) in `config.json`.

## Out of Scope

- Cross-machine state sync or cloud backup.
- Retroactively merging previously split workout `.jsonl` files.
- Persisting the full 120s `HRWindow` ring buffer across restarts (holding `last_speed` during HR reconnect provides smooth cooling without extra state churn).
- Fabricating high-frequency ECG/HR samples across the downtime gap.

## Decisions (Resolved)

1. **Recovery window:** **15 minutes** default, configurable in `config.json`.
2. **Shutdown fan behavior:** On `SIGINT`/`SIGTERM` while running, **leave the physical fan at its last hardware state** during restart (only explicit user Stop turns it off).
3. **`AUTO` HR grace period:** Hold `last_speed` for **30–60s** (e.g., 45s default) with a **static UI hint**, then drop to `0%` if HR remains offline.
4. **`HRWindow` persistence:** **Skipped for v1** (holding `last_speed` until live HR fills the window).
5. **TUI `REC` indicator:** **Yes**, add a compact `REC mm:ss` indicator to the TUI dashboard for WebUI parity.
