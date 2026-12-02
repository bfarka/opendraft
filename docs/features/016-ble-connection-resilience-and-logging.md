# 016: BLE Connection Resilience, Headless BlueZ Agent & Container Logging

- **Status:** Implemented
- **Created:** 2026-12-02
- **Updated:** 2026-12-02

## Problem

When running `opendraft` headless in Docker on Raspberry Pi (`--headless`), several connection and observability issues occur:

1. **Missing container logs:** `docker logs opendraft` only prints the startup WebUI banner. BLE/ANT+ discovery, connect, disconnect, reconnect attempts, GATT `StartNotify` errors, and Shelly HTTP errors are invisible in stdout/stderr.
2. **BlueZ pairing/passkey failures:** `bluetoothd` logs `No agent available for request type 2` and `device_confirm_passkey: Operation not permitted` when no D-Bus pairing agent is registered on a headless host, causing BlueZ to drop the connection.
3. **`StartNotify` disconnect races:** `EnableNotifications` (`StartNotify`) can race with BlueZ disconnecting (`Device is disconnecting. StartNotify is not allowed.` / `Not Connected`) without retrying.
4. **Stale `/api/state` status:** `tinygo.org/x/bluetooth` on Linux does not emit `SetConnectionStateHandler` events for unexpected peripheral disconnects, leaving `status_msg` stuck at `"Connected HR: ..."` even after `hr_connected` becomes `false`.

## User Story

As a headless `opendraft` user running in Docker on a Raspberry Pi, I want BLE heart-rate connections to handle BlueZ pairing and disconnect races automatically, keep `/api/state` status accurate, and emit structured lifecycle/error logs to stdout/stderr so that connections self-heal and `docker logs opendraft` is actionable.

## Acceptance Criteria

- [ ] Structured, timestamped logs are emitted to stderr in headless mode for BLE/ANT+ discovery, connect, disconnect, reconnect, GATT `StartNotify` errors, and Shelly HTTP errors (with consecutive error deduplication/cooldown).
- [ ] TUI mode does not emit background logs to stdout/stderr so terminal rendering stays clean.
- [ ] On Linux, `ble.Source` registers a best-effort `org.bluez.Agent1` (`NoInputNoOutput`) over system D-Bus to handle headless pairing/confirmation requests cleanly.
- [ ] `ble.Source.Connect` retries transient connect / service-discovery / `EnableNotifications` (`StartNotify`) failures before failing.
- [ ] `ble.Source` detects unexpected peripheral disconnects via `dev.Connected()` polling so `stream.ch` closes on Linux and triggers `Bridge` reconnection.
- [ ] `Bridge` keeps `hr_connected` and `status_msg` in sync when HR signal times out or disconnects.

## Design & Architecture

- **`internal/logging`:** Lightweight `log/slog` wrapper defaulting to `io.Discard`, enabled to `os.Stderr` (text format with timestamps) when running `--headless`.
- **`internal/hr/ble/agent_linux.go` / `agent_other.go`:** Platform-specific BlueZ `org.bluez.Agent1` registration using `github.com/godbus/dbus/v5` (`NoInputNoOutput` capability).
- **`internal/hr/ble/scanner.go`:** Retry loop around connect + GATT setup + `EnableNotifications`, plus a per-connection `dev.Connected()` watchdog goroutine that triggers `handleDisconnect` when the link drops.
- **`internal/fan/shelly/client.go`:** Structured error logging with cooldown/recovery logging for unreachable Shelly devices.
- **`internal/web/bridge.go` & `cmd/opendraft/main.go`:** Lifecycle logging, `SavedHRDeviceID()` support in `ReconnectHR`, and `SyncHRState()` / timeout synchronization so `status_msg` never stays `"Connected HR: ..."` after `hr_connected` drops to `false`.

## Out of Scope

- Replacing `tinygo.org/x/bluetooth` with a custom BlueZ-only BLE stack.
- Interactive passkey entry UI for pairing-required peripherals.
