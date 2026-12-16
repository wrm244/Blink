# AGENTS.md

Operating guide for AI coding agents (and Claude Code, via the `CLAUDE.md` import) in this repository. This is the single source of truth for architecture and rationale — read it before large changes.

## Project

Blink (PocketMind) is a macOS menu-bar app enforcing the 20-20-20 eye-strain rule: every 20 minutes of screen time, look 20 feet away for 20 seconds. It runs as a menu-bar accessory (no Dock icon, Windows tray supported) with a state machine cycling through focus → pre-break warning → short/long break → repeat. Built on **Wails v3**: Go backend + Vue 3 frontend in a WebView.

## Build / Run

```bash
cd frontend && pnpm install             # frontend dependencies (pnpm only, lockfile: frontend/pnpm-lock.yaml)
wails3 dev -config ./build/config.yml   # dev mode with hot-reload (Go + Vite, port 9245)
wails3 build                            # production binary → bin/blink
wails3 task package                     # .app bundle (ad-hoc signed)
wails3 task darwin:dmg                  # distributable DMG
wails3 task test                        # Go tests with -race (Taskfile)
```

- Node package manager is **pnpm** — do not switch away from pnpm or rewrite `pnpm-lock.yaml` without approval.
- The project-level `Taskfile.yml` delegates to per-platform Taskfiles under `build/`.
- Vite dev server port: `9245` (set via `WAILS_VITE_PORT` env).
- Go unit tests live under `internal/` (engine, stats, config, prefs, tray, service, nav): run `go test ./internal/...` (the `test` Taskfile task adds `-race`). CI must run the Go suite with `-race` — concurrent-engine bugs are only caught there. Don't claim coverage is exhaustive, but the Go suite must stay green.
- Frontend validation: `cd frontend && pnpm exec vue-tsc --noEmit` for types, `pnpm run build` for the production bundle, and `pnpm run test:e2e` for the Playwright suite (E2E flows, axe accessibility checks, visual regression). CI installs Playwright Chromium and runs the suite; update visual baselines explicitly with `pnpm run test:e2e:update` only when a UI change is intentional.

## Architecture

### Go backend (root `main.go` + `internal/`)

