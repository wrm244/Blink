// Package tray 构建并维护通知区域（菜单栏）图标、下拉菜单及状态文本。
package tray

import (
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"

	"blink/internal/breakengine"
	"blink/internal/platform"
)

// Actions 是托盘菜单触发的外部动作回调，由装配层注入，避免本包反向依赖
// 窗口/快捷键/服务层。
type Actions struct {
	ShowPreferences func()
	ShowStats       func()
	Quit            func()
}

// Options 为平台相关选项。
type Options struct {
	// WindowsIcon 是 Windows 通知区图标（.ico）。Windows 通知区不支持文字
	// 标签，只能显示图标，因此必须提供；macOS 用文字倒计时，忽略此字段。
	WindowsIcon []byte
}

// Manager 持有托盘及菜单项。
type Manager struct {
	app     *application.App
	engine  *breakengine.Engine
	actions Actions
	opts    Options

	// lang 持有当前托盘语言（"zh-CN"/"en"）。被状态监听 goroutine 与
	// 运行在主线程的菜单点击处理器读取，由 SetLanguage 写入（SaveSettings
	// 在独立 goroutine 上分发），因此使用 atomic.Value。
	lang atomic.Value

	tray                *application.SystemTray
	statusItem          *application.MenuItem
	menuItemTakeBreak   *application.MenuItem
	menuItemSkip        *application.MenuItem
	menuItemPostpone    *application.MenuItem
	menuItemPauseResume *application.MenuItem
	menuItemStart       *application.MenuItem
	menuItemReset       *application.MenuItem
	menuItemStats       *application.MenuItem
	menuItemPreferences *application.MenuItem
	menuItemQuit        *application.MenuItem

	// statusMu 保护状态标签/提示文本的去重缓存。放在 Manager 上而不是
	// 包级全局，避免多个托盘实例（测试或重建）共享缓存导致误跳过更新；
	// Build 会清空缓存。
	statusMu    sync.Mutex
	lastLabel   string
	lastTooltip string
}

// New 创建托盘管理器。Build 之前语言默认为 zh-CN。
func New(app *application.App, engine *breakengine.Engine, actions Actions, opts Options) *Manager {
	m := &Manager{app: app, engine: engine, actions: actions, opts: opts}
	m.lang.Store("zh-CN")
	return m
}

func (m *Manager) langString() string {
	return m.lang.Load().(string)
}

// resolveMenuLanguage 把设置的语言值解析为托盘实际使用的语言：
// 显式设置（zh-CN/en）优先；空值（跟随系统）时按系统语言解析；
// 系统语言也不支持时回退中文。
func resolveMenuLanguage(lang string) string {
	if lang == "zh-CN" || lang == "en" {
		return lang
	}
	if l := platform.SystemLanguage(); l != "" {
		return l
	}
	return "zh-CN"
}

// SetLanguage 为指定语言重建托盘菜单项标签，并立即刷新状态文本
// （托盘标签、tooltip、菜单首项）以匹配新语言。
// 传入空串表示跟随系统，内部按系统语言解析。
func (m *Manager) SetLanguage(lang string) {
	resolved := resolveMenuLanguage(lang)
	// 先取引擎状态（engine.mu），再进入 statusMu：锁顺序始终是
	// engine.mu -> statusMu，与任何其他路径一致，不会反向嵌套。
	var st breakengine.State
	hasState := m.engine != nil
	if hasState {
		st = m.engine.GetState()
	}
	m.lang.Store(resolved)
	if m.menuItemTakeBreak != nil {
		m.menuItemTakeBreak.SetLabel(m.tr("takeBreak"))
		m.menuItemSkip.SetLabel(m.tr("skip"))
		m.menuItemPostpone.SetLabel(m.tr("postpone"))
		m.menuItemPauseResume.SetLabel(m.tr("pauseResume"))
		m.menuItemStart.SetLabel(m.tr("startFocus"))
		m.menuItemReset.SetLabel(m.tr("reset"))
		m.menuItemStats.SetLabel(m.tr("stats"))
		m.menuItemPreferences.SetLabel(m.tr("preferences"))
		m.menuItemQuit.SetLabel(m.tr("quit"))
	}
	// 之前只更新菜单文案，状态标签/tooltip 仍停留在旧语言直到下一次
	// tick 文本变化；暂停/空闲等状态可能整段不变，用户会把语言切换
	// 看作"没生效"。这里用同一份状态快照立即重算一次（缓存按文本去重）。
	if hasState {
		m.applyStatus(st)
	}
}

