# 009: CI Test Coverage, Test Results & Go Coding Standard Checks

- **Status:** Implemented
- **Created:** 2026-12-02
- **Updated:** 2026-12-02

## Problem

The existing CI workflow (`.github/workflows/ci.yml`) only runs `go vet`, `go test -race ./...`, and `go build`. It does not surface structured test results, measure or track test coverage, prevent coverage regressions on pull requests, or enforce Go coding standards (`gofmt`, `golangci-lint`).

## User Story

As a maintainer, I want GitHub-native test results, coverage reporting with regression checks, and Go coding standard linting in CI (and matching local `Makefile` targets) so that code quality and test coverage remain consistent without relying on external SaaS tools.

## Acceptance Criteria

- [ ] CI runs a dedicated `lint` job checking `gofmt -l .`, `go vet ./...`, and `golangci-lint` using `.golangci.yml`.
- [ ] All existing lint findings in the repository are resolved so `golangci-lint` passes cleanly.
- [ ] CI runs tests with `-race` and `-covermode=atomic`, producing `junit.xml`, `coverage.out`, and `coverage.html`.
- [ ] Test results are published natively in GitHub Actions (Check Run + Job Summary) via `dorny/test-reporter`.
- [ ] Coverage summary (total and per-package) is published to the GitHub Job Summary and as a sticky PR comment (for same-repo PRs).
- [ ] `junit.xml`, `coverage.out`, and `coverage.html` are uploaded as workflow artifacts.
- [ ] PRs fail if total statement coverage decreases compared to the latest `main` baseline cached in GitHub Actions Cache.
- [ ] `Makefile` includes `fmt-check`, `lint`, and `coverage` targets, and `check` runs `fmt-check vet lint test`.
- [ ] `.githooks/pre-push` runs a lightweight `gofmt -l` check alongside `go vet ./...`.

## Design & Architecture

- **Linting:** `.golangci.yml` (v2 schema) enabling `errcheck`, `govet`, `ineffassign`, `staticcheck`, `unused`, `misspell`, `revive`, `gocritic`, and `gofmt` formatter checks.
- **Test Execution & Results:** `gotestsum` generates `junit.xml` and `coverage.out`; `dorny/test-reporter` renders JUnit results in GitHub Checks.
- **Coverage & Delta Gate:** `go tool cover` produces `coverage.html` and per-package/total percentages. `push` to `main` saves `coverage-baseline.txt` in `actions/cache`; `pull_request` restores the latest `coverage-baseline-main-*` cache entry, posts a sticky PR comment via `actions/github-script`, and fails if `pr_coverage < main_coverage`.

## Out of Scope

- Third-party SaaS coverage services (e.g., Codecov, Coveralls).
- Enforcing an arbitrary global minimum coverage percentage (only regressions against `main` are blocked).
- Full `golangci-lint` or test suite execution inside `.githooks/pre-push` (kept fast with `go vet` and `gofmt`).
