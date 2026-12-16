import { expect, type Page } from '@playwright/test'
import type { Settings } from '../bindings/blink/internal/config/models'
import type { State } from '../bindings/blink/internal/breakengine/models'
import type { DayStats } from '../bindings/blink/internal/stats/models'

export type MethodName =
  | 'AckClose'
  | 'CompleteOnboarding'
  | 'GetDayStats'
  | 'GetMonthlyStats'
  | 'GetPendingNav'
  | 'GetSettings'
  | 'GetState'
  | 'OpenURL'
  | 'Pause'
  | 'PostponeBreak'
  | 'Reset'
  | 'ResolveClose'
  | 'Resume'
  | 'SaveSettings'
  | 'ShowWindow'
  | 'SkipBreak'
  | 'StartBreakNow'
  | 'StartEngine'
  | 'StopEngine'

// 这些 ID 来自 Wails 生成的 frontend/bindings/blink/internal/service/breakservice.ts。
export const METHOD_IDS: Record<MethodName, number> = {
  AckClose: 560308630,
  CompleteOnboarding: 1579862775,
  GetDayStats: 3315457846,
  GetMonthlyStats: 1755072815,
  GetPendingNav: 3873838623,
  GetSettings: 3987174434,
  GetState: 791469664,
  OpenURL: 356829602,
  Pause: 45524389,
  PostponeBreak: 1825771050,
  Reset: 2784609784,
  ResolveClose: 1727827297,
  Resume: 192686850,
  SaveSettings: 1564783325,
  ShowWindow: 754052408,
  SkipBreak: 4134423761,
  StartBreakNow: 2242835146,
  StartEngine: 3623714825,
  StopEngine: 3248269795,
}

const ID_TO_NAME = new Map<number, MethodName>(
  (Object.entries(METHOD_IDS) as [MethodName, number][]).map(([name, id]) => [id, name]),
)

export interface CallRecord {
  name: MethodName
  methodID: number
  args: unknown[]
}

export type StatsMap = Record<string, Record<number, DayStats>>

export function defaultSettings(overrides: Partial<Settings> = {}): Settings {
  return {
    focusDurationMin: 20,
    shortBreakDurationSec: 20,
    longBreakDurationMin: 5,
    longBreakInterval: 4,
    preBreakWarningSec: 10,
    idleThresholdMin: 5,
    dailyGoalMin: 0,
    enableLongBreaks: true,
    soundEnabled: true,
    pauseOnMeeting: true,
    pauseOnMedia: true,
    autoStart: true,
    scheduleEnabled: false,
    scheduleRanges: [{ start: '09:00', end: '18:00' }],
    launchAtLogin: false,
    onboarded: true,
    language: 'zh-CN',
    theme: 'dark',
    closeAction: 'ask',
    shortcutStartBreak: 'Cmd+Shift+B',
    shortcutSkipBreak: 'Cmd+Shift+S',
    shortcutPostponeBreak: 'Cmd+Shift+P',
    shortcutPreferences: 'Cmd+Shift+,',
    ...overrides,
  }
}

export function defaultState(overrides: Partial<State> = {}): State {
  return {
    phase: 'focusing',
    remainingSec: 845,
    totalSec: 1200,
    breaksUntilLong: 3,
    shortBreakCount: 2,
    idle: false,
    paused: false,
    autoPaused: false,
    meeting: false,
    mediaPlaying: false,
    ...overrides,
  } as State
}

function day(focusSec: number, breakSec: number, shortBreaks: number, longBreaks = 0): DayStats {
  return { focusSec, breakSec, shortBreaks, longBreaks }
}

// 固定测试日历：今天为 2026-09-15。9/15 专注 4200 秒（70 分钟）。
export function defaultStats(): StatsMap {
  return {
    '2026-9': {
      1: day(900, 40, 2),
      2: day(1800, 60, 3),
      3: day(3600, 100, 4, 1),
      4: day(300, 20, 1),
      7: day(1500, 45, 2),
      8: day(2400, 70, 3),
      9: day(1200, 35, 2),
      10: day(400, 25, 1),
      11: day(4000, 120, 4, 1),
      12: day(1500, 55, 2),
      13: day(800, 30, 1),
      14: day(2000, 65, 3),
      15: day(4200, 80, 3),
    },
    '2026-8': {
      5: day(1800, 60, 3),
      12: day(600, 30, 1),
    },
    '2026-10': {
      1: day(600, 20, 1),
    },
  }
}

