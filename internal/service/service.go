// Package service 暴露前端通过 Wails 绑定调用的 BreakService。
//
// 它是 break engine 之上的薄门面：engine 拥有计时状态机，此服务仅转发
// 用户操作、设置读写，并把窗口/快捷键/托盘联动委托给对应管理器。
package service

import (
	"context"
	"fmt"
	"log"
	neturl "net/url"
	"os/exec"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"

	"blink/internal/breakengine"
	"blink/internal/config"
	"blink/internal/nav"
	"blink/internal/platform"
	"blink/internal/stats"
)

// Prefs 抽象设置窗口管理（由 internal/prefs 实现）。
type Prefs interface {
	Show()
	ShowWindow()
	AckClose()
	ResolveClose(action string, remember bool) error
}

// Shortcuts 抽象全局快捷键重绑（由 internal/shortcuts 实现）。
type Shortcuts interface {
	RegisterAll(config.Settings)
}

// Menu 抽象托盘菜单语言切换（由 internal/tray 实现）。
type Menu interface {
	SetLanguage(lang string)
}

// Deps 是 BreakService 的装配依赖。
type Deps struct {
	Engine    *breakengine.Engine
	Prefs     Prefs
	Shortcuts Shortcuts
	Menu      Menu
}

// BreakService 是前端通过 Wails 绑定调用的 Go 类型。
type BreakService struct {
	engine    *breakengine.Engine
	prefs     Prefs
	shortcuts Shortcuts
	menu      Menu

	// settingsSync 串行化保存设置后的后台副作用（快捷键重绑、托盘语言、
	// 登录项同步），并只保留最新一份待处理设置，避免快速连续保存时
	// 旧 goroutine 晚到覆盖新配置（见 queue.go）。
	settingsSync *latestQueue[settingsSyncTask]
}

// settingsSyncTask 是一次待应用的后台设置副作用。
type settingsSyncTask struct {
	settings          config.Settings
	syncLaunchAtLogin bool
}

// New 创建一个新的 BreakService。
func New(deps Deps) *BreakService {
	s := &BreakService{
		engine:    deps.Engine,
		prefs:     deps.Prefs,
		shortcuts: deps.Shortcuts,
		menu:      deps.Menu,
	}
	s.settingsSync = &latestQueue[settingsSyncTask]{}
	s.settingsSync.init(s.applySettingsSideEffects)
	return s
}

// enqueueSettingsSync 把副作用任务交给后台队列；队列未初始化时降级为
// 单次 goroutine（例如测试直接构造零值 BreakService）。
func (s *BreakService) enqueueSettingsSync(task settingsSyncTask) {
	task.settings = task.settings.Clone()
	if s.settingsSync == nil {
		go s.applySettingsSideEffects(task)
		return
	}
	s.settingsSync.enqueue(task)
}

// applySettingsSideEffects 在后台线程应用设置相关的系统级副作用。
// 快捷键/菜单语言必须最终与最新设置一致；登录项只在 SaveSettings 路径
// 同步（引导完成路径的首次保存已经由 SaveSettings 处理过）。
func (s *BreakService) applySettingsSideEffects(task settingsSyncTask) {
	settings := task.settings
	if s.shortcuts != nil {
		s.shortcuts.RegisterAll(settings.Clone())
	}
	// 语言为空表示"跟随系统"：SetLanguage 内部按系统语言解析，
	// 因此无条件同步托盘菜单语言（否则用户把语言改回跟随系统后，
	// 托盘仍停留在旧语言）。
	if s.menu != nil {
		s.menu.SetLanguage(settings.Language)
	}
	if task.syncLaunchAtLogin {
		// 开机自启属于磁盘级系统操作（登录项/注册表），放到后台同步，
		// 避免阻塞主线程上的保存流程。dev 模式（裸二进制）下
		// SetLaunchAtLogin 会静默失败，不中断正常保存。
		if err := platform.SetLaunchAtLogin(settings.LaunchAtLogin); err != nil {
			log.Printf("blink: 更新开机自启失败：%v", err)
		}
	}
}

// ServiceName 供 Wails 日志使用。
func (s *BreakService) ServiceName() string { return "BreakService" }

// ServiceStartup 由 Wails 在应用启动后调用。
//
// 启动时始终打开设置窗口——不默认驻留托盘，让用户能直接看到并操作界面。
// 引擎是否同时开始倒计时仍取决于引导状态与 AutoStart；启用工作时间表
// 时也需要启动引擎，让它在时段内自动运行、时段外保持 PhaseInactive 并在
// 下一个时段自动恢复。否则等待 CompleteOnboarding()。
func (s *BreakService) ServiceStartup(_ context.Context, _ application.ServiceOptions) error {
	settings := s.engine.GetSettings()
	if s.prefs != nil {
		s.prefs.Show()
	}
	if settings.Onboarded && (settings.AutoStart || settings.ScheduleEnabled) {
		s.engine.Start()
	}
	return nil
}

// GetState 返回引擎的当前快照供 UI 渲染。
func (s *BreakService) GetState() breakengine.State { return s.engine.GetState() }

// GetSettings 返回当前设置。
func (s *BreakService) GetSettings() config.Settings { return s.engine.GetSettings() }

