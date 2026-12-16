package breakengine

import (
	"fmt"
	"testing"
	"time"

	"blink/internal/config"
)

func newScheduledEngine(start, end string) *Engine {
	s := config.Default()
	s.SoundEnabled = false
	s.ScheduleEnabled = true
	s.ScheduleRanges = []config.ScheduleRange{{Start: start, End: end}}
	return New(s)
}

func localClock(h, m int) time.Time {
	now := time.Now()
	return time.Date(now.Year(), now.Month(), now.Day(), h, m, 0, 0, now.Location())
}

// primeFocus 把引擎置于指定时刻正在专注的状态，避免真实时钟与测试
// 假时间不一致导致休眠检测或阶段到期分支干扰断言。
func primeFocus(e *Engine, now time.Time) {
	e.phase = PhaseFocusing
	e.total = e.focusDur()
	e.phaseStart = time.Now()
	e.phaseEnd = now.Add(e.focusDur())
	e.paused = false
	e.autoPaused = false
	e.idle = false
	e.lastTick = now.Add(-time.Second)
	e.wants = winWants{}
}

func TestScheduleOutsideWindowEntersInactive(t *testing.T) {
	e := newScheduledEngine("09:00", "18:00")
	now := localClock(19, 0)
	primeFocus(e, now)
	e.breaksDone = 2
	e.showNotice()
	e.showOverlays()

	e.tick(now)

	if e.phase != PhaseInactive {
		t.Fatalf("下班后阶段=%s，应为 inactive", e.phase)
	}
	if e.paused || e.idle {
		t.Fatalf("进入 inactive 后应清除暂停/空闲标志：paused=%v idle=%v", e.paused, e.idle)
	}
	if e.breaksDone != 0 {
		t.Fatalf("下班后长休息计数应清零，得到 %d", e.breaksDone)
	}
	if e.wants.overlays || e.wants.notice {
		t.Fatalf("进入 inactive 后应隐藏所有窗口：%+v", e.wants)
	}
	if !e.lastTick.Equal(now) {
		t.Fatalf("lastTick 未更新为当前 tick 时间：%v", e.lastTick)
	}
}

func TestScheduleOutsideWindowOverridesManualPause(t *testing.T) {
	e := newScheduledEngine("09:00", "18:00")
	now := localClock(18, 0)
	primeFocus(e, now)
	e.paused = true
	e.pausedRemaining = 5 * time.Minute
	e.pausedAt = now.Add(-time.Minute)

	e.tick(now)

	if e.phase != PhaseInactive {
		t.Fatalf("暂停状态下到下班时间应进入 inactive，得到 %s", e.phase)
	}
	if e.paused {
		t.Fatal("进入 inactive 后暂停标志应被清除")
	}
}

func TestScheduleOutsideWindowEndsBreak(t *testing.T) {
	e := newScheduledEngine("09:00", "18:00")
	e.lastTick = localClock(17, 59)
	e.startBreak()
	if e.phase != PhaseShortBreak || !e.wants.overlays {
		t.Fatalf("设置：应处于短休息并显示遮罩，phase=%s wants=%+v", e.phase, e.wants)
	}
	e.breaksDone = 1

	now := localClock(18, 0)
	e.lastTick = now.Add(-time.Second)
	e.tick(now)

	if e.phase != PhaseInactive {
		t.Fatalf("休息中到下班时间应进入 inactive，得到 %s", e.phase)
	}
	if e.wants.overlays || e.wants.notice {
		t.Fatalf("休息被工作时间表打断后应撤下遮罩/提醒：%+v", e.wants)
	}
	if e.breaksDone != 0 {
		t.Fatalf("新工作日应从零开始计长休息次数，得到 %d", e.breaksDone)
	}
}

func TestScheduleStartResumesFromInactive(t *testing.T) {
	e := newScheduledEngine("09:00", "18:00")
	now := localClock(9, 0)
	e.phase = PhaseInactive
	e.total = 0
	e.lastTick = now.Add(-time.Second)

	e.tick(now)

	if e.phase != PhaseFocusing {
		t.Fatalf("到达开始时间阶段=%s，应为 focusing", e.phase)
	}
	if e.paused {
		t.Fatal("新专注周期不应处于暂停状态")
	}
	if st := e.state(); !fullRemainingOK(st.RemainingSec, e) {
		t.Fatalf("新周期剩余=%d，应为完整专注时长 %d", st.RemainingSec, int(e.focusDur()/time.Second))
	}
}

func TestScheduleOvernightRange(t *testing.T) {
	e := newScheduledEngine("22:00", "06:00")

	// 深夜时段内：保持专注。
	late := localClock(23, 30)
	primeFocus(e, late)
	e.tick(late)
	if e.phase != PhaseFocusing {
		t.Fatalf("23:30 应在跨夜时段内保持 focusing，得到 %s", e.phase)
	}

	// 凌晨仍在时段内：非活动状态自动恢复专注。
	early := localClock(5, 30)
	e.phase = PhaseInactive
	e.lastTick = early.Add(-time.Second)
	e.tick(early)
	if e.phase != PhaseFocusing {
		t.Fatalf("05:30 应自动进入 focusing，得到 %s", e.phase)
	}

	// 到达结束时间：停止计时。
	atEnd := localClock(6, 0)
	primeFocus(e, atEnd)
	e.tick(atEnd)
	if e.phase != PhaseInactive {
		t.Fatalf("06:00 应进入 inactive，得到 %s", e.phase)
	}

	// 白天时段外：保持非活动。
	midday := localClock(12, 0)
	e.phase = PhaseInactive
	e.lastTick = midday.Add(-time.Second)
	e.tick(midday)
	if e.phase != PhaseInactive {
		t.Fatalf("12:00 应保持 inactive，得到 %s", e.phase)
	}
}

