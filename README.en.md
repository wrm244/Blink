<p align="center">
  <img src="docs/images/logo.png" width="112" alt="Blink logo" />
</p>

<h1 align="center">Blink</h1>

<p align="center">
  <strong>A quiet cross-platform eye-care reminder desktop app that lives in your menu bar</strong><br />
  Focus for 20 minutes, then look about 20 feet away for 20 seconds.
</p>

<p align="center">
  English · <a href="./README.md">简体中文</a> · <a href="https://wrm244.github.io/Blink/">Website</a>
</p>

<p align="center">
  <img src="docs/images/settings-en.webp" width="760" alt="Blink timing settings in the dark theme" />
</p>

Blink is a desktop app for macOS and Windows. It stays out of your way, gives you a short heads-up before each break, shows a calm full-screen break countdown, and keeps a local record of your focus and rest rhythm. No account and no cloud sync.

## Features

| Feature | Details |
| --- | --- |
| First-run onboarding | Choose language, appearance, and initial settings on first launch; the timer only starts when you press Start focusing |
| Focus cycle | Focus, heads-up, short break, and long break advance in order. Defaults: 20-minute focus, 20-second short break, and a 5-minute long break after every 4 short breaks |
| Timing presets | Built-in 20-20-20, Pomodoro (25/5), 52/17, and custom schemes; every duration can be adjusted independently |
| Pre-break notice | A countdown card appears before the break starts, with an option to postpone the break or wait for it to begin |
| Multi-monitor overlay | Creates a full-screen countdown overlay on every display, covering the Dock and menu bar, and destroys the windows when the break ends to release memory |
| Menu-bar status and actions | Shows the time remaining in the menu bar; start a break now, skip, postpone, pause/resume, reset the cycle, open settings, or quit |
| Meeting and media auto-pause | On macOS, Blink pauses while any application is using the microphone or playing audio, then resumes automatically when the activity ends so meetings and videos are not interrupted |
| Idle and sleep aware | Pauses after a period of inactivity; after system sleep, resets the focus period instead of firing a stale break |
| Work schedule | Configure multiple daily work ranges (for example morning and afternoon with a lunch gap); starts and stops the timer automatically at range boundaries, supports overnight ranges and migrates legacy single-range settings |
| Statistics and daily goal | Monthly focus time, break time, break count, and active days, plus a calendar heatmap and a daily focus goal ring |
| Global shortcuts | Four customizable shortcuts for starting a break, skipping, postponing, and opening settings |
| Appearance and language | Dark, light, or system theme; Simplified Chinese and English UI with matching localized tray menus |
| Windows support | Native tray integration, NSIS installer, launch at login, and close-window behavior (ask, background, or quit) |
| Local data | Settings and statistics stay on your machine; there is no account system or remote sync |

## Screenshots

### Pre-break notice

<p align="center">
  <img src="docs/images/notice-en.webp" width="680" alt="Pre-break notice showing 8 seconds remaining with a postpone button" />
</p>

### Full-screen break

<p align="center">
  <img src="docs/images/break-en.webp" width="760" alt="Full-screen break overlay with a centered countdown and break guidance" />
</p>

### Auto-pause options

<p align="center">
  <img src="docs/images/options-en.webp" width="760" alt="Blink options screen with meeting and media auto-pause settings" />
</p>

### Statistics and daily goal

<p align="center">
  <img src="docs/images/stats-en.webp" width="760" alt="Blink statistics screen with monthly summary, daily goal ring, and calendar heatmap" />
</p>

## Install and run

### Download