export interface MockOptions {
  os?: 'darwin' | 'windows' | 'linux'
  settings?: Partial<Settings>
  state?: Partial<State>
  stats?: StatsMap
  pendingNav?: string
  localStorage?: Record<string, string>
}

/**
 * Wails 绑定的浏览器端内存实现：通过 page.route 拦截 /wails/runtime 的 Call 请求，
 * 并暴露调用日志与故障/延迟注入，供 E2E 测试构造确定性场景。
 */
export class WailsMock {
  settings: Settings
  state: State
  stats: StatsMap
  pendingNav: string
  readonly calls: CallRecord[] = []
  private failureQueue = new Map<MethodName, string[]>()
  private persistentFailures = new Set<MethodName>()
  private delayQueue = new Map<MethodName, number[]>()
  private options: MockOptions

  constructor(options: MockOptions = {}) {
    this.options = options
    this.settings = defaultSettings(options.settings)
    this.state = defaultState(options.state)
    this.stats = options.stats ?? defaultStats()
    this.pendingNav = options.pendingNav ?? ''
  }

  failNext(name: MethodName, times = 1, message = `${name} failed`): void {
    const q = this.failureQueue.get(name) ?? []
    for (let i = 0; i < times; i++) q.push(message)
    this.failureQueue.set(name, q)
  }

  failAlways(name: MethodName, message = `${name} failed`): void {
    this.persistentFailures.add(name)
    this.messages.set(name, message)
  }

  clearFailure(name: MethodName): void {
    this.persistentFailures.delete(name)
    this.failureQueue.delete(name)
  }

  private messages = new Map<MethodName, string>()

  delayNext(name: MethodName, ms: number): void {
    const q = this.delayQueue.get(name) ?? []
    q.push(ms)
    this.delayQueue.set(name, q)
  }

  callsOf(name: MethodName): CallRecord[] {
    return this.calls.filter((c) => c.name === name)
  }

  hasCalled(name: MethodName): boolean {
    return this.calls.some((c) => c.name === name)
  }

  async install(page: Page): Promise<void> {
    const opts = this.options
    await page.addInitScript(
      ({ os, storage }) => {
        // 固定日期为本地时间 2026-09-15 10:30，并跟随真实时间流逝。
        const RealDate = Date
        const fixed = new RealDate(2026, 8, 15, 10, 30, 0).getTime()
        const started = RealDate.now()
        class MockDate extends RealDate {
          constructor(...args: unknown[]) {
            if (args.length === 0) super(fixed + (RealDate.now() - started))
            else super(...(args as ConstructorParameters<typeof Date>))
          }
          static now(): number {
            return fixed + (RealDate.now() - started)
          }
        }
        Object.defineProperty(window, 'Date', { value: MockDate, configurable: true })
        const w = window as unknown as { _wails?: Record<string, unknown> }
        w._wails = { ...(w._wails ?? {}), environment: { OS: os } }
        if (storage) {
          for (const [k, v] of Object.entries(storage)) localStorage.setItem(k, v)
        }
      },
      { os: opts.os ?? 'darwin', storage: opts.localStorage ?? null },
    )

    await page.route('**/wails/runtime', async (route) => {
      const request = route.request()
      if (request.method() !== 'POST') {
        await route.continue()
        return
      }
      let body: { object?: number; method?: number; args?: Record<string, unknown> }
      try {
        body = JSON.parse(request.postData() ?? '{}')
      } catch {
        await route.fulfill({ status: 400, body: 'bad request' })
        return
      }
      // 仅处理绑定调用（object=0, method=0）。事件总线只在本地派发。
      if (body.object !== 0 || body.method !== 0) {
        await route.fulfill({ status: 200, contentType: 'application/json', body: 'null' })
        return
      }
      const payload = body.args ?? {}
      const methodID = Number(payload.methodID)
      const name = ID_TO_NAME.get(methodID)
      const callArgs = Array.isArray(payload.args) ? (payload.args as unknown[]) : []

      const failQ = name ? this.failureQueue.get(name) : undefined
      const persistent = name ? this.persistentFailures.has(name) : false
      if (name) this.calls.push({ name, methodID, args: callArgs })

      if (name) {
        const delayQ = this.delayQueue.get(name)
        const delay = delayQ?.shift()
        if (delay) await new Promise((resolve) => setTimeout(resolve, delay))
      }

      if (name && (persistent || (failQ && failQ.length > 0))) {
        const message = persistent
          ? (this.messages.get(name) ?? `${name} failed`)
          : failQ!.shift()!
        await route.fulfill({
          status: 500,
          contentType: 'application/json',
          body: JSON.stringify({ kind: 'RuntimeError', message }),
        })
        return
      }

      let result: unknown = null
      if (name) {
        result = this.handle(name, callArgs)
      }
      await route.fulfill({
        status: 200,
        contentType: 'application/json',
        body: JSON.stringify(result),
      })
    })
  }