// SaveSettings 持久化设置，应用到运行中的引擎并重新绑定全局快捷键。
// 快捷键重绑在自己的 goroutine 上运行，因为绑定会调度到主线程，
// 而此方法本身就在主线程上运行（它是 Wails 绑定调用）。
func (s *BreakService) SaveSettings(settings config.Settings) error {
	settings = config.Normalize(settings)
	if err := config.Save(settings); err != nil {
		return err
	}
	s.engine.ApplySettings(settings)
	// 启用工作时间表时引擎必须处于运行态（哪怕当前不在时段内：
	// PhaseInactive 仍靠每秒 tick 等待时段开始）。Start 是幂等的。
	if settings.Onboarded && settings.ScheduleEnabled {
		s.engine.Start()
	}
	s.enqueueSettingsSync(settingsSyncTask{settings: settings, syncLaunchAtLogin: true})
	return nil
}

// CompleteOnboarding 标记引导完成并首次启动引擎。
// 在用户完成首次设置界面后调用一次。
func (s *BreakService) CompleteOnboarding() error {
	settings := config.Normalize(s.engine.GetSettings())
	settings.Onboarded = true
	if err := config.Save(settings); err != nil {
		return err
	}
	s.engine.ApplySettings(settings)
	s.enqueueSettingsSync(settingsSyncTask{settings: settings})
	s.engine.Start()
	return nil
}

// StartEngine 启动倒计时（手动停止或暂停后使用）。
func (s *BreakService) StartEngine() { s.engine.Start() }

// StopEngine 完全停止倒计时。
func (s *BreakService) StopEngine() { s.engine.Stop() }

// StartBreakNow 立即开始休息，跳过休息前提醒。
func (s *BreakService) StartBreakNow() { s.engine.StartBreakNow() }

// SkipBreak 结束当前休息或休息前提醒。
func (s *BreakService) SkipBreak() { s.engine.SkipBreak() }

// PostponeBreak 取消当前/即将到来的休息并重新开始专注周期。
func (s *BreakService) PostponeBreak() { s.engine.PostponeBreak() }

// Pause 冻结倒计时。
func (s *BreakService) Pause() { s.engine.Pause() }

// Resume 继续暂停的倒计时。
func (s *BreakService) Resume() { s.engine.Resume() }

// Reset 清除长休息计数器并重新开始专注周期。
func (s *BreakService) Reset() { s.engine.Reset() }

// AckClose 由前端在收到 blink:close-request、确认弹窗已显示后立即调用，
// 用来停掉 Go 端的兜底定时器。
//
// 拆成"接管 + 决定"两步，是为了让兜底超时只衡量前端的响应能力，
// 而不把用户对着弹窗思考的时间也算进去（详见 internal/prefs/close_flow.go）。
func (s *BreakService) AckClose() {
	if s.prefs != nil {
		s.prefs.AckClose()
	}
}

// ResolveClose 接收前端关闭确认弹窗的结果，决定设置窗口关闭后的去向。
//
// action 取 config.CloseActionBackground（保留在后台运行）、
// config.CloseActionQuit（完全退出）或用户取消。remember 为 true 时把这次
// 选择写入设置，之后关闭窗口不再询问——用户可在"选项 → 关闭窗口时"改回
// 每次询问。
//
// 该流程目前只有 Windows 会触发（其它平台不安装关闭钩子），但方法本身
// 是平台无关的。线程语义见 internal/prefs.ResolveClose。
func (s *BreakService) ResolveClose(action string, remember bool) error {
	if s.prefs == nil {
		return nil
	}
	return s.prefs.ResolveClose(action, remember)
}

// ShowWindow 显示设置窗口。由前端在数据加载完成、界面渲染就绪后调用，
// 避免窗口先白屏再显示内容。Show/Focus 在独立 goroutine 上执行，
// 因为它们内部通过 InvokeSync 调度到主线程，而本绑定方法本身就在
// 主线程执行，直接调用会死锁。
func (s *BreakService) ShowWindow() {
	if s.prefs != nil {
		s.prefs.ShowWindow()
	}
}

// OpenURL 用系统默认浏览器打开外部链接（如 GitHub 仓库页）。
// WebView 内的 window.open 在 WKWebView 中不会调起系统浏览器，
// 因此外部链接必须经由此方法交给操作系统处理。
func (s *BreakService) OpenURL(url string) error {
	// 仅允许 http/https，防止绑定被传入 file:// 等本地协议或命令行参数。
	u, err := neturl.Parse(url)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("blink: 不支持的链接: %q", url)
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start()
}

// GetMonthlyStats 返回指定年月每天的专注/休息统计。
// year 为完整年份（如 2026），month 为 1-12。
// 前端据此渲染日历热力图。返回的 map key 为日期号（1-31）。
func (s *BreakService) GetMonthlyStats(year int, month int) map[int]stats.DayStats {
	return s.engine.GetMonthlyStats(year, month)
}

// GetDayStats 返回指定日期的统计。year 为完整年份，month 为 1-12，day 为 1-31。
func (s *BreakService) GetDayStats(year int, month int, day int) stats.DayStats {
	return s.engine.GetDayStats(year, month, day)
}

// GetPendingNav 返回并清除待处理的目标 tab 名。
// 由托盘菜单的"统计"项设置，前端在 ready 后调用一次以切换到对应标签页。
// 返回空串表示无待处理导航。
func (s *BreakService) GetPendingNav() string {
	return nav.Take()
}
