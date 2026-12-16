// Package shortcuts 管理全局快捷键的注册与重绑。
package shortcuts

import (
	"log"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"

	"blink/internal/breakengine"
	"blink/internal/config"
)

// Manager 串行化快捷键重新注册，避免密集的设置保存交替执行
// UnregisterAll/Register。
type Manager struct {
	app             *application.App
	engine          *breakengine.Engine
	showPreferences func()
	mu              sync.Mutex
}

// New 创建快捷键管理器。showPreferences 在用户触发"打开设置"快捷键时调用。
func New(app *application.App, engine *breakengine.Engine, showPreferences func()) *Manager {
	return &Manager{app: app, engine: engine, showPreferences: showPreferences}
}

// RegisterAll 从设置中绑定四个全局快捷键，替换之前已绑定的所有快捷键。
// 可从任何 goroutine 调用：app 运行前绑定被延迟，运行后调度到主线程
// （这就是已持有主线程的调用者--SaveSettings 绑定调用--将其分发到独立
// goroutine 的原因）。
func (m *Manager) RegisterAll(s config.Settings) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.app == nil {
		return
	}
	_ = m.app.GlobalShortcut.UnregisterAll()

	bind := func(acc string, fn func()) {
		if acc == "" {
			return
		}
		if err := m.app.GlobalShortcut.Register(acc, fn); err != nil {
			log.Printf("blink: 快捷键 %q 注册失败：%v", acc, err)
		}
	}
	bind(s.ShortcutStartBreak, func() { m.engine.StartBreakNow() })
	bind(s.ShortcutSkipBreak, func() { m.engine.SkipBreak() })
	bind(s.ShortcutPostponeBreak, func() { m.engine.PostponeBreak() })
	bind(s.ShortcutPreferences, func() {
		if m.showPreferences != nil {
			// 快捷键回调可能运行在主线程，而打开已有窗口会调用
			// Show/Focus（InvokeSync 回主线程），必须从 goroutine 进入。
			go m.showPreferences()
		}
	})
}