Get the latest build from [Releases](https://github.com/wrm244/Blink/releases):

- macOS: `Blink-<version>-arm64.dmg` (Apple Silicon). If an `-amd64.dmg` asset is published, it is the Intel Mac build.
- Windows: `Blink-<version>-windows-amd64-setup.exe` (x64) or `Blink-<version>-windows-arm64-setup.exe` (ARM64).

First launch notes:

- macOS builds are ad-hoc signed and not notarized with an Apple Developer ID. On first launch, right-click Blink in Finder, choose Open, and confirm. Normal double-click works afterward.
- Windows installers are not Authenticode signed. SmartScreen may show a warning; choose More info, then Run anyway.

### System requirements

- macOS 12 Monterey or later. Published DMGs target Apple Silicon; Intel Macs need the amd64 build if provided.
- Windows 10 or Windows 11, on x64 or ARM64.
- The Windows installer includes the WebView2 runtime bootstrapper.

### Build from source

Prerequisites: Go 1.27, Node.js 22, pnpm 12, and the [Wails v3 CLI](https://v3.wails.io). Frontend dependencies use pnpm only; the lockfile is `frontend/pnpm-lock.yaml`.

```bash
# Clone
git clone https://github.com/wrm244/Blink.git
cd Blink

# Install frontend dependencies
cd frontend && pnpm install && cd ..

# Development mode (Go + Vite hot reload, Vite port 9245)
wails3 dev -config ./build/config.yml

# Production build
wails3 build

# Packaging
wails3 task package             # macOS .app / Windows installer
wails3 task darwin:dmg          # macOS DMG
wails3 task windows:package ARCH=amd64
```

### Tests and checks

```bash
# Go unit tests (always run with -race; the state machine is concurrent)
go test -race ./internal/...

# Frontend type check and production build
cd frontend
pnpm exec vue-tsc --noEmit
pnpm run build

# Playwright end-to-end, accessibility, and visual regression tests
pnpm exec playwright install chromium
pnpm run test:e2e
```

## Keyboard shortcuts

| Action | macOS | Windows |
| --- | --- | --- |
| Start a break now | `Cmd+Shift+B` | `Ctrl+Shift+B` |
| Skip the current break | `Cmd+Shift+S` | `Ctrl+Shift+S` |
| Postpone the break | `Cmd+Shift+P` | `Ctrl+Shift+P` |
| Open settings | `Cmd+Shift+,` | `Ctrl+Shift+,` |

Shortcuts can be rebound in Settings or cleared to disable them. Conflicting bindings are flagged before saving.

## Data and privacy

- Settings: `~/Library/Application Support/Blink/settings.json` on macOS, `%AppData%\Blink\settings.json` on Windows.
- Statistics: `stats.json` in the same directory, written in batches in the background and flushed on exit.
- Everything stays on your machine. There is no account system, analytics, or remote sync.
- The break screen can show a daily quote and wallpaper; if those requests fail, Blink falls back to its local gradient background.

## Tech stack

| Layer | Technology |
| --- | --- |
| Desktop framework | Wails v3 |
| Backend | Go, with CGo for macOS platform APIs |
| Frontend | Vue 3, TypeScript, Vite |
| Styling | Tailwind CSS v4 with the monochrome Slate design system |
| Internationalization | vue-i18n (zh-CN / en) |
| Testing | Go testing (`-race`), Playwright, axe-core, visual regression snapshots |
| Documentation site | Static HTML / CSS / JavaScript deployed to GitHub Pages |

## Architecture overview

```text
.
├── main.go                     # Entry point: embedded frontend assets, engine/managers/tray/service wiring
├── internal/
│   ├── atomicfile/             # Atomic file writes
│   ├── breakengine/            # State machine, window reconciler loop, break controls, idle and sleep handling
│   ├── config/                 # Settings struct, defaults backfill, JSON persistence
│   ├── nav/                    # One-shot mailbox for the settings tab to open
│   ├── platform/               # Idle time, audio activity detection, system sounds, Dock activation, login item, language
│   ├── prefs/                  # Settings window lifecycle and close-confirm state machine
│   ├── service/                # BreakService: the Wails Service exposed to the frontend
│   ├── shortcuts/              # Global shortcut registration with serialized rebinding
│   ├── stats/                  # Daily statistics store with batched flushes
│   └── tray/                   # Tray menu, countdown title, platform-specific implementations
├── frontend/
│   ├── src/views/              # Settings / BreakOverlay / PreBreakNotice
│   ├── src/components/         # Glass-panel primitives and settings tabs
│   ├── src/composables/        # Settings persistence, theme, timing config, break-screen logic
│   ├── src/locales/            # Chinese and English language packs
│   ├── bindings/               # Wails-generated TypeScript bindings (do not edit by hand)
│   └── e2e/                    # Mock Wails runtime, E2E, axe, and visual regression tests
├── site/                       # GitHub Pages project site
└── docs/images/                # App screenshots used by the READMEs
```

The concurrency rules and design constraints are documented in [AGENTS.md](./AGENTS.md). In short: window APIs are only called from dedicated goroutines to avoid blocking the main thread; the state machine publishes desired window state through a capacity-1 channel; the engine mutex is never held while calling Wails window APIs.

## Contributing

Issues and pull requests are welcome. Read [AGENTS.md](./AGENTS.md) first, and keep the following green:

- Go tests: `go test -race ./internal/...`
- Frontend types and bundle: `pnpm exec vue-tsc --noEmit`, `pnpm run build`
- For interaction or UI changes, run `pnpm run test:e2e`; update visual baselines only when the UI change is intentional

## Roadmap

- [x] macOS and Windows desktop builds
- [x] Multi-monitor full-screen break overlay
- [x] Meeting and media playback auto-pause (macOS)
- [x] Statistics panel, calendar heatmap, and daily focus goal
- [x] Windows tray, installer, launch at login, and close-window options
- [x] Playwright E2E, axe accessibility checks, and visual regression snapshots
- [ ] Apple Developer ID signing and notarization
- [ ] Windows Authenticode code signing
- [ ] Official Linux packaging and release

## License

[MIT](./LICENSE)

© 2026 Blink
