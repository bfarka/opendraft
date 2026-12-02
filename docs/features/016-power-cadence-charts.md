# 016: Live Power & Cadence Charts

- **Status:** Implemented
- **Created:** 2026-12-02
- **Updated:** 2026-12-02

## Problem

The WebUI shows live power and cadence only as numbers, while heart rate has a rolling history chart.

## User Story

As a rider, I want rolling power and cadence charts like the HR one so that I can see trends at a glance.

## Acceptance Criteria

- [x] WebUI shows a rolling Power (W) chart and a rolling Cadence (rpm) chart next to the HR history chart.
- [x] Charts show a placeholder until a trainer is connected and samples arrive.
- [x] Each chart shows the latest value and the window average.

## Design & Architecture

Client-side only: `app.js` keeps a 120-sample ring buffer per metric (one sample per second, taken from the SSE state stream while `trainer_connected`) and renders SVG charts with a shared helper. No API changes.

## Out of Scope

- Server-side history, TUI charts, persistence across page reloads.

## Open Questions

- None.
