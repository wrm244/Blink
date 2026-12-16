import { expect, test } from '@playwright/test'
import { createMock, defaultState, emitWailsEvent, openApp } from './wails'
import { expectAccessible } from './axe'

test.describe('托盘导航、标签页与引擎状态交互', () => {
  test('首次打开读取待处理导航，blink:nav 仅接受已知标签页', async ({ page }) => {
    const mock = createMock({ pendingNav: 'stats' })
    await openApp(page, mock)

    await expect(page.locator('#tab-stats')).toHaveAttribute('aria-selected', 'true')
    await expect(page.locator('#panel-stats')).toBeVisible()
    expect(mock.callsOf('GetPendingNav')).toHaveLength(1)

    await emitWailsEvent(page, 'blink:nav', 'about')
    await expect(page.locator('#tab-about')).toHaveAttribute('aria-selected', 'true')
    await expect(page.locator('#panel-about')).toBeVisible()
    await expect(page.locator('#panel-stats')).toBeHidden()

    await emitWailsEvent(page, 'blink:nav', 'not-a-tab')
    await expect(page.locator('#tab-about')).toHaveAttribute('aria-selected', 'true')
    await expect(page.locator('#panel-about')).toBeVisible()
  })

  test('侧栏标签页支持方向键/Home/End 漫游，并可折叠为图标栏', async ({ page }) => {
    const mock = createMock()
    await openApp(page, mock)

    const timing = page.locator('#tab-timing')
    await timing.click()
    await expect(timing).toBeFocused()
    await page.keyboard.press('ArrowDown')
    await expect(page.locator('#tab-options')).toHaveAttribute('aria-selected', 'true')
    await expect(page.locator('#tab-options')).toBeFocused()
    await expect(page.locator('#panel-options')).toBeVisible()

    await page.keyboard.press('End')
    await expect(page.locator('#tab-about')).toHaveAttribute('aria-selected', 'true')
    await expect(page.locator('#tab-about')).toBeFocused()
    await expect(page.locator('#panel-about')).toBeVisible()

    await page.keyboard.press('Home')
    await expect(page.locator('#tab-timing')).toHaveAttribute('aria-selected', 'true')
    await expect(page.locator('#tab-timing')).toBeFocused()
    await page.keyboard.press('ArrowUp')
    await expect(page.locator('#tab-about')).toHaveAttribute('aria-selected', 'true')

    const collapse = page.getByRole('button', { name: '收起侧栏' })
    await expect(collapse).toHaveAttribute('aria-expanded', 'true')
    await collapse.click()
    const expand = page.getByRole('button', { name: '展开侧栏' })
    await expect(expand).toHaveAttribute('aria-expanded', 'false')
    await expect(page.locator('#drawer-nav')).toHaveClass(/nav--rail/)
    await expect(page.locator('#tab-stats')).toHaveAttribute('aria-label', '统计')
    await page.locator('#tab-stats').click()
    await expect(page.locator('#panel-stats')).toBeVisible()
    await expand.click()
    await expect(page.getByRole('button', { name: '收起侧栏' })).toHaveAttribute('aria-expanded', 'true')
    await expect(page.locator('#tab-stats')).toHaveAttribute('aria-selected', 'true')
  })

  test('tick 更新英雄区状态，暂停/继续/立即休息/重置调用对应绑定', async ({ page }) => {
    const mock = createMock()
    await openApp(page, mock)

    await expect(page.locator('.hero__time')).toHaveText('14:05')
    const heroProgress = page.getByRole('progressbar', { name: '专注中' })
    await expect(heroProgress).toHaveAttribute('aria-valuenow', '30')
    await expect(heroProgress).toHaveAttribute('aria-valuetext', '14:05')

    await emitWailsEvent(page, 'blink:tick', defaultState({ remainingSec: 600, totalSec: 1200 }))
    await expect(page.locator('.hero__time')).toHaveText('10:00')
    await expect(heroProgress).toHaveAttribute('aria-valuenow', '50')
    await expect(heroProgress).toHaveAttribute('aria-valuetext', '10:00')

    await page.getByRole('button', { name: '暂停', exact: true }).click()
    await expect.poll(() => mock.callsOf('Pause').length).toBe(1)
    await emitWailsEvent(page, 'blink:tick', defaultState({ remainingSec: 600, totalSec: 1200, paused: true }))
    await expect(page.getByRole('button', { name: '继续', exact: true })).toBeVisible()
    await expect(page.getByRole('progressbar', { name: '已暂停' })).toHaveCount(0)
    await expect(page.locator('.hero__label')).toHaveText('已暂停')

    await page.getByRole('button', { name: '继续', exact: true }).click()
    await expect.poll(() => mock.callsOf('Resume').length).toBe(1)
    await emitWailsEvent(page, 'blink:tick', defaultState({ remainingSec: 600, totalSec: 1200 }))
    await expect(page.getByRole('button', { name: '暂停', exact: true })).toBeVisible()

    await page.getByRole('button', { name: '立即休息', exact: true }).click()
    await expect.poll(() => mock.callsOf('StartBreakNow').length).toBe(1)
    await emitWailsEvent(page, 'blink:tick', defaultState({ phase: 'shortbreak', remainingSec: 20, totalSec: 20 }))
    await expect(page.locator('.hero__label')).toHaveText('休息中')
    await expect(page.getByRole('button', { name: '立即休息', exact: true })).toHaveCount(0)

    await page.getByRole('button', { name: '重置周期', exact: true }).click()
    await expect.poll(() => mock.callsOf('Reset').length).toBe(1)
    await expectAccessible(page)
  })

  test('保存设置时展示保存中/已保存/失败状态，放弃更改恢复快照', async ({ page }) => {
    const mock = createMock()
    await openApp(page, mock)
    await page.locator('#tab-options').click()

    const sound = page.getByRole('switch', { name: '休息结束时播放铃声' })
    await expect(sound).toHaveAttribute('aria-checked', 'true')

    // 放弃更改：恢复开关且不调用后端。
    await sound.click()
    await expect(sound).toHaveAttribute('aria-checked', 'false')
    await expect(page.locator('.savebar__left')).toContainText('有未保存的更改')
    await page.getByRole('button', { name: '放弃更改' }).click()
    await expect(sound).toHaveAttribute('aria-checked', 'true')
    await expect(page.locator('.savebar__left')).toContainText('已保存')
    expect(mock.callsOf('SaveSettings')).toHaveLength(0)

    // 保存失败：保留 dirty 并提示，重试成功后落盘。
    mock.failNext('SaveSettings')
    await sound.click()
    await page.getByRole('button', { name: '保存' }).click()
    await expect(page.locator('.savebar__left')).toContainText('保存失败，请重试')
    await expect(page.getByRole('button', { name: '保存' })).toBeEnabled()
    await expect(page.getByRole('button', { name: '放弃更改' })).toBeVisible()
    expect(mock.settings.soundEnabled).toBe(true)

    mock.delayNext('SaveSettings', 500)
    await page.getByRole('button', { name: '保存' }).click()
    const savingBtn = page.getByRole('button', { name: '保存中…' })
    await expect(savingBtn).toBeDisabled()
    await expect(savingBtn).toHaveAttribute('aria-busy', 'true')
    await expect(page.locator('.savebar__left')).toContainText('保存中…')

    await expect(page.locator('.savebar__left')).toContainText('已保存', { timeout: 5_000 })
    await expect(sound).toHaveAttribute('aria-checked', 'false')
    expect(mock.settings.soundEnabled).toBe(false)
    const lastPayload = mock.callsOf('SaveSettings').at(-1)?.args[0] as Record<string, unknown>
    expect(lastPayload.soundEnabled).toBe(false)
    await expect(page.getByRole('button', { name: '放弃更改' })).toHaveCount(0)
    await expectAccessible(page)
  })
})

