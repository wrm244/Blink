// Package config 管理 Blink 的用户可配置设置，
// 并以 JSON 格式持久化到用户级应用支持目录。
package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"blink/internal/atomicfile"
)

// 关闭窗口时的可选行为，对应 Settings.CloseAction。
const (
	// CloseActionAsk 每次关闭窗口都弹确认框。
	CloseActionAsk = "ask"
	// CloseActionBackground 关闭窗口后保留在托盘继续计时。
	CloseActionBackground = "background"
	// CloseActionQuit 关闭窗口即退出应用。
	CloseActionQuit = "quit"
)

// Settings 是全部用户可配置行为。
//
// 时长按 UI 自然编辑的单位拆分（长时段用分钟，短休息用秒），
// 由 break engine 统一转换为 time.Duration。
type Settings struct {
	// FocusDurationMin 是一次专注周期的时长，之后会提醒休息。
	FocusDurationMin int `json:"focusDurationMin"`
	// ShortBreakDurationSec 是常规短休息的时长。
	ShortBreakDurationSec int `json:"shortBreakDurationSec"`
	// LongBreakDurationMin 是偶尔的较长休息的时长。
	LongBreakDurationMin int `json:"longBreakDurationMin"`
	// LongBreakInterval 是触发长休息前需要完成的短休息次数。
	LongBreakInterval int `json:"longBreakInterval"`
	// PreBreakWarningSec 是休息开始前的提前提醒时长。
	PreBreakWarningSec int `json:"preBreakWarningSec"`
	// IdleThresholdMin：不活动超过此时长后，专注计时器被视为暂停，
	// 活动恢复时重置。
	IdleThresholdMin int `json:"idleThresholdMin"`
	// DailyGoalMin 是每日专注目标（分钟），仅用于统计页的目标进度环，
	// 不参与状态机判定。0 表示不设目标（默认），因此它不是"未设置时
	// 回退默认值"的字段——见 withDefaults。
	DailyGoalMin int `json:"dailyGoalMin"`
	// EnableLongBreaks 切换偶尔的长休息循环。
	EnableLongBreaks bool `json:"enableLongBreaks"`
	// SoundEnabled 切换休息结束提示音和休息前提醒音。
	SoundEnabled bool `json:"soundEnabled"`
	// PauseOnMeeting 检测到会议/通话（任何应用正在使用麦克风）时自动暂停计时，
	// 结束后自动恢复。
	PauseOnMeeting bool `json:"pauseOnMeeting"`
	// PauseOnMedia 检测到媒体播放（任何应用正在输出音频，如看视频/听音乐）时
	// 自动暂停计时，结束后自动恢复。
	PauseOnMedia bool `json:"pauseOnMedia"`
	// AutoStart 在应用启动后（完成引导后）自动开始专注计时。
	// 为 false 时用户从托盘手动启动。
	AutoStart bool `json:"autoStart"`
	// ScheduleEnabled 启用工作时间自动开关：在工作时间段内自动开始
	// （或保持）专注计时，时段结束后自动停止，次日时段开始时再次启动。
	// 启用后由它接管引擎的自动开关（覆盖 AutoStart 的启动判定）。
	ScheduleEnabled bool `json:"scheduleEnabled"`
	// ScheduleRanges 是每日工作时间段列表，格式 "HH:MM"，本地时间。
	// 支持多个区间（例如上午 + 下午，中间留出午休）；命中任一区间即视为
	// 工作时间内。单个区间开始晚于结束时表示跨夜时段（如 22:00–06:00）。
	ScheduleRanges []ScheduleRange `json:"scheduleRanges"`
	// LaunchAtLogin 让应用在用户登录系统后自动启动。
	// 由平台层写入系统的登录项/启动项（macOS 登录项、Windows 启动注册表）。
	LaunchAtLogin bool `json:"launchAtLogin"`
	// Onboarded 记录用户是否已完成首次设置。
	// 在其为 true 之前引擎不运行倒计时，应用打开到设置页面而非立即倒计时。
	Onboarded bool `json:"onboarded"`
	// Language 是 UI 语言，"zh-CN" 或 "en"（空 = 跟随系统）。
	Language string `json:"language"`
	// Theme 是 UI 配色方案："system"（跟随系统）、"light" 或 "dark"。
	Theme string `json:"theme"`

	// CloseAction 决定关闭设置窗口时的行为，仅 Windows 使用：
	//   "ask"        询问（默认）——弹出确认框让用户选择
	//   "background" 直接最小化到托盘继续计时
	//   "quit"       直接退出应用
	//
	// macOS 上关闭窗口天然保留在菜单栏，不读取此字段。
	CloseAction string `json:"closeAction"`

	// 全局键盘快捷键（Wails 加速键语法，如 "Cmd+Shift+B"）。
	ShortcutStartBreak    string `json:"shortcutStartBreak"`
	ShortcutSkipBreak     string `json:"shortcutSkipBreak"`
	ShortcutPostponeBreak string `json:"shortcutPostponeBreak"`
	ShortcutPreferences   string `json:"shortcutPreferences"`
}

