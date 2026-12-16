package breakengine

import (
	"log"
	"time"
)

// ---- 时长计算 ----

// focusDur 返回当前专注周期的时长。
func (e *Engine) focusDur() time.Duration {
	return time.Duration(e.settings.FocusDurationMin) * time.Minute
}

// shortDur 返回短休息的时长。
func (e *Engine) shortDur() time.Duration {
	return time.Duration(e.settings.ShortBreakDurationSec) * time.Second
}

// longDur 返回长休息的时长。
func (e *Engine) longDur() time.Duration {
	return time.Duration(e.settings.LongBreakDurationMin) * time.Minute
}

// preDur 返回休息前提醒的时长。
func (e *Engine) preDur() time.Duration {
	return time.Duration(e.settings.PreBreakWarningSec) * time.Second
}

// shouldLong 报告是否应该进入长休息。
func (e *Engine) shouldLong() bool {
	return e.settings.EnableLongBreaks && e.breaksDone >= e.settings.LongBreakInterval
}

// ---- 阶段切换（调用者持有 e.mu） ----

// setPhase 设置当前阶段、总时长和结束时间，并清除暂停状态。
func (e *Engine) setPhase(p Phase, dur time.Duration) {
	// 只采样一次时钟：阶段开始与阶段结束是同一起点加一个偏移，
	// 不是两个独立的时间点。分两次 time.Now() 会让
	// phaseEnd-phaseStart 差出中间那几个微秒，而 recordFocus /
	// recordBreak 正是用 time.Since(phaseStart) 计算实际时长的，
	// 偏差会直接渗进统计。
	now := time.Now()
	e.phase = p
	e.total = dur
	e.phaseStart = now
	e.phaseEnd = now.Add(dur)
	e.paused = false
	e.autoPaused = false
	e.pausedRemaining = 0
	// 新阶段开始，清零暂停累计（上一阶段的暂停不影响本阶段统计）。
	e.pausedAccum = 0
}

// startFocus 开始一个新的专注周期，隐藏通知和遮罩窗口。
func (e *Engine) startFocus() {
	// 如果当前仍在专注阶段（被 Reset/PostponeBreak/休眠等提前打断），
	// 先记录已专注的时长，否则这部分时间会丢失。
	if e.phase == PhaseFocusing && !e.phaseStart.IsZero() {
		e.recordFocus()
	}
	// 新专注周期意味着旧阶段检测到的会议/媒体边沿已经过期。清空标志后，
	// 若用户仍在会议/媒体中，下一轮探测会重新形成边沿并自动暂停。
	e.resetExternalState()
	// 新专注周期也不再是空闲状态。入参路径不都是"已清过 idle"：
	// PostponeBreak、检测到休眠间隔、以及 Resume 之外的直接调用
	// 都可能从 PhaseIdle 进来，那里 idle 仍为 true。若不清掉，快照会
	// 出现 phase=focusing 且 idle=true 的自相矛盾状态（至少在下一个
	// 5s 空闲轮询之前），托盘据此显示"已暂停"、前端也不敢推进进度条。
	e.idle = false
	e.setPhase(PhaseFocusing, e.focusDur())
	e.hideNotice()
	e.hideOverlays()
	e.emit()
}

// startPreBreak 开始休息前提醒阶段，显示通知窗口。
// 专注阶段在此结束：记录实际专注时长到统计。
func (e *Engine) startPreBreak() {
	e.recordFocus()
	dur := e.preDur()
	// 若剩余专注时间不足提醒时长（典型场景：专注已接近尾声时用户
	// 把提醒时长调大），提醒阶段按剩余时间走，避免休息被额外推迟——
	// 否则 setPhase 会把提醒阶段固定为完整的 preDur，休息反而更晚开始。
	if rem := time.Until(e.phaseEnd); rem > 0 && rem < dur {
		dur = rem
	}
	e.setPhase(PhasePreBreak, dur)
	e.showNotice()
	if e.settings.SoundEnabled {
		e.playSoundEffect(soundPreBreak)
	}
	e.emit()
}

