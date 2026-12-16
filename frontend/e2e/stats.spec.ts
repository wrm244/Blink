import { expect, test } from '@playwright/test'
import { createMock, emitWailsEvent, openApp } from './wails'
import { expectAccessible } from './axe'

function statsMock(overrides: Parameters<typeof createMock>[0] = {}) {
  return createMock({
    settings: { onboarded: true, language: 'zh-CN', theme: 'dark', dailyGoalMin: 120, ...overrides.settings },
    ...overrides,
    state: overrides.state,
  })
}

async function openStats(page: import('@playwright/test').Page, mock: ReturnType<typeof statsMock>) {
  await openApp(page, mock)
  await page.locator('#tab-stats').click()
  const calendar = page.getByRole('region', { name: '月历' })
  await expect(calendar).toHaveAttribute('aria-busy', 'false')
  return calendar
}

test.describe('统计页', () => {
  test('汇总、今日目标、日历语义与选中日详情', async ({ page }) => {
    const mock = statsMock()
    const calendar = await openStats(page, mock)

    const summary = page.getByRole('region', { name: '本月统计' })
    await expect(summary).toContainText('2026 · 9月')
    await expect(summary).toContainText('6时50分')
    await expect(summary).toContainText('12分25秒')
    const cells = summary.locator('.summary__cell')
    await expect(cells.nth(2)).toContainText('33')
    await expect(cells.nth(3)).toContainText('13')

    // 目标：4200 / 7200 => 58%。
    const goal = page.getByRole('progressbar', { name: '今日专注目标' })
    await expect(goal).toHaveAttribute('aria-valuenow', '58')
    await expect(goal).toHaveAttribute('aria-valuetext', '1时10分 / 2时0分')
    await expect(page.getByRole('region', { name: '今日专注目标' })).toContainText('距离目标还差 50分')

    // 日历：30 个真实日期按钮 + 纯装饰占位（不进入无障碍树/不可聚焦）。
    const dayButtons = calendar.locator('.cal__grid button.cal__cell')
    await expect(dayButtons).toHaveCount(30)
    const placeholders = calendar.locator('.cal__cell--empty')
    await expect(placeholders.first()).toHaveAttribute('aria-hidden', 'true')
    expect(await placeholders.count()).toBeGreaterThan(0)
    await expect(calendar.getByRole('button', { name: /2026年9月\d+日/ })).toHaveCount(30)

    const today = calendar.getByRole('button', { name: /2026年9月15日/ })
    await expect(today).toHaveAttribute('aria-label', '15 70m, 2026年9月15日, 今天, 专注总时长 1时10分, 休息总时长 1分20秒')
    await expect(today).toHaveAttribute('aria-current', 'date')
    await expect(today).toHaveAttribute('aria-pressed', 'true')

    const detail = page.getByRole('region', { name: '当日详情' })
    await expect(detail).toContainText('2026年9月15日')
    await expect(detail).toContainText('1时10分')
    await expect(detail).toContainText('1分20秒')
    await expect(detail).toContainText('3 次')

    // 选择有数据的过去日期，详情同步更新，无数据日期给出明确空态。
    const day3 = calendar.getByRole('button', { name: /2026年9月3日/ })
    await day3.click()
    await expect(day3).toHaveAttribute('aria-pressed', 'true')
    await expect(today).toHaveAttribute('aria-pressed', 'false')
    await expect(detail).toContainText('2026年9月3日')
    await expect(detail).toContainText('1时0分')
    await expect(detail).toContainText('1分40秒')
    await expect(detail).toContainText('4 次')
    await expect(detail).toContainText('1 次')

    const day6 = calendar.getByRole('button', { name: /2026年9月6日/ })
    await expect(day6).toHaveAttribute('aria-label', '2026年9月6日')
    await day6.click()
    await expect(detail).toContainText('当日无记录')

    await expectAccessible(page)
  })

  test('翻月/翻年/回到今天会拉取对应月份并在非当前月隐藏目标', async ({ page }) => {
    const mock = statsMock()
    const calendar = await openStats(page, mock)
    const detail = page.getByRole('region', { name: '当日详情' })

    await calendar.getByRole('button', { name: '上一月' }).click()
    await expect(calendar).toHaveAttribute('aria-busy', 'false')
    await expect(calendar.locator('.cal__title')).toHaveText('8月')
    expect(mock.callsOf('GetMonthlyStats').at(-1)?.args).toEqual([2026, 8])
    await expect(detail).toContainText('选择一个日期查看详情')
    await expect(page.getByRole('region', { name: '今日专注目标' })).toHaveCount(0)

    await calendar.getByRole('button', { name: /2026年8月5日/ }).click()
    await expect(detail).toContainText('2026年8月5日')
    await expect(detail).toContainText('30分')

    await calendar.getByRole('button', { name: '上一年' }).click()
    await expect(calendar.locator('.cal__year')).toHaveText('2025')
    await expect(calendar.locator('.cal__title')).toHaveText('8月')
    expect(mock.callsOf('GetMonthlyStats').at(-1)?.args).toEqual([2025, 8])

    await calendar.getByRole('button', { name: '下一年' }).click()
    await expect(calendar.locator('.cal__year')).toHaveText('2026')
    await calendar.getByRole('button', { name: '下一月' }).click()
    await expect(calendar.locator('.cal__title')).toHaveText('9月')
    await expect(calendar).toHaveAttribute('aria-busy', 'false')

    await calendar.getByRole('button', { name: '上一月' }).click()
    await expect(calendar.locator('.cal__title')).toHaveText('8月')
    await calendar.getByRole('button', { name: '今天' }).click()
    await expect(calendar.locator('.cal__title')).toHaveText('9月')
    await expect(calendar.locator('.cal__year')).toHaveText('2026')
    const today = calendar.getByRole('button', { name: /2026年9月15日/ })
    await expect(today).toHaveAttribute('aria-pressed', 'true')
    await expect(page.getByRole('region', { name: '今日专注目标' })).toBeVisible()
    expect(mock.callsOf('GetMonthlyStats').at(-1)?.args).toEqual([2026, 9])
  })

  test('加载中显示状态与 aria-busy，完成后消失', async ({ page }) => {
    const mock = statsMock()
    mock.delayNext('GetMonthlyStats', 900)
    await openApp(page, mock)
    await page.locator('#tab-stats').click()

    const calendar = page.getByRole('region', { name: '月历' })
    await expect(calendar).toHaveAttribute('aria-busy', 'true')
    await expect(calendar.getByRole('status')).toContainText('加载中…')
    await expect(calendar).toHaveAttribute('aria-busy', 'false', { timeout: 5_000 })
    await expect(calendar.getByRole('status')).toHaveCount(0)
    await expect(calendar.getByRole('button', { name: /2026年9月15日/ })).toBeVisible()
  })

  test('加载失败显示 alert 与重试按钮，重试成功后恢复数据', async ({ page }) => {
    const mock = statsMock()
    mock.failNext('GetMonthlyStats')
    await openApp(page, mock)
    await page.locator('#tab-stats').click()

    const calendar = page.getByRole('region', { name: '月历' })
    const alert = calendar.getByRole('alert')
    await expect(alert).toContainText('统计数据加载失败，请重试。')
    await expect(calendar).toHaveAttribute('aria-busy', 'false')

    await alert.getByRole('button', { name: '重试' }).click()
    await expect(alert).toHaveCount(0)
    await expect(calendar).toHaveAttribute('aria-busy', 'false')
    await expect(calendar.getByRole('button', { name: /2026年9月15日/ })).toBeVisible()
    await expect(page.getByRole('region', { name: '当日详情' })).toContainText('1时10分')
    expect(mock.callsOf('GetMonthlyStats')).toHaveLength(2)
  })

  test('达成每日目标时显示完成态', async ({ page }) => {
    const mock = statsMock({ settings: { dailyGoalMin: 60 } })
    await openStats(page, mock)

    const goalRegion = page.getByRole('region', { name: '今日专注目标' })
    const goal = page.getByRole('progressbar', { name: '今日专注目标' })
    await expect(goal).toHaveAttribute('aria-valuenow', '100')
    await expect(goal).toHaveAttribute('aria-valuetext', '1时10分 / 1时0分')
    await expect(goalRegion).toContainText('目标已达成，起来走两步')
    await expect(goalRegion).toHaveClass(/goal--done/)
  })

  test('休息结束的 tick 才刷新数据，普通 tick 不重复请求', async ({ page }) => {
    const mock = statsMock()
    await openStats(page, mock)
    const base = mock.callsOf('GetMonthlyStats').length

    const state = (phase: string) => ({
      phase,
      remainingSec: 100,
      totalSec: 1200,
      breaksUntilLong: 2,
      shortBreakCount: 1,
      idle: false,
      paused: false,
      autoPaused: false,
      meeting: false,
      mediaPlaying: false,
    })

    await emitWailsEvent(page, 'blink:tick', state('focusing'))
    await emitWailsEvent(page, 'blink:tick', state('focusing'))
    await emitWailsEvent(page, 'blink:tick', state('shortbreak'))
    await page.waitForTimeout(150)
    expect(mock.callsOf('GetMonthlyStats')).toHaveLength(base)

    await emitWailsEvent(page, 'blink:tick', state('focusing'))
    await expect.poll(() => mock.callsOf('GetMonthlyStats').length).toBe(base + 1)
  })
})
