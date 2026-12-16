package breakengine

import (
	"log"
	"time"
)

// ---- 工作时间表自动开关 ----
//
// 启用工作时间表后，引擎保持运行，但只在设置的每日时间段内计时：
// 时段内自动进入专注周期，时段结束后进入 PhaseInactive（隐藏窗口、
// 不计时），第二天的时段开始时再自动开始新的专注周期。
//
// 判断随主循环每秒 tick 执行（applySchedule），因此跨夜时段、休眠后
// 醒来、修改设置都能在一秒内生效，不需要额外的调度 goroutine。

// applySchedule 按当前时间推进工作时间表状态。调用者持有 e.mu。
// 返回值 true 表示本次 tick 已由工作时间表处理完毕，调用方不应再推进
// 阶段（PhaseInactive 期间或刚完成时段开始/结束的切换）。
func (e *Engine) applySchedule(now time.Time) bool {
	if !e.settings.ScheduleEnabled {
		// 时段关闭后若仍停留在 PhaseInactive，恢复为正在进行的专注周期。
		if e.phase == PhaseInactive {
			log.Printf("blink/breakengine: 已关闭工作时间表，恢复专注计时")
			e.startFocus()
			return true
		}
		return false
	}

	if e.settings.InSchedule(now) {
		if e.phase == PhaseInactive {
			log.Printf("blink/breakengine: 进入工作时间段，自动开始专注计时")
			e.startFocus()
			return true
		}
		return false
	}

	// 不在时段内：首次进入时收尾当前周期并切到 PhaseInactive，之后
	// 静默等待时段开始。
	if e.phase != PhaseInactive {
		e.enterScheduleInactive()
	}
	return true
}

// enterScheduleInactive 结束当前计时并进入 PhaseInactive。调用者持有 e.mu。
func (e *Engine) enterScheduleInactive() {
	if e.phase == PhaseFocusing && !e.phaseStart.IsZero() {
		e.recordFocus()
	} else if e.phase.IsBreak() && !e.phaseStart.IsZero() {
		e.recordBreak(e.phase == PhaseLongBreak)
	}
	// 新的工作日从零开始计长休息次数（与 Reset 的语义一致）。
	e.breaksDone = 0
	e.resetExternalState()
	e.idle = false
	e.setPhase(PhaseInactive, 0)
	log.Printf("blink/breakengine: 已离开工作时间段，自动停止专注计时")
	e.hideNotice()
	e.hideOverlays()
	e.emit()
}