`main.go` is a thin composition root plus embedded assets (`frontend/dist`, Windows tray icon). It loads `config.Settings`, creates `breakengine.Engine` and the batched `stats.Store`, builds the Wails app, wires the internal managers together, registers the `service.BreakService` (via `app.RegisterService(application.NewService(...))` before `app.Run()` — the `application.NewService` call stays in root so Wails' bindings generator can discover the service statically), builds the tray, registers shortcuts, starts the event-driven tray status listener, and on exit flushes stats.

**`internal/service/`** — `BreakService` is a thin Wails Service facade over the engine and manager interfaces (`Prefs`, `Shortcuts`, `Menu`). The frontend calls it via auto-generated TypeScript bindings (`frontend/bindings/blink/internal/service/` — the bindings path mirrors the Go import path, so moving the service moves the generated package). Key flow: `SaveSettings` normalizes and persists to disk, applies to the engine; shortcut rebind, tray locale and `SetLaunchAtLogin` are side effects with potential main-thread blocking, so they run in the background. Rapid consecutive saves are serialized through a generic latest-wins queue (`queue.go`): at most one worker runs, intermediate pending tasks collapse to the newest settings snapshot, and older saves can never overwrite newer shortcuts/tray/login state out of order. `CompleteOnboarding` uses the same queue but does not re-apply the login item.

**`internal/prefs/`** — settings-window lifecycle (`Manager.Show`, `ShowWindow`, `ShowStats`, `Hide`, `Quit`) and the cross-platform close-confirm state machine (`close_flow.go`); `close_windows.go` installs the `RegisterHook` that cancels `WindowClosing` and asks the frontend (`blink:close-request`) whether to hide or quit, while `close_other.go` is a no-op. `foreground()` bundles Show/Focus, Dock visibility, activation policy and ForceForeground so first-launch and existing-window paths share one safe sequence. `ShowStats()` always records the pending `stats` tab (so cold-start shows it) and additionally emits `blink:nav` when the window already exists; the frontend consumes pending nav on `blink:nav` to avoid stale navigation on the next open. `internal/nav/` holds the tiny mutex-guarded “next tab to open” mailbox consumed atomically by `GetPendingNav`.

**`internal/tray/`** — builds the status item/dropdown menu (`Build`), tracks the Go-side menu locale with an atomic value (`SetLanguage`), renders countdown labels/tooltips from `blink:tick` (`InitStatus`, event-driven, skipping identical text), and applies platform specifics in `platform_windows.go` / `platform_other.go` (Windows takes the `.ico` bytes embedded by root `main.go`). Status label/tooltip deduplication is scoped to the `Manager` (`statusMu`, `lastLabel`, `lastTooltip`) and reset by `Build`; `SetLanguage` re-renders the cached status immediately so switching language updates the tray without waiting for a tick.

**`internal/shortcuts/`** — `Manager.RegisterAll(settings)` serializes `UnregisterAll` + rebind with a mutex; safe from any goroutine (before `app.Run()` bindings are deferred; after, they marshal to the main thread). The preferences-shortcut callback invokes its injected `showPreferences` inside a goroutine.

**`breakengine.Engine`** (`internal/breakengine/`) is the core state machine. Phases:
```
PhaseFocusing → PhasePreBreak (heads-up) → PhaseShortBreak / PhaseLongBreak → PhaseFocusing...
PhaseInactive (outside enabled work-schedule ranges)
```
- `loop()` ticks every second, advances the phase when timers expire, and emits `blink:tick` events (a `State` struct) to the frontend. `Start()` increments a `generation` token; `loop`/`idleLoop` carry it and `activeLocked(gen)` rejects stale loops after `Stop`→`Start`, including ticks that were already in flight.
- `idleLoop()` polls `platform.IdleSeconds()` (CGo → CGEventSource) every 5s. When idle exceeds the threshold, the phase becomes `PhaseIdle` (focus timer held at full); activity resets to `PhaseFocusing`.
- Meeting/media detection runs **inside the same 1s tick** (`tickOnce`), not in a separate loop: `probeNeeded()` (short lock) skips the probe entirely during breaks/idle/inactive or when both toggles are off; otherwise `probeExternal()` does the ~2ms CGo audio pass **outside the engine mutex** and only the result is applied under the lock. When a meeting (mic input) or media playback (audio output) is detected, the countdown is frozen with `autoPaused` (edge-triggered, so a manual Resume is not immediately re-paused); the timer resumes automatically once the condition clears. Auto-pause skips breaks/idle phases, hides the notice/overlay while active, and re-shows the notice if the pre-break phase resumes. `Start()`/`startFocus()` reset the detection flags so a restart during an active meeting/media re-triggers the pause.
- **Work-schedule automation** (`applySchedule` inside `tick`): when `ScheduleEnabled` and `ScheduleRanges` match no range, focusing transitions to `PhaseInactive` (timer cleared); the first match starts a fresh focus cycle. Schedule checks also run while paused and idle. In `tick`, sleep-gap detection runs **before** `applySchedule` so a sleep that spans an off-hours boundary settles only pre-sleep focus seconds instead of counting sleep hours as focus stats.
- System sleep is detected by a >5s gap between ticks; the focus period resets rather than firing a stale break, and the sleep gap is excluded from focus stats (`detectSleepGap` shifts `phaseStart`). Cancelling a pre-break notice via Skip/Postpone does not count/record a break or play the break-end sound (it never was a break); `endBreak` restricts break accounting and sound to `IsBreak()` phases.
- **Window ops are funneled through a dedicated goroutine** (`windowLoop`). The state machine never issues imperative commands: it publishes a *desired window state* (`winWants{overlays, notice}`) through `winCh` (capacity 1, latest wins, never blocks). Desired state is idempotent, so a dropped/coalesced update is harmless — whereas a dropped `hide` would leave a screen-saver-level overlay covering the screen forever. `windowLoop` reconciles to it (`reconcileWindows`, skipping identical repeats) and applies the last pending desire before exiting on `stopCh`. The engine mutex is never held while calling Wails window APIs (which marshal to the main thread internally — holding the mutex across that would deadlock against binding calls).

**`config.Settings`** (`internal/config/settings.go`) is the single settings struct, persisted as JSON to `~/Library/Application Support/Blink/settings.json`. `Load()` fills missing fields with defaults so old files survive new-field additions. `Save()` creates the directory if needed. `withDefaults()` also clamps out-of-range values; `Normalize()` is the exported idempotent entry point used by save paths. `Settings.Clone()` deep-copies the `ScheduleRanges` slice so engine/service snapshots cannot alias the caller's slice.

**Work schedule (`internal/config/schedule.go`)** — `ScheduleRanges []ScheduleRange` holds multiple daily `"HH:MM"` ranges. Each range is left-closed/right-open `[Start, End)`: `Start < End` is same-day, `Start > End` wraps past midnight, `Start == End` is empty (never matches). Invalid/missing ranges fall back to the default `09:00–18:00`; an invalid individual start/end independently falls back to `09:00`/`18:00`. `InSchedule` scans ranges directly without allocating; `parseClock` has a zero-allocation fast path for exact 5-char `HH:MM` and a trimmed fallback for loose forms like `" 9 : 5 "`. Legacy `scheduleStart`/`scheduleEnd` JSON is migrated only when the raw `scheduleRanges` key is absent.

`DailyGoalMin` is the one field the state machine never reads: it only feeds the stats tab's progress ring (0 = no goal, and `withDefaults()` must not "fix" it to a default the way it does for zero durations — see `TestDailyGoalZeroSurvivesDefaults`).

`stats.Store` (`internal/stats/`) batches dirty-day writes (background flush every 30s, forced flush on exit) and guards `AddFocus`/`AddBreak` vs `Close` with `lifecycleMu` so late engine updates after shutdown are dropped safely.

**`internal/platform/`** uses CGo and build constraints (`//go:build darwin`) for these macOS-specific operations:
- `IdleSeconds()` — HID idle time via `CGEventSourceSecondsSinceLastEventType`.
- `AudioActivity()` — one pass over the audio process list (own PID excluded) returning whether any process has an active input (mic) or output stream, via `kAudioHardwarePropertyProcessObjectList` + `kAudioProcessPropertyIsRunningInput/Output`. Used for meeting/media auto-pause.
- `PlaySound()` — plays named system sounds via `NSSound`.
- `SetDockVisible()` / `Activate()` — toggles `NSApp.activationPolicy` between Regular (Dock shown, settings open) and Accessory (menu-bar-only).

Non-darwin stubs (`*_other.go`) degrade gracefully: `IdleSeconds` returns 0, `PlaySound` is a no-op, `AudioActivity` returns false, false.

### Main-thread deadlock discipline (important)

Wails window APIs (`Show`, `Hide`, `Focus`, `NewWithOptions`) internally call `InvokeSync`, which dispatches to the main thread and blocks. If called **from** the main thread (e.g., a tray click handler or a Wails binding call), this deadlocks. The codebase consistently handles this:
- Tray click handlers, menu callbacks, and window event listeners dispatch work to a **goroutine** before touching windows.
- `prefs.Manager.Show` creates the window hidden on first open (via `NewWithOptions`), with the frontend revealing it through `ShowWindow` after data is ready; the existing-window path calls `foreground()` (`Show`/`Focus`/Dock/activate) only from goroutine callers.
- The break engine's `windowLoop` goroutine is the sole owner of overlay/notice window lifecycle — the state machine only publishes the desired window state through `winCh`.
- The engine mutex must never be held while calling Wails window APIs.

### Frontend (`frontend/src/`)

A Vue 3 SPA that uses **hash-based view switching** — the Go side opens windows at different URLs (`/#settings`, `/#break`, `/#notice`), and `App.vue` resolves `window.location.hash` synchronously during setup (before mount) so overlay/notice windows never briefly mount `Settings.vue` and trigger its settings load/`ShowWindow` side effects.

| Hash | Component | Purpose |
|------|-----------|---------|
| (default) | `Settings.vue` | Full settings panel (time presets, sliders, shortcuts, about) |
| `#break` | `BreakOverlay.vue` | Full-screen dark overlay with countdown during breaks |
| `#notice` | `PreBreakNotice.vue` | Glassmorphism heads-up card before a break starts |

**State flow:** The Go engine emits `blink:tick` events → Wails runtime delivers them to the frontend → components read `state.phase` to decide visibility and `state.remainingSec` / `state.totalSec` for the countdown. User actions (skip, postpone, start break) call back to Go through Wails bindings generated from `BreakService` (import path `@bindings/blink/internal/service`).

**Styling:** Tailwind CSS v4 with a custom "Slate" palette (monochrome, no gradients). The theme system (`theme.ts`) toggles a `dark` class on `<html>` and follows OS preference changes in real time when set to "system". Theme and locale are cached in `localStorage` (keys `pm:theme`, `pm:locale`) for early application before the full settings load.

**i18n:** `vue-i18n` with `zh-CN` and `en` locales. System locale detection runs once at startup; saved preference overrides it. The tray menu has separate Go-side locale strings.

**Component library:** A set of glassmorphism-styled primitives: `GlassPanel`, `GButton`, `GSlider`, `GToggle`, `GSegmented`, `GTimeField`.

**Bindings:** `frontend/bindings/` is **generated** by Wails — do not hand-edit; regenerate after Go service changes. The service binding path mirrors the Go import path.

**Frontend tests (`frontend/e2e/`):** Playwright tests run the Vite SPA in Chromium with a mocked Wails runtime (`e2e/wails.ts` intercepts `POST /wails/runtime`, maps generated binding method IDs to in-memory state, and dispatches `blink:tick` / `blink:nav` / `blink:close-request` events in-page). `platform.ts` reads `window._wails.environment.OS` at module load, so the mock sets it before `goto` to test both macOS and Windows flows. Specs cover onboarding (`onboarding.spec.ts`), stats/calendar/day details (`stats.spec.ts`), tray-driven navigation, pending nav, save/discard states, engine hero actions and the Windows close dialog (`tray-close.spec.ts`), plus screenshot baselines in `e2e/__screenshots__/` (`visual.spec.ts`). `e2e/axe.ts` runs axe-core (WCAG 2.0/2.1/2.2 A/AA) against each major screen and dialog. `playwright.config.ts` starts Vite on port 9246 with a fixed viewport, locale, dark color scheme and reduced motion; screenshots are keyed by project+platform (baselines are macOS Chromium). Do not hand-edit generated reports under `test-results/` or `playwright-report/` (gitignored).

## Key patterns

- **Settings save flow:** Frontend calls `BreakService.SaveSettings(settings)` → Go normalizes & persists JSON → applies to engine → latest-wins background queue rebinds shortcuts, updates tray labels and login item.
- **Async view lifecycle:** `BreakOverlay`/`PreBreakNotice` register `blink:tick` listeners immediately, track a state version so an in-flight initial `GetState` cannot overwrite a newer tick, guard all timers/awaits with a disposed flag, and start the notice's local clock only after the first state seed. `useEngineState` uses the same disposed/stale-tick guards. Fire-and-forget binding calls catch and log rejections instead of leaving unhandled promises. `GTimeField` stepper buttons handle keyboard activation (`click` with `detail === 0`) as well as pointer press/hold.
- **Onboarding gate:** `settings.Onboarded` is `false` by default. `ServiceStartup` opens the settings window without starting the engine. `CompleteOnboarding()` sets `Onboarded = true`, saves, and calls `engine.Start()`.
- **Multi-monitor breaks:** `ensureOverlays()` creates one full-screen `WebviewWindow` per display (at `MacWindowLevelScreenSaver` to cover Dock and menu bar). Windows are reused when the display configuration hasn't changed; recreated on display connect/disconnect. When a break ends the overlays are **closed (destroyed), not hidden** — keeping the WKWebView alive would leave its WebKit renderer process resident in memory. The next break recreates them.
- **Pause vs Idle:** Pause is user-initiated, freezes the countdown in-place with `e.paused = true` (phase unchanged). Idle is auto-detected, sets phase to `PhaseIdle` and resets to a fresh focus period on resume.
- **`withDefaults()` / `Normalize()` pattern:** `config.Settings.withDefaults()` fills zero-value fields from `Default()` and clamps values to UI ranges so adding new fields to the struct doesn't break existing saved files.

## Concurrency discipline (critical)

- **Never call Wails window APIs (`Show`, `Hide`, `Focus`, `NewWithOptions`) from the main thread** — they block on `InvokeSync` and deadlock. Dispatch to a goroutine first.
- The engine mutex must never be held while calling Wails window APIs.
- The state machine only publishes the desired window state to `windowLoop` via the capacity-1 `winCh` (latest wins); overlay windows are closed (destroyed), not hidden, when breaks end.
- `shortcuts.Manager.RegisterAll` rebinding is serialized by a mutex; safe from any goroutine.
- Settings side effects (shortcuts/tray/locale/login item) go through `service`'s latest-wins serial queue; never spawn independent goroutines per save that can finish out of order.
- Engine background loops are bound to a `Start()` generation token; keep the generation check before probing and under the lock when applying tick results.
- Tray lock order is engine mutex → `statusMu`; never call engine methods while holding `statusMu`.

## Risk controls

- Settings persist to `~/Library/Application Support/Blink/settings.json`; running the app writes real user state — never run against a fake config without noting it.
- Break overlays are full-screen at `MacWindowLevelScreenSaver` (cover Dock and menu bar).
- No commits that switch the package manager away from pnpm or rewrite `pnpm-lock.yaml` without approval.

## Traps

- `config.Settings.withDefaults()` fills zero-value fields so old saved files survive new-field additions — always use it (via `config.Normalize` on save paths) when adding settings.
- System sleep detection: a >5s gap between ticks resets the focus period instead of firing a stale break.
- `DailyGoalMin = 0` is valid ("no goal") and must not be defaulted.
- Wails bindings generator discovers services statically from `application.NewService(...)` in root — keep that call visible in `main.go`.
- Work-schedule ranges are `[Start, End)`; overnight is `Start > End`, `Start == End` is empty. Invalid ranges fall back to `09:00–18:00`, and invalid individual ends fall back independently. Legacy `scheduleStart`/`scheduleEnd` migration only applies when the raw `scheduleRanges` key is absent.
- In `Engine.tick`, sleep-gap detection must run before `applySchedule`, otherwise sleep spanning an off-hours boundary is recorded as focus time.
- `endBreak` for `PhasePreBreak` is a cancellation, not a completed break: no break stats, short-break count, or break-end sound.
- `nav` operations and `Settings.Clone` exist to avoid data races/aliasing: don't reintroduce read-then-clear atomics on pending nav or share the `ScheduleRanges` slice across snapshots.