// Default 返回内置默认值，基于 20-20-20 规则：
// 20 分钟专注、20 秒短休息、每 4 次短休息后 5 分钟长休息、
// 每次休息前 10 秒提前提醒。
func Default() Settings {
	return Settings{
		FocusDurationMin:      20,
		ShortBreakDurationSec: 20,
		LongBreakDurationMin:  5,
		LongBreakInterval:     4,
		PreBreakWarningSec:    10,
		IdleThresholdMin:      5,
		EnableLongBreaks:      true,
		SoundEnabled:          true,
		PauseOnMeeting:        true,
		PauseOnMedia:          true,
		AutoStart:             true,
		ScheduleEnabled:       false,
		ScheduleRanges:        []ScheduleRange{{Start: defaultScheduleStart, End: defaultScheduleEnd}},
		Onboarded:             false,
		Language:              "",
		Theme:                 "system",
		CloseAction:           CloseActionAsk,
		ShortcutStartBreak:    mod + "+Shift+B",
		ShortcutSkipBreak:     mod + "+Shift+S",
		ShortcutPostponeBreak: mod + "+Shift+P",
		ShortcutPreferences:   mod + "+Shift+,",
	}
}

// mod 是本平台主修饰键在 Wails 加速键语法中的名称。
//
// Wails 解析时把 "Cmd" 归一化为 CmdOrCtrl，因此 "Cmd+Shift+B" 在 Windows
// 上确实能注册成 Ctrl+Shift+B——但设置界面会原样显示 "Cmd"，Windows 用户
// 看到的是一个键盘上不存在的键。默认值直接按平台给出正确的字面量。
var mod = func() string {
	if runtime.GOOS == "darwin" {
		return "Cmd"
	}
	return "Ctrl"
}()

// normalizeAccelerator 把 macOS 风格的修饰键名改写为本平台的名称。
//
// 场景：配置文件在平台间迁移，或早期版本在 Windows 上写入了 "Cmd+Shift+B"。
// 这类值功能上可用（Cmd 会被解析成 CmdOrCtrl），但显示出来会误导用户，
// 所以在加载时统一改写。仅替换修饰键 token，不触碰主键。
func normalizeAccelerator(acc string) string {
	if acc == "" || runtime.GOOS == "darwin" {
		return acc
	}
	parts := strings.Split(acc, "+")
	// 最后一段是主键（可能就是 "+" 本身导致的空串），只处理它之前的修饰键。
	for i := 0; i < len(parts)-1; i++ {
		switch strings.ToLower(strings.TrimSpace(parts[i])) {
		case "cmd", "command", "cmdorctrl":
			parts[i] = "Ctrl"
		case "option":
			parts[i] = "Alt"
		}
	}
	return strings.Join(parts, "+")
}

// Clone 返回深拷贝，避免共享的 ScheduleRanges 切片在调用方与引擎之间
// 被并发修改（GetSettings 返回给绑定层/前端、ApplySettings 接收外部拷贝）。
func (s Settings) Clone() Settings {
	if s.ScheduleRanges != nil {
		s.ScheduleRanges = append([]ScheduleRange(nil), s.ScheduleRanges...)
	}
	return s
}

// Normalize 返回校验与补全后的设置副本：补齐零值/无效字段，把快捷键
// 归一化为当前平台语法。幂等。SaveSettings 等入口用它保证落盘内容与
// 应用于引擎/快捷键的运行态一致。
func Normalize(s Settings) Settings {
	return s.withDefaults()
}