// startBreak 开始一次休息（短休息或长休息），显示全屏遮罩。
func (e *Engine) startBreak() {
	// 手动"立即休息"会从 PhaseFocusing 直接进入 startBreak（跳过预提醒），
	// 此时专注还没被 startPreBreak 记录，需要在此补记。
	// 从 PhasePreBreak 进入时专注已在 startPreBreak 记录过，不重复。
	if e.phase == PhaseFocusing {
		e.recordFocus()
	}
	long := e.shouldLong()
	dur := e.shortDur()
	phase := PhaseShortBreak
	if long {
		dur = e.longDur()
		phase = PhaseLongBreak
	}
	e.setPhase(phase, dur)
	log.Printf("blink/breakengine: 休息开始：阶段=%s 时长=%s（长休息=%v, 已完成短休息=%d）", phase, dur, long, e.breaksDone)
	e.hideNotice()
	e.showOverlays()
	e.emit()
}

// endBreak 结束当前休息，更新计数器并重新开始专注周期。
func (e *Engine) endBreak() {
	ended := e.phase
	if ended.IsBreak() {
		// 休息阶段结束：记录实际休息时长到统计。被跳过的休息仍记录
		//（用户确实休息了一段时间），但休眠打断的休息不记录（见 detectSleepGap）。
		if !e.phaseStart.IsZero() {
			e.recordBreak(ended == PhaseLongBreak)
		}
		switch ended {
		case PhaseLongBreak:
			e.breaksDone = 0
		case PhaseShortBreak:
			e.breaksDone++
		}
		log.Printf("blink/breakengine: 休息结束：阶段=%s 已完成短休息=%d，重新开始专注", ended, e.breaksDone)
		if e.settings.SoundEnabled {
			e.playSoundEffect(soundBreakEnd)
		}
	} else if ended == PhasePreBreak {
		// SkipBreak/PostponeBreak 取消的是休息前提醒，休息从未开始：
		// 不计入休息统计/次数，也不播放"休息结束"提示音。
		log.Printf("blink/breakengine: 取消休息前提醒，重新开始专注")
	}
	e.startFocus()
}

// recordFocus 将刚结束的专注周期时长记录到统计。
// 实际专注时长 = 墙钟跨度 - 暂停累计。如果当前正暂停（被跳过时不会，
// 但防御性处理），把进行中的暂停也算进去。
func (e *Engine) recordFocus() {
	if e.statsStore == nil {
		return
	}
	elapsed := time.Since(e.phaseStart)
	paused := e.pausedAccum
	if e.paused && !e.pausedAt.IsZero() {
		paused += time.Since(e.pausedAt)
	}
	if paused > elapsed {
		paused = elapsed
	}
	e.statsStore.AddFocus(time.Now(), int((elapsed-paused)/time.Second))
}

// recordBreak 将刚结束的休息时长记录到统计。
// 实际休息时长 = 墙钟跨度 - 暂停累计。
func (e *Engine) recordBreak(isLong bool) {
	if e.statsStore == nil {
		return
	}
	elapsed := time.Since(e.phaseStart)
	paused := e.pausedAccum
	if e.paused && !e.pausedAt.IsZero() {
		paused += time.Since(e.pausedAt)
	}
	if paused > elapsed {
		paused = elapsed
	}
	e.statsStore.AddBreak(time.Now(), int((elapsed-paused)/time.Second), isLong)
}

// ---- tick 推进逻辑（调用者持有 e.mu） ----

