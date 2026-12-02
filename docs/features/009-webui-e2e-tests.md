# 009: WebUI End-to-End Tests & CI PR Reporting

- **Status:** Implemented
- **Created:** 2026-12-02
- **Updated:** 2026-12-02

## Problem

`opendraft` has Go unit/HTTP handler tests (`internal/web/server_test.go`), but no real-browser end-to-end tests exercising `index.html`, `style.css`, and `app.js` together against a running server (SSE updates, SVG chart rendering, modal dialogs, form validation, persistence, and responsive layout). Without automated browser tests and PR visibility, regressions in client-side JavaScript or markup can slip through unnoticed.

## User Story

As a developer or contributor, I want automated browser UI tests that run easily locally and in CI with clear PR reporting so that WebUI regressions are caught before merge.

## Acceptance Criteria

- [x] Playwright (`@playwright/test`) test suite lives in `tests/ui/` and launches `opendraft --mock --headless` against an isolated temporary config file.
- [x] Tests cover:
  - Live SSE connection, version badge, mock device status, live/effective BPM, and SVG chart rendering.
  - Fan Start/Stop toggle (`#toggle-run-btn`) and badge state updates.
  - Control mode switching (`AUTO` / `MANUAL`), `+10%`/`-10%` step buttons, and manual speed slider.
  - Curve & window settings form submission and persistence across page reload.
  - Thresholds modal dialog (`#thresholds-dialog`) validation error handling and saving.
  - Device discovery modal dialog (`#devices-dialog`) scanning and mock device listing.
  - Zero console/page errors and no horizontal overflow on desktop and mobile viewports.
- [x] `Makefile` provides `ui-install`, `test-ui`, and `test-ui-headed` targets for local development.
- [x] `.github/workflows/ci.yml` runs the Playwright UI tests on pushes and pull requests, writes a Markdown summary to `$GITHUB_STEP_SUMMARY`, uploads the HTML report artifact (and failure traces/screenshots), and posts/updates a sticky summary comment on the PR.

## Design & Architecture

- **Test Runner:** `@playwright/test` in `tests/ui/` using Chromium.
- **Server Under Test:** `playwright.config.js` `webServer` starts `opendraft --mock --headless --web-addr 127.0.0.1:18081 --config <temp-dir>/config.json` (built binary or `go run ./cmd/opendraft`).
- **Reporters:**
  - Local: `list` + `html` (`tests/ui/playwright-report`, never auto-opened in CI).
  - CI: `github` (annotations on PRs), `json` (`tests/ui/test-results/results.json`), `html`, and `list`.
- **PR Reporting:** A Node script (`.github/scripts/format-ui-report.mjs` or inline `actions/github-script@v7`) parses `results.json` to write `$GITHUB_STEP_SUMMARY` and upsert a sticky PR comment (`<!-- opendraft-ui-tests -->`) with pass/fail/skip counts, duration, per-test status, and a link to the workflow run & downloadable HTML report artifact.

## Out of Scope

- Testing the Bubbletea TUI in a real browser (covered by `internal/tui/model_test.go`).
- Cross-browser matrix (Firefox/WebKit) in CI; Chromium is sufficient for fast, reliable PR checks.
- Testing against physical BLE or Shelly hardware in CI.