// withDefaults 返回 s 中零值/无效值被替换为默认值后的设置。
// 这确保旧的存档文件在新增字段后仍然有效。
func (s Settings) withDefaults() Settings {
	d := Default()
	if s.FocusDurationMin < 1 {
		s.FocusDurationMin = d.FocusDurationMin
	}
	if s.ShortBreakDurationSec < 1 {
		s.ShortBreakDurationSec = d.ShortBreakDurationSec
	}
	if s.LongBreakDurationMin < 1 {
		s.LongBreakDurationMin = d.LongBreakDurationMin
	}
	if s.LongBreakInterval < 1 {
		s.LongBreakInterval = d.LongBreakInterval
	}
	if s.PreBreakWarningSec < 0 {
		s.PreBreakWarningSec = d.PreBreakWarningSec
	}
	if s.IdleThresholdMin < 1 {
		s.IdleThresholdMin = d.IdleThresholdMin
	}
	// 上限与设置页字段（useTimingConfig.ts）保持一致，避免手改配置或旧
	// 版本写入的超大值在引擎里换算 time.Duration 时溢出或行为异常。
	s.FocusDurationMin = min(s.FocusDurationMin, maxFocusDurationMin)
	s.ShortBreakDurationSec = min(s.ShortBreakDurationSec, maxShortBreakDurationSec)
	s.LongBreakDurationMin = min(s.LongBreakDurationMin, maxLongBreakDurationMin)
	s.LongBreakInterval = min(s.LongBreakInterval, maxLongBreakInterval)
	s.PreBreakWarningSec = min(s.PreBreakWarningSec, maxPreBreakWarningSec)
	s.IdleThresholdMin = min(s.IdleThresholdMin, maxIdleThresholdMin)
	// DailyGoalMin 的 0 是合法值（不设目标），不能用"小于 1 回退默认"的
	// 规则，否则用户关掉目标后一重启就复活。只夹取非法范围。
	if s.DailyGoalMin < 0 {
		s.DailyGoalMin = 0
	}
	if s.DailyGoalMin > maxDailyGoalMin {
		s.DailyGoalMin = maxDailyGoalMin
	}
	// 工作时间段：空列表回退为默认时段；每个区间的时间规范成 "HH:MM"，
	// 无法解析的时间回退默认值。
	s.ScheduleRanges = normalizeScheduleRanges(s.ScheduleRanges)
	// 空快捷键是有意义的用户选择（禁用该操作）。Load 先把 JSON 解码到
	// Default()，因此旧文件中缺失的字段天然会保留默认值；这里不能再把
	// 显式保存的空串补回默认值，否则用户在设置页清空快捷键后一重启就会复活。
	s.ShortcutStartBreak = normalizeAccelerator(s.ShortcutStartBreak)
	s.ShortcutSkipBreak = normalizeAccelerator(s.ShortcutSkipBreak)
	s.ShortcutPostponeBreak = normalizeAccelerator(s.ShortcutPostponeBreak)
	s.ShortcutPreferences = normalizeAccelerator(s.ShortcutPreferences)
	switch s.CloseAction {
	case CloseActionAsk, CloseActionBackground, CloseActionQuit:
		// 有效值，保留。
	default:
		// 空值（旧配置文件）或无法识别的值都退回默认的"询问"。
		s.CloseAction = d.CloseAction
	}
	return s
}

// maxDailyGoalMin 是每日专注目标的上限（8 小时）。用于夹取手滑写入的异常
// 配置，同时与设置页时间字段的 max（480 分钟）保持一致——两边不一致时，
// 存量文件中大于前端上限的值会让步进器点一下「−」就跳到 min(max-步长) 上，
// 用户会觉得数字被凭空吃掉。
const maxDailyGoalMin = 8 * 60

// 以下上限与 frontend/src/composables/useTimingConfig.ts 中各字段的 max
// 保持一致。
const (
	maxFocusDurationMin      = 60
	maxShortBreakDurationSec = 1200
	maxLongBreakDurationMin  = 20
	maxLongBreakInterval     = 10
	maxPreBreakWarningSec    = 60
	maxIdleThresholdMin      = 30
)

// configPath 返回设置文件的路径。它位于 OS 的用户级应用支持目录下
// （macOS 上为 ~/Library/Application Support），用户通常不需要手动编辑。
func configPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "Blink", "settings.json"), nil
}

// Load 从磁盘读取设置，不存在或不可读时回退到默认值（并创建文件）。
func Load() (Settings, error) {
	s := Default()
	path, err := configPath()
	if err != nil {
		return s, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			// 尚未保存过：持久化默认值以确保文件存在。
			_ = Save(s)
			return s, nil
		}
		return s, err
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return Default(), err
	}
	s = migrateLegacySchedule(data, s)
	return s.withDefaults(), nil
}

// migrateLegacySchedule 把 0.2.x 的单时段字段（scheduleStart/scheduleEnd）
// 迁移到新的 scheduleRanges 列表。仅当文件中没有 scheduleRanges 字段时
// 生效，避免覆盖用户已经保存的新格式。
func migrateLegacySchedule(data []byte, s Settings) Settings {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return s
	}
	if _, ok := raw["scheduleRanges"]; ok {
		return s
	}
	startRaw, hasStart := raw["scheduleStart"]
	endRaw, hasEnd := raw["scheduleEnd"]
	if !hasStart && !hasEnd {
		return s
	}
	start, end := defaultScheduleStart, defaultScheduleEnd
	if hasStart {
		_ = json.Unmarshal(startRaw, &start)
	}
	if hasEnd {
		_ = json.Unmarshal(endRaw, &end)
	}
	s.ScheduleRanges = []ScheduleRange{{Start: start, End: end}}
	return s
}

// Save 将设置写入磁盘，必要时创建目录。
func Save(s Settings) error {
	// 夹取一次再写盘：Load 只在读的时候做 withDefaults，如果只靠它，
	// 前端传下来的越界值（例如还没赶上 UI max 的旧字段、或手改过的
	// settings.json）会被原样落盘，之后每次启动又要在内存里纠一遍，
	// 文件与运行态长期不一致。withDefaults 是幂等的，重复调用安全。
	s = s.withDefaults()
	path, err := configPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	// 原子写入：进程在写入中途崩溃时不会留下截断损坏的设置文件
	//（那会让用户的全部配置在下次启动时静默回退默认值）。
	return atomicfile.WriteFile(path, data, 0o644)
}
