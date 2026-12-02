# 011: Linux Release Binaries on GitHub Releases

- **Status:** Implemented
- **Created:** 2026-12-01
- **Updated:** 2026-12-02

## Problem

`opendraft` tags/releases were created without Linux binary assets attached, forcing users to build from source even when they only needed a runnable binary.

## User Story

As a Linux user, I want each GitHub Release to include ready-to-download `amd64` and `arm64` binaries so that I can run `opendraft` without a local Go toolchain build.

## Acceptance Criteria

- [x] On each published GitHub Release, CI builds and uploads `opendraft-linux-amd64` and `opendraft-linux-arm64`.
- [x] Uploaded binaries embed the release tag as the application version.
- [x] The workflow keeps Linux binary assets only on the latest 10 non-draft releases by removing these assets from older releases.

## Design & Architecture

- Extended `.github/workflows/release-please.yml` to trigger `release-binaries` directly from `needs.release-please.outputs.release_created == 'true'` (since `GITHUB_TOKEN`-created releases do not trigger `on: release` workflows), as well as `release.published` and `workflow_dispatch` (for manual backfills).
- Checked out `TAG_NAME` explicitly and added a matrix build job for `GOOS=linux` and `GOARCH in [amd64, arm64]`, with `CGO_ENABLED=0`.
- Uploaded assets to the current release via `gh release upload`.
- Added a cleanup job using `actions/github-script` to delete matching Linux binary assets from non-draft releases older than the latest 10.

## Out of Scope

- Windows/macOS release binaries.
- Archive/checksum/signing workflows.
