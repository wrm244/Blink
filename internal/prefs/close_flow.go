package prefs

import (
	"time"

	"blink/internal/config"
)

// 关闭设置窗口的确认流程（跨平台部分）。
//
// 目前只有 Windows 会真正走这套流程（见 close_windows.go 里的
// installCloseHandler；其它平台是空操作）。但状态机和动作执行放在这个
// 无构建约束的文件里，因为 service 层的 ResolveClose 绑定是跨平台编译的。

// eventCloseRequest 通知前端弹出关闭确认框。
// 前端在设置视图里监听，用户做出选择后回调 BreakService.ResolveClose。
const eventCloseRequest = "blink:close-request"

// closeActionCancel 表示用户取消关闭（窗口保持打开）。
const closeActionCancel = "cancel"

// closeAskTimeout 是等待前端"接管"回执的上限。
//
// 注意它计的不是用户的思考时间，而只是前端接住事件、把弹窗显示出来
// 所需的时间——前端一收到事件就会立刻回执（见 BreakService.AckClose），
// 正常是毫秒级。之所以要这道兜底：关闭事件已经被我们取消掉了，万一
// 前端脚本异常或监听器尚未挂载，就没有任何人来接手，关闭按钮从此
// 点了没反应，那种"卡住"的观感比任何默认行为都糟。
//
// 一旦收到回执就停表，之后用户对着弹窗想多久都不会被打断。
const closeAskTimeout = 4 * time.Second

// beginCloseAsk 尝试开启一次关闭询问。
// 返回 false 表示已有一次询问在等待回应，调用方应直接放弃。
func (m *Manager) beginCloseAsk() bool {
	if !m.closeAskPending.CompareAndSwap(false, true) {
		return false
	}
	t := time.AfterFunc(closeAskTimeout, func() {
		// 兜底：前端没在时限内回应，按最安全的方式收场——隐藏到托盘。
		// 隐藏不会中断计时，用户随时能从通知区域把窗口叫回来；
		// 相比之下自动退出会悄悄停掉休息提醒，风险大得多。
		if m.closeAskPending.CompareAndSwap(true, false) {
			m.closeAskTimer.Store(nil)
			m.Hide()
		}
	})
	m.closeAskTimer.Store(t)
	return true
}

// AckClose 由前端在收到询问事件、弹窗已显示后立即调用。
//
// 只停兜底定时器，不改 pending 状态：询问仍在进行中，等的是用户的决定。
// 分成"接管"和"决定"两步，是为了让超时只用来探测前端是否活着——
// 否则无从区分"前端没接住"和"用户在对着弹窗思考"，后者被兜底逻辑
// 抢先处理的话，用户会看到窗口在眼皮底下自己消失。
func (m *Manager) AckClose() {
	if t := m.closeAskTimer.Swap(nil); t != nil {
		t.Stop()
	}
}

// finishCloseAsk 认领当前这次关闭询问，成功则停掉兜底定时器。
// 返回 false 表示这次回应来晚了（兜底已经处理过）或本就没有待回应的询问，
// 此时调用方不应再执行任何动作，否则会和兜底逻辑重复执行。
func (m *Manager) finishCloseAsk() bool {
	if !m.closeAskPending.CompareAndSwap(true, false) {
		return false
	}
	if t := m.closeAskTimer.Swap(nil); t != nil {
		t.Stop()
	}
	return true
}

// askFrontendToConfirm 请前端弹出关闭确认框。
//
// 为什么不用系统对话框：Windows 上 Wails 的 MessageDialog 最终走 MessageBox，
// QuestionDialogType 固定渲染 MB_YESNO，按钮文字由系统语言决定、应用无法自定义；
// 更麻烦的是 Wails 靠把返回值映射成固定英文字符串（"Yes"/"No"）去匹配
// Button.Label 才能触发回调，按钮标签一旦本地化，回调就永远不会执行。
// 而且 MessageBox 根本没有"记住我的选择"这种复选框。
// 改由前端渲染后，文案、勾选框、视觉风格全部可控，也天然复用现有 i18n。
func (m *Manager) askFrontendToConfirm() {
	if m.app == nil {
		return
	}
	// 去重 + 挂兜底定时器；已有询问在等待回应时直接放弃。
	if !m.beginCloseAsk() {
		return
	}
	m.app.Event.Emit(eventCloseRequest)
}

// ResolveClose 接收前端关闭确认弹窗的结果，决定设置窗口关闭后的去向。
//
// action 取 config.CloseActionBackground（保留在后台运行）、
// config.CloseActionQuit（完全退出）或 closeActionCancel（用户取消，
// 窗口保持打开）。remember 为 true 时把这次选择写入设置，之后关闭窗口
// 不再询问——用户可在"选项 → 关闭窗口时"改回每次询问。
//
// 线程：本方法可能由 Wails 绑定调用运行在主线程上。窗口 Hide 与 app.Quit
// 内部都会 InvokeSync 回主线程，直接调用会死锁，因此实际动作必须甩到
// goroutine 上执行（与 ShowWindow 同理）。
func (m *Manager) ResolveClose(action string, remember bool) error {
	// 认领这次询问。若兜底逻辑已经先一步处理（前端回应超时），
	// 这里就不能再动手，否则会和兜底重复执行。
	if !m.finishCloseAsk() {
		return nil
	}
	// 取消，以及任何无法识别的动作，都保持窗口原样——
	// 对一个"关不掉窗口"的误操作来说，什么都不做是最安全的降级。
	if action != config.CloseActionBackground && action != config.CloseActionQuit {
		return nil
	}
	if remember && m.engine != nil {
		settings := config.Normalize(m.engine.GetSettings())
		settings.CloseAction = action
		if err := config.Save(settings); err != nil {
			return err
		}
		m.engine.ApplySettings(settings)
	}
	go func() {
		if action == config.CloseActionQuit {
			m.Quit()
			return
		}
		m.Hide()
	}()
	return nil
}
