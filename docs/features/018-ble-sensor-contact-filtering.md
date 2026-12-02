# 018: BLE Sensor Contact & Zero-BPM Filtering

- **Status:** Implemented
- **Created:** 2026-12-02
- **Updated:** 2026-12-02

## Problem

When a BLE heart rate monitor (such as a Polar H10) is taken off or unsnapped from the strap, it can remain awake and connected over BLE for a short period, continuing to send GATT `0x2A37` Heart Rate Measurement notifications with either `Sensor Contact: not detected` or `0` BPM (and occasionally noisy phantom values while off-strap). Because `opendraft` currently ignores the GATT Sensor Contact status bits and forwards `0` BPM readings on BLE, `Loop.HandleHR` keeps refreshing `lastHRAt`, preventing `Loop.CheckTimeout` from timing out and keeping the rolling HR window / fan active.

## User Story

As a cyclist using a BLE HR strap, I want `opendraft` to ignore off-strap and zero-BPM BLE packets so that the fan control loop times out cleanly after I remove or unsnap my heart rate sensor.

## Acceptance Criteria

- [x] `ParseHeartRateMeasurement` inspects GATT `0x2A37` Sensor Contact bits (`flags & 0x06`) and returns `ErrNoSensorContact` when contact is supported (`0x04`) and not detected (`flags&0x06 == 0x04`).
- [x] Packets from devices that do not support Sensor Contact (`flags&0x04 == 0`) or that report contact detected (`flags&0x06 == 0x06`) continue to parse normally.
- [x] BLE HR notification handling in `internal/hr/ble/scanner.go` ignores packets with parse errors (including `ErrNoSensorContact`) or `bpm == 0`, matching ANT+ behavior.
- [x] Table-driven unit tests cover Sensor Contact supported/not-detected, supported/detected, and unsupported flag combinations.

## Design & Architecture

- `internal/hr/ble/parser.go`:
  - Define `ErrNoSensorContact = errors.New("sensor contact not detected")`.
  - In `ParseHeartRateMeasurement`, after validating packet length, check `flags&0x06 == 0x04` and return `0, ErrNoSensorContact`.
- `internal/hr/ble/scanner.go`:
  - In `EnableNotifications` callback, skip sending to `stream` when `parseErr != nil || bpm == 0`.

## Out of Scope

- Filtering or smoothing non-zero noise spikes when `Sensor Contact` is not supported or falsely reported as detected.
- Changing `Loop.hrTimeout` (10s) or rolling window percentile behavior.
