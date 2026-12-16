import { expect, test } from '@playwright/test'
import { createMock, emitWailsEvent, openApp } from './wails'
import { expectAccessible } from './axe'

function onboardingMock() {
  return createMock({ settings: { onboarded: false, language: 'zh-CN', theme: 'dark' }, state: { phase: '' as never } })
}

test.describe('首次引导流程', () => {
  test('语言与外观选择器支持点击和方向键，并立即生效', async ({ page }) => {
    const mock = onboardingMock()
    await openApp(page, mock)

    await expect(page.locator('.onboard__intro')).toContainText('20-20-20')
    const start = page.getByRole('button', { name: '开始专注' })
    await expect(start).toBeVisible()
    await expect(start).toBeEnabled()

    const groups = page.locator('.onboard [role="radiogroup"]')
    const langGroup = groups.nth(0)
    const themeGroup = groups.nth(1)

    // 语言：点击切换到英文，文案和 <html lang> 同步更新。
    await langGroup.getByRole('radio', { name: 'EN' }).click()
    await expect(page.getByRole('button', { name: 'Start focusing' })).toBeVisible()
    await expect(page.locator('html')).toHaveAttribute('lang', 'en')
    await expect(langGroup.getByRole('radio', { name: 'EN' })).toHaveAttribute('aria-checked', 'true')
    await expect(langGroup.getByRole('radio', { name: '中' })).toHaveAttribute('aria-checked', 'false')
    expect(await page.evaluate(() => localStorage.getItem('pm:locale'))).toBe('en')

    // 语言：键盘方向键循环并移动焦点。
    await langGroup.getByRole('radio', { name: 'EN' }).focus()
    await page.keyboard.press('ArrowLeft')
    await expect(langGroup.getByRole('radio', { name: '中' })).toHaveAttribute('aria-checked', 'true')
    await expect(langGroup.getByRole('radio', { name: '中' })).toBeFocused()
    await expect(page.locator('html')).toHaveAttribute('lang', 'zh-Hans')
    await page.keyboard.press('ArrowRight')
    await expect(langGroup.getByRole('radio', { name: 'EN' })).toHaveAttribute('aria-checked', 'true')
    await expect(langGroup.getByRole('radio', { name: 'EN' })).toBeFocused()

    // 外观：当前为 dark，Home -> system（系统暗色仍为 dark），右箭头 -> light。
    const themeRadios = themeGroup.getByRole('radio')
    await expect(themeRadios).toHaveCount(3)
    await themeRadios.nth(2).focus()
    await page.keyboard.press('Home')
    await expect(themeRadios.nth(0)).toHaveAttribute('aria-checked', 'true')
    await expect(themeRadios.nth(0)).toBeFocused()
    await expect(page.locator('html')).toHaveClass(/dark/)
    await page.keyboard.press('ArrowRight')
    await expect(themeRadios.nth(1)).toHaveAttribute('aria-checked', 'true')
    await expect(themeRadios.nth(1)).toBeFocused()
    await expect(page.locator('html')).not.toHaveClass(/dark/)
    await expect.poll(() => page.evaluate(() => localStorage.getItem('pm:theme'))).toBe('light')

    // 键盘焦点在当前选中项上保持可循环。
    await page.keyboard.press('End')
    await expect(themeRadios.nth(2)).toHaveAttribute('aria-checked', 'true')
    await expect(page.locator('html')).toHaveClass(/dark/)

    await expectAccessible(page)
  })

  test('完成引导时显示忙碌态，并按顺序保存设置再启动引擎', async ({ page }) => {
    const mock = onboardingMock()
    mock.delayNext('CompleteOnboarding', 700)
    await openApp(page, mock)

    const start = page.getByRole('button', { name: '开始专注' })
    await start.click()

    const busy = page.getByRole('button', { name: '正在开始…' })
    await expect(busy).toBeVisible()
    await expect(busy).toBeDisabled()
    await expect(busy).toHaveAttribute('aria-busy', 'true')

    // 完成后切换到设置标签页。
    await expect(page.locator('#panel-timing')).toBeVisible({ timeout: 5_000 })
    await expect(page.locator('#tab-timing')).toHaveAttribute('aria-selected', 'true')
    await expect(page.locator('.onboard')).toHaveCount(0)

    const names = mock.calls.map((c) => c.name)
    const saveIdx = names.indexOf('SaveSettings')
    const completeIdx = names.indexOf('CompleteOnboarding')
    expect(saveIdx).toBeGreaterThan(-1)
    expect(completeIdx).toBeGreaterThan(saveIdx)
    expect(mock.callsOf('CompleteOnboarding')).toHaveLength(1)
    const payload = mock.callsOf('SaveSettings')[0].args[0] as Record<string, unknown>
    expect(payload.onboarded).toBe(true)
    expect(payload.language).toBe('zh-CN')
    expect(mock.settings.onboarded).toBe(true)
  })

  test('保存设置失败时保留引导界面并允许重试', async ({ page }) => {
    const mock = onboardingMock()
    mock.failNext('SaveSettings')
    await openApp(page, mock)

    await page.getByRole('button', { name: '开始专注' }).click()
    const alert = page.getByRole('alert')
    await expect(alert).toContainText('无法保存设置并开始专注，请重试。')
    await expect(page.locator('.onboard')).toBeVisible()
    await expect(page.locator('.panels-wrap')).toHaveCount(0)
    await expect(page.getByRole('button', { name: '开始专注' })).toBeEnabled()
    expect(mock.callsOf('CompleteOnboarding')).toHaveLength(0)
    expect(mock.settings.onboarded).toBe(false)

    await page.getByRole('button', { name: '开始专注' }).click()
    await expect(page.locator('#panel-timing')).toBeVisible()
    await expect(page.getByRole('alert')).toHaveCount(0)
    expect(mock.callsOf('SaveSettings')).toHaveLength(2)
    expect(mock.callsOf('CompleteOnboarding')).toHaveLength(1)
  })

  test('启动引擎失败时不提前切走引导界面，重试可成功', async ({ page }) => {
    const mock = onboardingMock()
    mock.failNext('CompleteOnboarding')
    await openApp(page, mock)

    await page.getByRole('button', { name: '开始专注' }).click()
    await expect(page.getByRole('alert')).toContainText('无法保存设置并开始专注，请重试。')
    await expect(page.locator('.onboard')).toBeVisible()
    await expect(page.locator('.panels-wrap')).toHaveCount(0)
    expect(mock.callsOf('SaveSettings')).toHaveLength(1)
    expect(mock.callsOf('CompleteOnboarding')).toHaveLength(1)

    await page.getByRole('button', { name: '开始专注' }).click()
    await expect(page.locator('#panel-timing')).toBeVisible()
    await expect(page.getByRole('alert')).toHaveCount(0)
    expect(mock.callsOf('CompleteOnboarding')).toHaveLength(2)
  })

  test('设置读取失败时展示错误，重试成功后恢复引导', async ({ page }) => {
    const mock = onboardingMock()
    mock.failAlways('GetSettings')
    await openApp(page, mock)

    const alert = page.getByRole('alert')
    await expect(alert).toContainText('读取设置失败，请重试')
    await expect(page.getByRole('button', { name: '开始专注' })).toBeDisabled()
    expect(mock.callsOf('GetSettings').length).toBeGreaterThanOrEqual(2)

    mock.clearFailure('GetSettings')
    await alert.getByRole('button', { name: '重试' }).click()

    await expect(page.getByRole('alert')).toHaveCount(0)
    await expect(page.getByRole('button', { name: '开始专注' })).toBeEnabled()
    expect(mock.callsOf('GetSettings').length).toBeGreaterThanOrEqual(3)
    await expect(page.locator('.onboard')).toBeVisible()
  })

  test('引导期间收到 tick 也不会破坏界面', async ({ page }) => {
    const mock = onboardingMock()
    await openApp(page, mock)
    await emitWailsEvent(page, 'blink:tick', {
      phase: 'focusing',
      remainingSec: 60,
      totalSec: 1200,
      breaksUntilLong: 4,
      shortBreakCount: 0,
      idle: false,
      paused: false,
      autoPaused: false,
      meeting: false,
      mediaPlaying: false,
    })
    await expect(page.locator('.onboard')).toBeVisible()
    await expect(page.getByRole('button', { name: '开始专注' })).toBeEnabled()
    expect(mock.calls.some((c) => c.name === 'StartEngine')).toBe(false)
  })
})
