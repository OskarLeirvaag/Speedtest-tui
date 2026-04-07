# speedtest-tui

`speedtest-tui` is a Go terminal app for network speed testing with a better waiting experience than typical CLIs. The goal is a small repo with strong terminal UX, a clean architecture, and room for multiple measurement backends without coupling the whole project to one provider.

## What We Are Making

The v1 target is a terminal-first speed test app with:

- animated run flow for discovery, latency, download, upload, and summary
- local result history
- a backend abstraction so the measurement engine can change without rewriting the TUI
- Linux and macOS as the primary targets
- a deliberate cyberpunk visual identity rather than a neutral dashboard

This repo is not positioned as an unofficial `speedtest.net` client. The architecture is intentionally backend-agnostic until the legal and technical review of candidate providers is complete.

## Why This Exists

Existing speed test CLIs are usually functional but dull. They also tend to give poor feedback while they work. This project aims to keep the utility of a CLI while making the terminal experience feel deliberate:

- live progress and staged feedback instead of silent waiting
- a structured result model instead of one-off text dumps
- local history so repeated testing is useful
- backend isolation so we can evaluate performance and compliance tradeoffs cleanly
- a strong visual language inspired by terminal-native control panels rather than plain text output

## Visual Direction

`Lootsheet` is the main structural inspiration for the interface direction, not for the feature set. The parts worth carrying over are:

- boxed, cell-based panel composition instead of default widget styling
- keyboard-first navigation and clear footer help
- section-specific accent colors and strong status bars
- responsive compact layouts when the terminal is too small
- lightweight background animation to keep waiting states alive

For `speedtest-tui`, that direction should be translated into a cyberpunk shell:

- dark background with neon magenta, cyan, and amber accents
- full Unicode chrome is preferred over ASCII-only presentation where terminals support it
- secondary accents for warning, upload, and diagnostic states
- animated scanlines or signal haze used sparingly behind the main panels
- high-contrast throughput and latency panels that feel like a terminal instrument cluster
- draw inspiration from `btop++` for density, panel clarity, and terminal-native polish
- no fake hacker gimmicks that make metrics harder to read

The implementation should use Bubble Tea for the application model and interaction loop, while borrowing `Lootsheet`-style ideas for layout discipline, panel hierarchy, and visual atmosphere.

## Backend and Legal Posture

The first implementation milestone is backend research, not hard-coding a provider:

- `taganaka/SpeedTest` is a reference point for UX and performance ideas only
- `showwin/speedtest-go` is a candidate Go backend, not a committed dependency yet
- self-hosted or open alternatives such as LibreSpeed remain viable if public service terms make unofficial clients a bad fit

The repo should only adopt a backend after reviewing:

- service terms and acceptable-use constraints
- whether the integration depends on scraping, undocumented APIs, or brittle reverse engineering
- whether the backend can provide repeatable, realistic measurements in Go

## Planned Architecture

The codebase is split into small internal packages:

- `cmd/speedtest-tui`: process entrypoint and subcommand dispatch
- `internal/app`: command coordination
- `internal/domain`: shared result and server types
- `internal/provider`: backend interface and provider selection
- `internal/history`: persistence interfaces and future SQLite implementation
- `internal/tui`: terminal presentation, theme system, layout engine, and animated run flow

The planned TUI stack is:

- `bubbletea` for the app loop and screen state
- `bubbles` for reusable interaction primitives where they help
- `lipgloss` for styling, borders, and layout composition
- custom render helpers for charts, ambient effects, and metric panels that need more control than stock components

The intended command surface is:

- `speedtest-tui run`
- `speedtest-tui history`
- `speedtest-tui servers`

## Build and Dev Workflow

The repo should ship with a substantial `Makefile`, borrowing the useful shape of `../Lootsheet/Makefile` so local development stays consistent and boring:

- keep a single `make check` target as the main local quality gate
- include explicit targets for formatting, import sorting, tests, vetting, linting, vulnerability scanning, and dead-code detection
- add app-specific targets once the binary exists, such as `run`, `build`, `install`, and release builds
- only add heavier targets such as demo capture or packaging when the project is stable enough to benefit from them

The initial target set should be planned around:

- `build`
- `run`
- `fmt`
- `imports`
- `test`
- `vet`
- `lint`
- `vuln`
- `deadcode`
- `check`

Where possible, the command behavior should mirror `Lootsheet` so the maintenance workflow feels familiar.

The expected day-one local toolchain should include:

- `goimports`
- `golangci-lint`
- `govulncheck`
- `deadcode`

## Repo Status

This repository currently contains:

- a Go project scaffold with a Bubble Tea entrypoint
- an M-Lab NDT7 provider for the first real backend
- a SQLite-backed history store with compact sample retention
- a `Lootsheet`-style Makefile and a CI smoke check
- a first pass at the cyberpunk run screen

## Development

Current local workflow:

```bash
make test
make run
make check
```

The current implementation is intentionally narrow: M-Lab is the first backend, `servers` degrades cleanly because M-Lab auto-selects the target, and the run screen focuses on live throughput with a compact diagnostics panel.
