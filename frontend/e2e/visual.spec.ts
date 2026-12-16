import { expect, test } from '@playwright/test'
import { createMock, emitWailsEvent, openApp } from './wails'

test.describe('视觉回归基线', () => {
  test('首次引导 · 暗色中文', async ({ page }) => {
    const mock = createMock({
      settings: { onboarded: false, language: 'zh-CN', theme: 'dark' },
      state: { phase: '' as never },
    })
    await openApp(page, mock)
    await expect(page.locator('html')).toHaveAttribute('lang', 'zh-Hans')
    await expect(page.locator('html')).toHaveClass(/dark/)
    await expect(page.getByRole('button', { name: '开始专注' })).toBeVisible()
    await expect(page).toHaveScreenshot('onboarding-dark-zh.png')
  })

  test('首次引导 · 亮色英文', async ({ page }) => {
    const mock = createMock({
      settings: { onboarded: false, language: 'en', theme: 'light' },
      state: { phase: '' as never },
    })
    await openApp(page, mock)
    await expect(page.locator('html')).toHaveAttribute('lang', 'en')
    await expect(page.locator('html')).not.toHaveClass(/dark/)
    await expect(page.getByRole('button', { name: 'Start focusing' })).toBeVisible()
    await expect(page).toHaveScreenshot('onboarding-light-en.png')
  })

  test('统计页 · 暗色中文（汇总/目标/日历）', async ({ page }) => {
    const mock = createMock({
      settings: { onboarded: true, language: 'zh-CN', theme: 'dark', dailyGoalMin: 120 },
    })
    await openApp(page, mock)
    await page.locator('#tab-stats').click()
    const calendar = page.getByRole('region', { name: '月历' })
    await expect(calendar).toHaveAttribute('aria-busy', 'false')
    await expect(calendar.getByRole('button', { name: /2026年9月15日/ })).toBeVisible()
    await page.locator('.panels').evaluate((el) => { el.scrollTop = 0 })
    await expect(page).toHaveScreenshot('stats-dark-zh.png')
    await calendar.locator('.cal__grid').scrollIntoViewIfNeeded()
    await expect(calendar).toHaveScreenshot('stats-calendar-dark-zh.png')
  })

  test('统计页 · 亮色英文（目标达成）', async ({ page }) => {
    const mock = createMock({
      settings: { onboarded: true, language: 'en', theme: 'light', dailyGoalMin: 60 },
    })
    await openApp(page, mock)
    await expect(page.locator('html')).toHaveAttribute('lang', 'en')
    await expect(page.locator('html')).not.toHaveClass(/dark/)
    await page.locator('#tab-stats').click()
    const calendar = page.getByRole('region', { name: 'Calendar' })
    await expect(calendar).toHaveAttribute('aria-busy', 'false')
    await expect(page.getByRole('progressbar', { name: "Today's focus goal" })).toHaveAttribute('aria-valuenow', '100')
    await page.locator('.panels').evaluate((el) => { el.scrollTop = 0 })
    await expect(page).toHaveScreenshot('stats-light-en.png')
  })

  test('Windows 关闭确认弹窗 · 亮色英文', async ({ page }) => {
    const mock = createMock({
      os: 'windows',
      settings: { onboarded: true, language: 'en', theme: 'light', closeAction: 'ask' },
    })
    await openApp(page, mock)
    await page.locator('#tab-options').click()
    await emitWailsEvent(page, 'blink:close-request')
    const dialog = page.getByRole('alertdialog', { name: 'Close Blink' })
    await expect(dialog).toBeVisible()
    await expect(dialog.locator('button', { hasText: 'Keep in background' })).toBeFocused()
    await expect(dialog).toHaveScreenshot('close-dialog-light-en.png')
  })
})
