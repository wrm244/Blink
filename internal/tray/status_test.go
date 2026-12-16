package tray

import (
	"strings"
	"testing"
	"time"

	"blink/internal/breakengine"
	"blink/internal/config"
)

func newTestManager(lang string) *Manager {
	m := &Manager{}
	m.lang.Store(lang)
	return m
}

func TestFormatStatusPhases(t *testing.T) {
	m := newTestManager("zh-CN")
	tests := []struct {
		name        string
		st          breakengine.State
		wantLabel   string
		wantTooltip string
	}{
		{
			name:        "focusing",
			st:          breakengine.State{Phase: breakengine.PhaseFocusing, RemainingSec: 65},
			wantLabel:   "1:05",
			wantTooltip: "Blink · 专注中，距下次休息 1:05",
		},
		{
			name:        "prebreak",
			st:          breakengine.State{Phase: breakengine.PhasePreBreak, RemainingSec: 20},
			wantLabel:   "0:20",
			wantTooltip: "Blink · 0:20 后开始休息",
		},
		{
			name:        "short break",
			st:          breakengine.State{Phase: breakengine.PhaseShortBreak, RemainingSec: 20},
			wantLabel:   "0:20",
			wantTooltip: "Blink · 短休息，剩余 0:20",
		},
		{
			name:        "long break",
			st:          breakengine.State{Phase: breakengine.PhaseLongBreak, RemainingSec: 300},
			wantLabel:   "5:00",
			wantTooltip: "Blink · 长休息，剩余 5:00",
		},
		{
			name:        "manual pause",
			st:          breakengine.State{Phase: breakengine.PhaseFocusing, RemainingSec: 42, Paused: true},
			wantLabel:   "⏸",
			wantTooltip: "Blink · 暂停 / 继续 · 0:42",
		},
		{
			name:        "idle",
			st:          breakengine.State{Phase: breakengine.PhaseIdle, RemainingSec: 1200},
			wantLabel:   "⏸",
			wantTooltip: "Blink · 空闲 · 20:00",
		},
		{
			name:        "auto paused meeting",
			st:          breakengine.State{Phase: breakengine.PhaseFocusing, RemainingSec: 10, Paused: true, AutoPaused: true, Meeting: true},
			wantLabel:   "⏸",
			wantTooltip: "Blink · 会议/通话中，计时已暂停 · 0:10",
		},
		{
			name:        "auto paused media",
			st:          breakengine.State{Phase: breakengine.PhaseFocusing, RemainingSec: 10, Paused: true, AutoPaused: true, MediaPlaying: true},
			wantLabel:   "⏸",
			wantTooltip: "Blink · 媒体播放中，计时已暂停 · 0:10",
		},
		{
			name:        "schedule inactive",
			st:          breakengine.State{Phase: breakengine.PhaseInactive},
			wantLabel:   "Blink",
			wantTooltip: "Blink · 非工作时段",
		},
		{
			name:        "not started",
			st:          breakengine.State{},
			wantLabel:   "Blink",
			wantTooltip: "Blink",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			label, tooltip := m.formatStatus(tc.st)
			if label != tc.wantLabel || tooltip != tc.wantTooltip {
				t.Fatalf("formatStatus() = (%q, %q), want (%q, %q)",
					label, tooltip, tc.wantLabel, tc.wantTooltip)
			}
		})
	}
}

func TestFormatStatusEnglish(t *testing.T) {
	m := newTestManager("en")
	label, tooltip := m.formatStatus(breakengine.State{
		Phase:        breakengine.PhaseFocusing,
		RemainingSec: 90,
	})
	if label != "1:30" {
		t.Fatalf("label = %q, want 1:30", label)
	}
	if tooltip != "Blink · focusing, next break in 1:30" {
		t.Fatalf("tooltip = %q", tooltip)
	}

	label, tooltip = m.formatStatus(breakengine.State{Phase: breakengine.PhaseInactive})
	if label != "Blink" || tooltip != "Blink · Outside work hours" {
		t.Fatalf("inactive status = (%q, %q)", label, tooltip)
	}
}

func TestSetLanguageWithoutMenu(t *testing.T) {
	m := newTestManager("zh-CN")
	m.SetLanguage("en")
	if got := m.langString(); got != "en" {
		t.Fatalf("lang = %q, want en", got)
	}
	if got := m.tr("quit"); got != "Quit Blink" {
		t.Fatalf("tr(quit) = %q", got)
	}
	// 不支持的显式语言（空串=跟随系统）会解析成受支持语言，绝不留下未知值。
	m.SetLanguage("fr")
	if got := m.langString(); got != "zh-CN" && got != "en" {
		t.Fatalf("resolved lang = %q, want supported locale", got)
	}
}

func TestTrFallback(t *testing.T) {
	m := newTestManager("xx")
	if got := m.tr("quit"); got != "Quit Blink" {
		t.Fatalf("tr(quit) fallback = %q, want English", got)
	}
}

func TestSetLanguageRefreshesStatusText(t *testing.T) {
	s := config.Default()
	s.SoundEnabled = false
	s.PauseOnMeeting = false
	s.PauseOnMedia = false
	e := breakengine.New(s)
	e.Start()
	defer e.Stop()

	m := newTestManager("zh-CN")
	m.engine = e
	m.updateStatus(e.GetState())
	m.statusMu.Lock()
	zhTip := m.lastTooltip
	m.statusMu.Unlock()
	if !strings.Contains(zhTip, "专注中") {
		t.Fatalf("初始中文 tooltip = %q", zhTip)
	}

	// 切换到英文后，即使没有新的 tick，状态文本也应立即变为英文。
	m.SetLanguage("en")
	m.statusMu.Lock()
	enTip := m.lastTooltip
	m.statusMu.Unlock()
	if !strings.Contains(enTip, "focusing") {
		t.Fatalf("切换英文后 tooltip = %q，应包含 focusing", enTip)
	}
	if enTip == zhTip {
		t.Fatalf("切换语言后 tooltip 未刷新：%q", enTip)
	}
}

func TestFmtDuration(t *testing.T) {
	tests := []struct {
		sec  int
		want string
	}{
		{-5, "0:00"},
		{0, "0:00"},
		{59, "0:59"},
		{60, "1:00"},
		{61, "1:01"},
		{1259, "20:59"},
		{3600, "60:00"},
	}
	for _, tc := range tests {
		got := fmtDuration(time.Duration(tc.sec) * time.Second)
		if got != tc.want {
			t.Errorf("fmtDuration(%ds) = %q, want %q", tc.sec, got, tc.want)
		}
	}
}
