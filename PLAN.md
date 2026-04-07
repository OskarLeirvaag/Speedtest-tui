# Development Plan

This checklist tracks the repository bootstrap and the first implementation milestones.

## Foundation

- [x] Create project docs (`README.md`, `PLAN.md`)
- [x] Choose TUI foundation: Bubble Tea-based shell
- [ ] Lock the visual system for the first build: palette, borders, status line, and animation rules
- [ ] Design a substantial `Makefile` using `../Lootsheet/Makefile` as the baseline
- [ ] Add CI for `go test ./...`
- [ ] Add release metadata and build instructions

## Tooling and Make Targets

- [ ] Copy the useful structure of `../Lootsheet/Makefile` for `build`, `fmt`, `imports`, `test`, `vet`, `lint`, `vuln`, `deadcode`, and `check`
- [x] Require `goimports`, `golangci-lint`, `govulncheck`, and `deadcode` from day one
- [ ] Add app-specific targets for `run` and local binary output
- [ ] Decide whether cross-build targets are needed in v1 or should wait until packaging work starts
- [ ] Document the Makefile as the default developer entrypoint in the README

## Backend Research

- [ ] Review candidate backends for legal and service-term risk
- [ ] Compare Go integration options for public-server and self-hosted backends
- [ ] Choose and document the v1 measurement backend
- [ ] Record why rejected backend options were rejected

## Visual and Interaction Design

- [ ] Define a cyberpunk theme with explicit colors for primary, muted, warning, success, upload, and error states
- [ ] Prefer full Unicode panel chrome and symbols instead of limiting the UI to ASCII-safe output
- [ ] Borrow structural ideas from `../Lootsheet` without copying implementation: boxed layout, keyboard-first footer, compact-mode fallback, and background animation layer
- [ ] Borrow density and terminal polish cues from `btop++` without cloning its layout literally
- [ ] Decide whether the main run screen is single-panel staged flow or multi-panel instrument cluster
- [ ] Define the waiting-state animation set: spinner, throughput graph, data rain, scanline, or signal pulse
- [ ] Document readability rules so the visual style never obscures live metrics

## TUI

- [ ] Build a Bubble Tea application shell with custom layout and theme helpers
- [ ] Implement animated staged run flow
- [ ] Render live metrics for latency, download, and upload
- [ ] Add keyboard controls for cancel, retry, and help
- [ ] Handle terminal resize and narrow-width layouts

## History

- [ ] Add SQLite-backed result storage using a pure-Go driver
- [ ] Define result schema and migrations
- [ ] Persist successful and partial test results
- [ ] Build a history view with filters and summary stats

## Provider Layer

- [ ] Implement the first provider adapter behind `internal/provider`
- [ ] Add server discovery/listing support
- [ ] Capture ping, jitter, download, and upload in a stable result type
- [ ] Convert provider-specific errors into user-facing states

## Testing

- [ ] Add unit tests for domain formatting helpers
- [ ] Add command-level smoke tests
- [ ] Add provider contract tests with mocks
- [ ] Add TUI state-transition tests
- [ ] Add SQLite persistence tests
- [ ] Add an end-to-end successful run test
