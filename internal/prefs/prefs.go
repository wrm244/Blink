// Package prefs 管理设置窗口的生命周期与关闭流程。
//
// 窗口首次创建、显示、隐藏、关闭确认（Windows）以及退出应用的时序都
// 集中在这里，避免这些依赖 Wails 主线程语义的逻辑散落在绑定层。
package prefs

import (
	"runtime"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"blink/internal/breakengine"
	"blink/internal/nav"
	"blink/internal/platform"
)

const windowName = "pm-prefs"

// Manager 持有设置窗口相关状态。所有方法都对调用线程无假设：
// 涉及主线程窗口 API 的路径要么只从 goroutine 进入，要么把调用
// 明确甩到 goroutine 上（见各方法注释）。
type Manager struct {
	app    *application.App
	engine *breakengine.Engine

	// closeAskPending / closeAskTimer 是关闭确认流程的跨平台状态，
	// 详见 close_flow.go。
	closeAskPending atomic.Bool
	closeAskTimer   atomic.Pointer[time.Timer]
}

// New 创建设置窗口管理器。
func New(app *application.App, engine *breakengine.Engine) *Manager {
	return &Manager{app: app, engine: engine}
}

// preferencesOptions 描述设置窗口。使用不透明实色背景（非 macOS 半透明）：
// 在 Tahoe 上半透明窗口会在边缘显示明亮的玻璃边框，滚动到底时出现白色过滚动。
// 网页在 opaque 表面上绘制自己的主题渐变。
// Hidden: true - 窗口创建时隐藏，等前端数据加载完成后再显示，避免白屏闪烁。
func preferencesOptions() application.WebviewWindowOptions {
	return application.WebviewWindowOptions{
		Name:             windowName,
		Title:            "Blink",
		Width:            920,
		Height:           680,
		MinWidth:         920,
		MinHeight:        680,
		URL:              "/",
		InitialPosition:  application.WindowCentered,
		Hidden:           true,
		BackgroundType:   application.BackgroundTypeSolid,
		BackgroundColour: application.NewRGB(21, 23, 28),
		Mac: application.MacWindow{
			TitleBar:                application.MacTitleBarHiddenInset,
			InvisibleTitleBarHeight: 50,
		},
		CloseButtonState: application.ButtonEnabled,
	}
}

// Show 显示设置窗口，首次调用时创建。
//
// 线程安全：可能从主线程（首次运行的 ServiceStartup 钩子）或
// goroutine（托盘菜单 / 全局快捷键 / 单实例回调）调用。全新创建路径不调用
// Show()/Focus()：NewWithOptions 已自行显示窗口（Hidden 未设置），
// 而 Show() 执行可重入的 InvokeSync 会死锁主线程（InvokeSync 通过
// dispatch_async 投递到主队列然后阻塞在 WaitGroup 上；如果调用者
// 就是主线程，投递的 block 永远无法执行）。已有窗口分支（Show/Focus）
// 仅从 goroutine 调用者到达，因此是安全的。
func (m *Manager) Show() {
	if m.app == nil {
		return
	}
	if w, ok := m.app.Window.GetByName(windowName); ok && w != nil {
		w.Show()
		w.Focus()
		// Windows：Focus() 只调 SetForegroundWindow，后台进程（托盘常驻）
		// 会因前台锁定机制静默失败——窗口可见但藏在别的窗口后面。用
		// ForceForeground（AttachThreadInput 绕过前台锁）补一刀；macOS/
		// 其它平台为空操作。LockOSThread 保证 Attach/Detach 落在同一 OS
		// 线程上（goroutine 随时可能被调度到别的线程，否则 detach 会失败）。
		if hwnd := w.NativeWindow(); hwnd != nil {
			runtime.LockOSThread()
			platform.ForceForeground(uintptr(hwnd))
			runtime.UnlockOSThread()
		}
		platform.SetDockVisible(true)
		platform.Activate()
		return
	}
	// 全新创建：NewWithOptions 自行显示窗口（Hidden 为 false），
	// 无论内联执行（app 已运行）还是延迟执行（app 仍在启动）都一样。
	// 不要在此调用 Show()/Focus()。
	w := m.app.Window.NewWithOptions(preferencesOptions())
	// 设置窗口打开时应用是普通前台应用（Dock 图标 + Cmd-Tab）。
	// 窗口关闭时回到菜单栏代理。默认关闭处理器销毁窗口，
	// 因此每次重新打开都是全新创建并重新注册此监听器--无泄漏。
	w.OnWindowEvent(events.Common.WindowClosing, func(*application.WindowEvent) {
		platform.SetDockVisible(false)
	})
	// Windows：接管关闭按钮，改为询问是否保留在后台运行（详见
	// close_windows.go）。其它平台是空操作。
	m.installCloseHandler(w)
	platform.SetDockVisible(true)
	platform.Activate()
}

// ShowWindow 供前端在数据加载完成、界面渲染就绪后调用，显示已创建的
// 设置窗口，避免窗口先白屏再显示内容。
//
// 绑定调用运行在主线程，而 Show/Focus 内部 InvokeSync 回主线程，
// 直接调用会死锁，因此甩到 goroutine 执行。
func (m *Manager) ShowWindow() {
	if m.app == nil {
		return
	}
	go func() {
		if w, ok := m.app.Window.GetByName(windowName); ok && w != nil {
			w.Show()
			w.Focus()
		}
	}()
}

// ShowStats 打开设置窗口并切换到统计标签页。
//
// 复用 Show 的窗口创建/显示逻辑，再切换到统计 tab。分两条路径：
//   - 窗口已存在：直接发 blink:nav 事件，前端监听后切换 tab（无需重建窗口）。
//     此时不写 nav——前端已挂载不会重新读取，写了只会残留并污染下次窗口
//     重建后的首次加载。
//   - 窗口不存在：写入 nav，前端在首次 mount 后通过 GetPendingNav 读取。
//
// 两条路径互补，覆盖两种情况。极端时序（窗口已创建但前端尚未挂载完成，
// 事件丢失）下，之前写入的 nav 仍会被前端 mount 后取走，兜底有效。
//
// 必须从 goroutine 调用：菜单回调运行在主线程，而窗口已存在时 Show 会走
// Show/Focus（InvokeSync 回主线程）。
func (m *Manager) ShowStats() {
	if m.app == nil {
		return
	}
	if w, ok := m.app.Window.GetByName(windowName); ok && w != nil {
		m.app.Event.Emit("blink:nav", "stats")
		m.Show()
		return
	}
	nav.Set("stats")
	m.Show()
}

// Hide 隐藏设置窗口，让应用继续在通知区域运行。
//
// 隐藏而非销毁：设置窗口是单例（windowName），保活可以让下次打开
// 免去重新加载 webview 的开销，也保住前端已加载的状态。这与休息遮罩的
// 处理相反——遮罩是全屏 webview，常驻内存代价高，所以那边选择销毁重建。
//
// 线程：Hide 内部是 InvokeSync，只能从非主线程调用。
func (m *Manager) Hide() {
	if m.app == nil {
		return
	}
	if w, ok := m.app.Window.GetByName(windowName); ok && w != nil {
		w.Hide()
	}
}

// Quit 停止计时并退出应用。
func (m *Manager) Quit() {
	if m.engine != nil {
		m.engine.Stop()
	}
	if m.app != nil {
		m.app.Quit()
	}
}