test.describe('Windows 关闭确认流程', () => {
  const closeMock = () =>
    createMock({
      os: 'windows',
      settings: { onboarded: true, language: 'en', theme: 'dark', closeAction: 'ask' },
    })

  test('Options 中关闭行为使用 radiogroup 键盘导航，关闭弹窗具备焦点陷阱与焦点恢复', async ({ page }) => {
    const mock = closeMock()
    await openApp(page, mock)
    await page.locator('#tab-options').click()

    const group = page.getByRole('radiogroup', { name: 'When closing the window' })
    const ask = group.getByRole('radio', { name: 'Ask every time' })
    const background = group.getByRole('radio', { name: 'Keep in background' })
    const quit = group.getByRole('radio', { name: 'Quit Blink' })
    await expect(ask).toHaveAttribute('aria-checked', 'true')
    await ask.click()
    await page.keyboard.press('ArrowRight')
    await expect(background).toHaveAttribute('aria-checked', 'true')
    await expect(background).toBeFocused()
    await page.keyboard.press('ArrowLeft')
    await expect(ask).toHaveAttribute('aria-checked', 'true')
    await page.getByRole('button', { name: 'Discard' }).click()
    await expect(ask).toHaveAttribute('aria-checked', 'true')

    // 记录关闭前焦点，唤起关闭确认。
    await page.locator('#tab-options').focus()
    await emitWailsEvent(page, 'blink:close-request')
    await expect.poll(() => mock.callsOf('AckClose').length).toBe(1)

    const dialog = page.getByRole('alertdialog', { name: 'Close Blink' })
    await expect(dialog).toBeVisible()
    await expect(dialog).toContainText('Keep Blink running in the background?')
    const primary = dialog.getByRole('button', { name: 'Keep in background' })
    await expect(primary).toBeFocused()

    const checkbox = dialog.getByRole('checkbox', { name: /Remember my choice/ })
    await expect(checkbox).toHaveAttribute('aria-checked', 'false')

    // Tab 从最后一个可聚焦项回绕到复选框；Shift+Tab 再回到最后。
    await page.keyboard.press('Tab')
    await expect(checkbox).toBeFocused()
    await page.keyboard.press('Shift+Tab')
    await expect(primary).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(checkbox).toBeFocused()
    await page.keyboard.press('Tab')
    await expect(dialog.getByRole('button', { name: 'Cancel' })).toBeFocused()

    await expectAccessible(page, '[role="alertdialog"]')

    // Esc 取消：不记住选择，弹窗关闭并把焦点还给触发前元素。
    await page.keyboard.press('Escape')
    await expect(dialog).toHaveCount(0)
    expect(mock.callsOf('ResolveClose').at(-1)?.args).toEqual(['cancel', false])
    await expect(page.locator('#tab-options')).toBeFocused()
    expect(mock.settings.closeAction).toBe('ask')

    // 再次唤起：勾选记住并选择后台，选项页同步更新且保持干净（不 dirty）。
    await page.locator('#tab-shortcuts').focus()
    await emitWailsEvent(page, 'blink:close-request')
    await expect(dialog).toBeVisible()
    await expect(checkbox).toHaveAttribute('aria-checked', 'false')
    await checkbox.click()
    await expect(checkbox).toHaveAttribute('aria-checked', 'true')
    await primary.click()
    await expect(dialog).toHaveCount(0)
    expect(mock.callsOf('ResolveClose').at(-1)?.args).toEqual(['background', true])
    expect(mock.settings.closeAction).toBe('background')
    await expect(page.locator('#tab-shortcuts')).toBeFocused()
    await expect(background).toHaveAttribute('aria-checked', 'true')
    await expect(page.locator('.savebar__left')).toContainText('Saved')

    // 记住的选择已进入保存快照：编辑其他项后放弃不会把 closeAction 回滚。
    const sound = page.getByRole('switch', { name: 'Play a chime when a break ends' })
    await page.locator('#tab-options').click()
    await sound.click()
    await expect(page.getByRole('button', { name: 'Discard' })).toBeVisible()
    await page.getByRole('button', { name: 'Discard' }).click()
    await expect(background).toHaveAttribute('aria-checked', 'true')
    await expect(sound).toHaveAttribute('aria-checked', 'true')

    // 退出按钮：不记住时回传 quit,false。
    await emitWailsEvent(page, 'blink:close-request')
    await expect(dialog).toBeVisible()
    await dialog.getByRole('button', { name: 'Quit Blink' }).click()
    await expect(dialog).toHaveCount(0)
    expect(mock.callsOf('ResolveClose').at(-1)?.args).toEqual(['quit', false])

    await expectAccessible(page)
  })

  test('macOS 不显示 Windows 专属关闭行为分组', async ({ page }) => {
    const mock = createMock({ os: 'darwin', settings: { onboarded: true, language: 'en' } })
    await openApp(page, mock)
    await page.locator('#tab-options').click()
    await expect(page.getByRole('radiogroup', { name: 'When closing the window' })).toHaveCount(0)
  })
})