func TestScheduleDisabledResumesInactive(t *testing.T) {
	e := newTestEngine()
	e.settings.ScheduleEnabled = false
	e.phase = PhaseInactive
	now := localClock(12, 0)
	e.lastTick = now.Add(-time.Second)

	e.tick(now)

	if e.phase != PhaseFocusing {
		t.Fatalf("关闭工作时间表后应恢复 focusing，得到 %s", e.phase)
	}
}

func TestScheduleInactiveGuardsIdleProbeAndControls(t *testing.T) {
	e := newScheduledEngine("09:00", "18:00")
	e.settings.PauseOnMeeting = true
	e.settings.PauseOnMedia = true
	e.phase = PhaseInactive

	if e.probeNeeded() {
		t.Fatal("inactive 阶段不应执行会议/媒体探测")
	}

	e.mu.Lock()
	e.enterIdle(time.Minute)
	e.mu.Unlock()
	if e.phase != PhaseInactive || e.idle {
		t.Fatalf("enterIdle 不应改写 inactive：phase=%s idle=%v", e.phase, e.idle)
	}

	e.Pause()
	if e.paused || e.phase != PhaseInactive {
		t.Fatalf("inactive 阶段 Pause 应为空操作：paused=%v phase=%s", e.paused, e.phase)
	}
	e.Resume()
	if e.phase != PhaseInactive {
		t.Fatalf("inactive 阶段 Resume 不应开始专注：phase=%s", e.phase)
	}
	e.StartBreakNow()
	if e.phase != PhaseInactive {
		t.Fatalf("inactive 阶段 StartBreakNow 应为空操作：phase=%s", e.phase)
	}
	e.PostponeBreak()
	if e.phase != PhaseInactive {
		t.Fatalf("inactive 阶段 PostponeBreak 应为空操作：phase=%s", e.phase)
	}
	e.Reset()
	if e.phase != PhaseInactive || e.breaksDone != 0 {
		t.Fatalf("inactive 阶段 Reset 应保持非活动并清零计数：phase=%s breaksDone=%d", e.phase, e.breaksDone)
	}
}

func clockOf(t time.Time) string {
	return fmt.Sprintf("%02d:%02d", t.Hour(), t.Minute())
}

func TestStartRespectsSchedule(t *testing.T) {
	now := time.Now()
	clockOfT := clockOf

	t.Run("outside window starts inactive", func(t *testing.T) {
		s := config.Default()
		s.SoundEnabled = false
		s.ScheduleEnabled = true
		s.ScheduleRanges = []config.ScheduleRange{{Start: clockOfT(now.Add(2 * time.Hour)), End: clockOfT(now.Add(4 * time.Hour))}}
		e := New(s)
		e.Start()
		defer e.Stop()

		if st := e.GetState(); st.Phase != PhaseInactive {
			t.Fatalf("Start 在时段外应进入 inactive，得到 %s", st.Phase)
		}
	})

	t.Run("inside window starts focusing", func(t *testing.T) {
		s := config.Default()
		s.SoundEnabled = false
		s.ScheduleEnabled = true
		s.ScheduleRanges = []config.ScheduleRange{{Start: clockOfT(now.Add(-1 * time.Hour)), End: clockOfT(now.Add(1 * time.Hour))}}
		e := New(s)
		e.Start()
		defer e.Stop()

		if st := e.GetState(); st.Phase != PhaseFocusing {
			t.Fatalf("Start 在时段内应进入 focusing，得到 %s", st.Phase)
		}
	})
}

func TestScheduleMultipleRangesWithLunchGap(t *testing.T) {
	s := config.Default()
	s.SoundEnabled = false
	s.ScheduleEnabled = true
	s.ScheduleRanges = []config.ScheduleRange{
		{Start: "09:00", End: "12:00"},
		{Start: "13:00", End: "18:00"},
	}
	e := New(s)

	// 上午结束：进入 inactive。
	noon := localClock(12, 0)
	primeFocus(e, noon)
	e.tick(noon)
	if e.phase != PhaseInactive {
		t.Fatalf("12:00 午休开始应进入 inactive，得到 %s", e.phase)
	}

	// 午休期间保持 inactive。
	lunch := localClock(12, 30)
	e.lastTick = lunch.Add(-time.Second)
	e.tick(lunch)
	if e.phase != PhaseInactive {
		t.Fatalf("12:30 午休期间应保持 inactive，得到 %s", e.phase)
	}

	// 下午时段开始：自动恢复专注。
	afternoon := localClock(13, 0)
	e.lastTick = afternoon.Add(-time.Second)
	e.tick(afternoon)
	if e.phase != PhaseFocusing {
		t.Fatalf("13:00 下午时段开始应恢复 focusing，得到 %s", e.phase)
	}

	// 下午时段内保持专注，结束后停止。
	inside := localClock(17, 30)
	primeFocus(e, inside)
	e.tick(inside)
	if e.phase != PhaseFocusing {
		t.Fatalf("17:30 应保持 focusing，得到 %s", e.phase)
	}
	evening := localClock(18, 0)
	primeFocus(e, evening)
	e.tick(evening)
	if e.phase != PhaseInactive {
		t.Fatalf("18:00 应进入 inactive，得到 %s", e.phase)
	}
}
