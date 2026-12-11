# 023: Automated Dependency Updates with Renovate

- **Status:** Implemented
- **Created:** 2026-12-05
- **Updated:** 2026-12-05

## Problem

Dependencies in `go.mod`, GitHub Actions workflows, and `tests/ui/package.json` need regular, predictable updates without flooding CI with redundant or broken pull requests.

## User Story

As a maintainer, I want a daily scheduled and manually triggerable Renovate GitHub Action with sensible grouping so that dependencies stay up to date with minimal noise.

## Acceptance Criteria

- [x] `renovate.json` configures Conventional Commit PR titles (`chore(deps): ...`) to satisfy `pr-lint.yml`.
- [x] Lockstep Go OpenTelemetry packages (`go.opentelemetry.io/*`) are grouped into a single PR for minor/patch updates.
- [x] Non-major GitHub Actions updates are grouped together; major updates remain separate.
- [x] `.github/workflows/renovate.yml` runs daily on a cron schedule and supports manual `workflow_dispatch` triggers.
- [x] `.github/dependabot.yml` is removed to prevent duplicate dependency PRs.

## Design & Architecture

- `renovate.json` extends `config:recommended`, enables `semanticCommits` and `postUpdateOptions: ["gomodTidy"]`, sets `prConcurrentLimit: 10` and `prHourlyLimit: 5`, and defines `packageRules` for OpenTelemetry and GitHub Actions grouping.
- `.github/workflows/renovate.yml` runs `renovatebot/github-action@v48.0.1` on `schedule` (`0 6 * * *`) and `workflow_dispatch`, using `secrets.RENOVATE_TOKEN || github.token`.

## Out of Scope

- Automatic merging (`automerge`) of dependency PRs.
