# 022: Architecture Optimization & Coordinator Extraction

- **Status:** Implemented
- **Created:** 2026-12-04
- **Updated:** 2026-12-04

## Problem

As features were added (`WebUI`, `ANT+`, workouts, `EKG`, smart trainers, runtime recovery), orchestration logic accumulated in `internal/web/bridge.go`, `internal/tui/model.go`, and `cmd/opendraft/main.go`. Additionally:
1. `control.Loop` executes Shelly HTTP calls (`FanController.SetSpeed` / `Off`) synchronously while holding `l.mu.Lock()`, stalling `State()`, `HandleHR()`, and `Reconcile()` when Wi-Fi/HTTP is slow.
2. `workout.Recorder.RecordSeries` flushes `bufio.Writer` on every 130 Hz EKG packet (~5×/sec).
3. `web.Bridge` duplicates EKG pumping in `ConnectHR`, checks legacy `BLEDeviceID` in `ReconnectHR`, and calls `syncWorkout()` on every `Notify()`.
4. `domain.EKGSource` relies on mutable `active` state in `internal/hr/multi/source.go` rather than binding EKG streams to a connection.

## User Story

As a maintainer and user, I want non-blocking fan control, reduced disk/lock overhead, and a shared `internal/app` coordinator so that the UI stays responsive on slow Wi-Fi, bugs from duplicated orchestration are eliminated, and unit test coverage increases.

## Acceptance Criteria

- [x] `control.Loop` performs `FanController` I/O outside `l.mu` via a coalescing async worker without leaking goroutines.
- [x] `workout.Recorder.RecordSeries` buffers writes and flushes on the 1 Hz ticker and on session stop.
- [x] `web.Bridge.ConnectHR` does not spawn duplicate EKG reader goroutines, `ReconnectHR` uses `SavedHRDeviceID()`, and `Notify()` does not trigger `syncWorkout()`.
- [x] Shared orchestration (curve validation/persistence, scanning, HR/Trainer/EKG streaming, reconnects, and runtime state recovery) lives in `internal/app`, with `web.Bridge`, `tui.Model`, and `cmd/opendraft` delegating to it.
- [x] `HeartRateSource` binds EKG streaming to a connection via `domain.EKGConnecter` (legacy `EKGSource`/`multi.Source.EKG()` still uses mutable `active` for backward compatibility).
- [x] `go fmt ./...`, `go vet ./...`, and `go test -race ./...` pass with improved coverage.

## Design & Architecture

- `internal/control/loop.go`: coalescing single-worker goroutine for `FanController` commands.
- `internal/workout/recorder.go`: 1 Hz buffered flush for `RecordSeries`.
- `internal/app`: `Coordinator` owning device discovery, connection/reconnect loops, curve config, workout sync, and `internal/state` persistence.
- `internal/domain/domain.go` & `internal/hr/multi/source.go`: connection-scoped EKG channel or session interface.

## Out of Scope

- Changing external HTTP/SSE API routes or JSON payload schemas.
- Changing TUI keybindings or WebUI visual layout.
