//go:build windows

package prefs

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"blink/internal/config"
)

// installCloseHandler 接管设置窗口的关闭行为。
//
// 背景：Wails 给每个窗口预置了一个 Common.WindowClosing 监听器，负责销毁窗口。
// 要改变关闭语义就必须赶在它之前否决事件——而监听器（OnWindowEvent）是在
// goroutine 里跑的，且只有钩子（RegisterHook）会被同步执行并检查取消标志
// （见 Wails 的 HandleWindowEvent）。所以这里必须用 RegisterHook，
// 用 OnWindowEvent 是拦不住的。
//
// 线程模型：钩子由 WM_CLOSE 同步触发，运行在主线程上。因此钩子内部
// 绝不能碰任何 InvokeSync 的 API（Show/Hide 都是），否则会自锁。
// 做法是先无条件取消事件，再把后续处理甩给 goroutine。
func (m *Manager) installCloseHandler(w *application.WebviewWindow) {
	w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		// 一律先拦下：窗口是留是关，交给下面的 goroutine 决定。
		e.Cancel()
		go m.handleCloseRequest()
	})
}

// handleCloseRequest 在 goroutine 上决定关闭窗口后的去向。
func (m *Manager) handleCloseRequest() {
	switch m.engine.GetSettings().CloseAction {
	case config.CloseActionBackground:
		m.Hide()
	case config.CloseActionQuit:
		m.Quit()
	default:
		m.askFrontendToConfirm()
	}
}