// Build 创建菜单栏状态项及其下拉菜单。
func (m *Manager) Build() {
	if m.app == nil || m.engine == nil {
		return
	}
	menu := application.NewMenu()

	// 禁用的首项，兼作实时状态读数。
	m.statusItem = menu.Add("Blink")
	m.statusItem.SetEnabled(false)

	menu.AddSeparator()
	m.menuItemTakeBreak = menu.Add(m.tr("takeBreak"))
	m.menuItemTakeBreak.OnClick(func(*application.Context) { m.engine.StartBreakNow() })
	m.menuItemSkip = menu.Add(m.tr("skip"))
	m.menuItemSkip.OnClick(func(*application.Context) { m.engine.SkipBreak() })
	m.menuItemPostpone = menu.Add(m.tr("postpone"))
	m.menuItemPostpone.OnClick(func(*application.Context) { m.engine.PostponeBreak() })
	menu.AddSeparator()
	m.menuItemPauseResume = menu.Add(m.tr("pauseResume"))
	m.menuItemPauseResume.OnClick(func(*application.Context) { m.togglePause() })
	m.menuItemStart = menu.Add(m.tr("startFocus"))
	m.menuItemStart.OnClick(func(*application.Context) { m.engine.Start() })
	m.menuItemReset = menu.Add(m.tr("reset"))
	m.menuItemReset.OnClick(func(*application.Context) { m.engine.Reset() })
	menu.AddSeparator()
	m.menuItemStats = menu.Add(m.tr("stats"))
	// 走 goroutine：菜单回调运行在主线程，而 ShowStats 可能走窗口
	// Show/Focus（InvokeSync 回主线程），直接调用会自锁。
	m.menuItemStats.OnClick(func(*application.Context) {
		if m.actions.ShowStats != nil {
			go m.actions.ShowStats()
		}
	})
	m.menuItemPreferences = menu.Add(m.tr("preferences"))
	m.menuItemPreferences.OnClick(func(*application.Context) {
		if m.actions.ShowPreferences != nil {
			go m.actions.ShowPreferences()
		}
	})
	menu.AddSeparator()
	m.menuItemQuit = menu.Add(m.tr("quit"))
	// 走 goroutine：app.Quit 内部 InvokeSync 回主线程，而菜单回调本身
	// 就跑在主线程（与 ShowPreferences / ShowStats 同理）。
	m.menuItemQuit.OnClick(func(*application.Context) {
		if m.actions.Quit != nil {
			go m.actions.Quit()
		}
	})

	m.statusMu.Lock()
	m.lastLabel, m.lastTooltip = "", ""
	m.statusMu.Unlock()
	m.tray = m.app.SystemTray.New()
	m.tray.SetLabel("Blink")
	m.tray.SetTooltip("Blink")
	m.tray.SetMenu(menu)
	applyTrayPlatform(m.tray, menu, m.opts.WindowsIcon, m.actions.ShowPreferences)
}

// togglePause 根据当前暂停状态切换暂停/继续。
func (m *Manager) togglePause() {
	// 引擎未运行（引导完成但 AutoStart 关闭，或尚未完成引导）时暂停/继续
	// 没有意义：Pause 会冻结一个不存在的倒计时。直接忽略点击。
	if !m.engine.IsStarted() {
		return
	}
	st := m.engine.GetState()
	// 工作时间表外处于 PhaseInactive：暂停/继续没有意义。
	if st.Phase == breakengine.PhaseInactive {
		return
	}
	// 空闲和手动暂停在 UI 上都呈现为“已暂停”；Resume 会针对空闲状态
	// 重新开始完整专注周期，因此这里不能只看 Paused，否则空闲时点击
	// “暂停 / 继续”会调用 Pause() 并被其空操作守卫吞掉。
	if st.Paused || st.Phase == breakengine.PhaseIdle {
		m.engine.Resume()
	} else {
		m.engine.Pause()
	}
}

// 托盘菜单字符串，按语言分组。保存在 Go 中是因为菜单在 macOS 侧原生构建，
// 而非在 webview 中。
var trayStrings = map[string]map[string]string{
	"zh-CN": {
		"takeBreak":         "立即开始休息",
		"skip":              "跳过休息",
		"postpone":          "推迟休息",
		"pauseResume":       "暂停 / 继续",
		"startFocus":        "开始专注",
		"reset":             "重置周期",
		"stats":             "统计…",
		"preferences":       "设置…",
		"quit":              "退出 Blink",
		"statusIdle":        "空闲",
		"statusAutoMeeting": "会议/通话中，计时已暂停",
		"statusAutoMedia":   "媒体播放中，计时已暂停",
		"statusScheduleOff": "非工作时段",
	},
	"en": {
		"takeBreak":         "Take a break now",
		"skip":              "Skip break",
		"postpone":          "Postpone break",
		"pauseResume":       "Pause / Resume",
		"startFocus":        "Start focusing",
		"reset":             "Reset cycle",
		"stats":             "Statistics…",
		"preferences":       "Preferences…",
		"quit":              "Quit Blink",
		"statusIdle":        "Idle",
		"statusAutoMeeting": "In a meeting/call, timer paused",
		"statusAutoMedia":   "Media playing, timer paused",
		"statusScheduleOff": "Outside work hours",
	},
}

// tr 返回指定键在当前语言下的托盘文本。
func (m *Manager) tr(key string) string {
	if byLang, ok := trayStrings[m.langString()]; ok {
		if v, ok := byLang[key]; ok {
			return v
		}
	}
	return trayStrings["en"][key]
}
