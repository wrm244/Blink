package tray

import (
	"fmt"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"blink/internal/breakengine"
)

// InitStatus 订阅引擎的 blink:tick 事件，在状态文本变化时更新
// 状态项标签、托盘标签和工具提示。
//
// 用事件驱动取代每秒轮询 GetState()：引擎每次 tick / 阶段切换都会 emit，
// 倒计时变化天然逐秒驱动这里；暂停、空闲等状态不变时不更新，避免了
// 轮询带来的不必要锁竞争与无变化时的重复 UI 调用。
//
// 必须在 goroutine 上执行：updateTrayState 会调用 tray.SetLabel /
// SetTooltip，它们内部 InvokeSync 回主线程，从主线程调用会自锁。
// 注册完监听后本函数即可返回——事件监听器由 app 持有并异步分发。
func (m *Manager) InitStatus() {
	if m.app == nil || m.engine == nil {
		return
	}
	_ = m.app.Event.On("blink:tick", func(ev *application.CustomEvent) {
		st, ok := ev.Data.(breakengine.State)
		if !ok {
			return
		}
		m.updateStatus(st)
	})
	// 启动时先以当前状态渲染一次，避免托盘一直显示默认 "Blink"。
	m.updateStatus(m.engine.GetState())
}

// updateStatus 在状态文本变化时更新托盘的三处显示。
// tooltip 与 statusItem（菜单首项）共享同一文本，由同一缓存判断驱动，
// 避免重复计算与无变化的无效重绘。
func (m *Manager) updateStatus(st breakengine.State) {
	m.applyStatus(st)
}

// applyStatus 计算当前语言下的状态文本，并在文本变化时更新托盘显示。
// 整个"计算 + 比较 + 应用"在 statusMu 内完成，避免语言切换与并发 tick
// 事件交错时，用旧语言计算出的文本覆盖新语言结果。
func (m *Manager) applyStatus(st breakengine.State) {
	m.statusMu.Lock()
	defer m.statusMu.Unlock()
	label, tooltip := m.formatStatus(st)
	if label == m.lastLabel && tooltip == m.lastTooltip {
		return
	}
	m.lastLabel, m.lastTooltip = label, tooltip
	if m.tray != nil {
		m.tray.SetLabel(label)
		m.tray.SetTooltip(tooltip)
	}
	if m.statusItem != nil {
		m.statusItem.SetLabel(tooltip)
	}
}

// formatStatus 根据引擎状态生成托盘标签和工具提示。
func (m *Manager) formatStatus(st breakengine.State) (label, tooltip string) {
	// 工作时间表外：引擎仍在运行（等待下一时段），但不计时。
	if st.Phase == breakengine.PhaseInactive {
		return "Blink", "Blink · " + m.tr("statusScheduleOff")
	}
	// 暂停优先：倒计时冻结，继续显示剩余时间会误导（看起来还在走）。
	// 空闲（PhaseIdle）本质是自动暂停，同样显示暂停态。
	if st.Paused || st.Phase == breakengine.PhaseIdle {
		rem := time.Duration(st.RemainingSec) * time.Second
		label := "⏸"
		tip := m.tr("pauseResume")
		switch {
		case st.Phase == breakengine.PhaseIdle:
			tip = m.tr("statusIdle")
		case st.AutoPaused:
			if st.Meeting {
				tip = m.tr("statusAutoMeeting")
			} else if st.MediaPlaying {
				tip = m.tr("statusAutoMedia")
			} else {
				tip = m.tr("pauseResume")
			}
		}
		return label, "Blink · " + tip + " · " + fmtDuration(rem)
	}
	rem := time.Duration(st.RemainingSec) * time.Second
	switch st.Phase {
	case breakengine.PhaseFocusing, breakengine.PhasePreBreak,
		breakengine.PhaseShortBreak, breakengine.PhaseLongBreak:
		return fmtDuration(rem), "Blink · " + m.trStatus(st, rem)
	default:
		// 引擎未运行（如引导前）。
		return "Blink", "Blink"
	}
}

// trStatus 本地化各阶段的工具提示文本。
func (m *Manager) trStatus(st breakengine.State, rem time.Duration) string {
	switch st.Phase {
	case breakengine.PhaseFocusing:
		return m.sfmt("focusing", rem)
	case breakengine.PhasePreBreak:
		return m.sfmt("prebreak", rem)
	case breakengine.PhaseShortBreak:
		return m.sfmt("shortbreak", rem)
	case breakengine.PhaseLongBreak:
		return m.sfmt("longbreak", rem)
	default:
		return ""
	}
}

// 状态字符串，按语言分组。因为托盘在 webview i18n 之外运行，
// 字符串保存在这里。
var statusStrings = map[string]map[string]string{
	"zh-CN": {
		"focusing":   "专注中，距下次休息 %s",
		"prebreak":   "%s 后开始休息",
		"shortbreak": "短休息，剩余 %s",
		"longbreak":  "长休息，剩余 %s",
	},
	"en": {
		"focusing":   "focusing, next break in %s",
		"prebreak":   "break in %s",
		"shortbreak": "short break, %s remaining",
		"longbreak":  "long break, %s remaining",
	},
}

// sfmt 返回本地化的"阶段 · 剩余"字符串。
func (m *Manager) sfmt(phase string, rem time.Duration) string {
	if byLang, ok := statusStrings[m.langString()]; ok {
		if tpl, ok := byLang[phase]; ok {
			return fmt.Sprintf(tpl, fmtDuration(rem))
		}
	}
	if tpl, ok := statusStrings["en"][phase]; ok {
		return fmt.Sprintf(tpl, fmtDuration(rem))
	}
	return fmtDuration(rem)
}

// fmtDuration 将时长格式化为 M:SS 形式。
func fmtDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	d = d.Round(time.Second)
	m := int(d.Minutes())
	s := int(d.Seconds()) % 60
	return fmt.Sprintf("%d:%02d", m, s)
}