  private handle(name: MethodName, args: unknown[]): unknown {
    switch (name) {
      case 'AckClose':
      case 'ShowWindow':
      case 'SkipBreak':
      case 'PostponeBreak':
        return null
      case 'GetSettings':
        return { ...this.settings }
      case 'GetState':
        return { ...this.state }
      case 'SaveSettings': {
        const next = args[0] as Partial<Settings> | undefined
        if (next) this.settings = { ...this.settings, ...next }
        return null
      }
      case 'CompleteOnboarding':
        this.settings.onboarded = true
        if (!this.state.phase) {
          this.state = {
            ...this.state,
            phase: 'focusing',
            remainingSec: this.settings.focusDurationMin * 60,
            totalSec: this.settings.focusDurationMin * 60,
          }
        }
        return null
      case 'GetPendingNav': {
        const nav = this.pendingNav
        this.pendingNav = ''
        return nav
      }
      case 'GetMonthlyStats': {
        const [year, month] = args as [number, number]
        const monthMap = this.stats[`${year}-${month}`] ?? {}
        return monthMap
      }
      case 'GetDayStats': {
        const [year, month, d] = args as [number, number, number]
        return this.stats[`${year}-${month}`]?.[d] ?? day(0, 0, 0)
      }
      case 'OpenURL':
      case 'ResolveClose':
        if (name === 'ResolveClose') {
          const [action, remember] = args as [string, boolean]
          if (remember && action !== 'cancel') this.settings.closeAction = action
        }
        return null
      case 'Pause':
        this.state = { ...this.state, paused: true }
        return null
      case 'Resume':
        this.state = { ...this.state, paused: false }
        return null
      case 'Reset':
        this.state = { ...this.state, shortBreakCount: 0, breaksUntilLong: this.settings.longBreakInterval }
        return null
      case 'StartBreakNow':
        this.state = { ...this.state, phase: 'shortbreak', remainingSec: 20, totalSec: 20, paused: false }
        return null
      case 'StartEngine':
        this.state = { ...this.state, phase: 'focusing', paused: false }
        return null
      case 'StopEngine':
        this.state = { ...this.state, phase: '' }
        return null
    }
  }
}

export function createMock(options: MockOptions = {}): WailsMock {
  return new WailsMock(options)
}

/** 打开设置窗口并等待前端完成初始化（ShowWindow 已调用、字体加载完成）。 */
export async function openApp(page: Page, mock: WailsMock, options: { hash?: string; waitShow?: boolean } = {}): Promise<void> {
  await mock.install(page)
  await page.goto(`/${options.hash ?? '#settings'}`)
  if (options.waitShow !== false) {
    await expect.poll(() => mock.hasCalled('ShowWindow'), { timeout: 10_000 }).toBe(true)
  }
  await page.evaluate(() => document.fonts.ready)
}

/** 通过 Wails 事件分发器触发前端事件（blink:tick / blink:nav / blink:close-request）。 */
export async function emitWailsEvent(page: Page, name: string, data: unknown = null): Promise<void> {
  await page.evaluate(
    ({ eventName, eventData }) => {
      const w = window as unknown as { _wails?: { dispatchWailsEvent?: (ev: { name: string; data: unknown }) => void } }
      w._wails?.dispatchWailsEvent?.({ name: eventName, data: eventData })
    },
    { eventName: name, eventData: data },
  )
}