// tick 每秒推进状态机一次。调用者持有 e.mu。
func (e *Engine) tick(now time.Time) {
	if e.paused {
		// 工作时间表优先于暂停：即使处于暂停状态，到了下班时间也必须
		// 退出计时（进入 PhaseInactive），否则第二天不会自动开始。
		if e.applySchedule(now) {
			e.lastTick = now
			return
		}
		// 暂停时保持 lastTick 新鲜，这样长时间暂停不会在下次活动 tick 时
		// 被误判为系统休眠（否则会重置专注周期并丢失用户的 Resume）。
		// 仍然 emit：状态虽冻结（remaining 恒定），但依赖 tick 事件的
		// 下游（托盘状态、休息前提醒窗口的本地时钟）需要感知"仍处于暂停"，
		// 否则它们会各自继续递减/显示过期状态。
		e.lastTick = now
		e.emit()
		return
	}

	// 检测系统休眠必须先于工作时间表切换：若休眠期间跨过了下班时间，
	// 先 applySchedule 会用含休眠时长的墙钟结算专注统计，把整夜睡眠
	// 当成专注小时数。detectSleepGap 会先结算休眠前的专注并重置周期，
	// 之后再由 applySchedule 决定是否因当前不在时段内进入 inactive。
	if e.phase != PhaseInactive && e.detectSleepGap(now) {
		e.applySchedule(now)
		return
	}

	// 工作时间表优先于空闲/阶段推进：即使处于空闲状态，到了下班时间
	// 也必须退出计时（进入 PhaseInactive），否则第二天不会自动开始。
	if e.applySchedule(now) {
		e.lastTick = now
		return
	}

	// 空闲处理只影响专注周期：用户离开时专注倒计时保持在满值，
	// 回来后获得一个新的完整周期。idleLoop 负责从 focus -> PhaseIdle
	// 的切换，并在切换时 emit，所以这里每秒不需要做什么。
	if e.phase == PhaseIdle {
		return
	}

	if e.phaseEnd.IsZero() {
		return
	}

	e.advancePhase(now)
}

// detectSleepGap 检测系统休眠（两次 tick 间隔过大），并在检测到时
// 重置状态。返回 true 表示已处理（调用方应跳过后续逻辑）。
func (e *Engine) detectSleepGap(now time.Time) bool {
	gap := now.Sub(e.lastTick)
	e.lastTick = now
	if gap <= sleepGap {
		return false
	}
	log.Printf("blink/breakengine: 检测到休眠间隔：gap=%s > sleepGap=%s，重置阶段=%s", gap, sleepGap, e.phase)
	// 专注中被休眠打断：把 phaseStart 向后平移 gap，使随后的 recordFocus
	// 只结算休眠前真正专注的时段（到 lastTick 为止），不把休眠间隔算进
	// 专注统计。
	if e.phase == PhaseFocusing && !e.phaseStart.IsZero() {
		e.phaseStart = e.phaseStart.Add(gap)
	}
	// 无论处于哪个阶段（专注或休息中），休眠唤醒后都重新开始专注周期。
	// 特别注意：休息中休眠时不调用 endBreak——那会播放"休息结束"提示音，
	// 并把一次没经历完的休息计入已完成次数。打断的休息不应被"结算"。
	e.startFocus()
	return true
}

// advancePhase 根据当前阶段和剩余时间推进状态机。调用者持有 e.mu。
func (e *Engine) advancePhase(now time.Time) {
	remaining := e.phaseEnd.Sub(now)
	switch e.phase {
	case PhaseFocusing:
		// 先判到期，再判预告窗口。顺序不能反：remaining<=0 时
		// "remaining <= preDur()" 同样成立，把预告判断放前面会吞掉
		// 到期分支——于是专注已经归零时引擎不去休息，反而插入一个
		// 完整的预告阶段，把休息又往后推了 preDur 秒。
		if remaining <= 0 {
			e.startBreak()
		} else if e.preDur() > 0 && remaining <= e.preDur() {
			e.startPreBreak()
		} else {
			e.emit()
		}
	case PhasePreBreak:
		if remaining <= 0 {
			e.startBreak()
		} else {
			e.emit()
		}
	case PhaseShortBreak, PhaseLongBreak:
		if remaining <= 0 {
			e.endBreak()
		} else {
			e.emit()
		}
	default:
		e.emit()
	}
}
