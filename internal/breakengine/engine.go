// Package breakengine 包含 Blink 的核心计时状态机：
// 在专注（focus）→ 休息前提醒（pre-break）→ 短休息/长休息之间循环，
// 用户空闲时自动暂停，系统休眠后恢复，并驱动全屏休息遮罩窗口。
package breakengine

import (
	"log"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"blink/internal/config"
	"blink/internal/platform"
	"blink/internal/stats"
)

const (
	eventTick = "blink:tick"

	// 内置 macOS 系统音效：休息结束时播放柔和提示音，
	// 休息前提醒出现时播放轻柔的滴答声。
	soundBreakEnd = "Glass"
	soundPreBreak = "Tink"

	tickInterval      = 1 * time.Second // 每秒滴答一次
	idleCheckInterval = 5 * time.Second // 每 5 秒检查一次空闲状态
	// sleepGap：如果两次 tick 之间间隔超过此值，说明机器可能休眠了；
	// 与其触发一个过期的休息，不如重置专注周期。
	sleepGap = 5 * time.Second
)

// Engine 是休息提醒的状态机。它是并发安全的：
// 每个导出方法都获取互斥锁，后台 ticker 是唯一的其它写入者。
type Engine struct {
	mu       sync.Mutex
	settings config.Settings

	phase    Phase
	phaseEnd time.Time // 当前阶段的绝对结束时间
	total    time.Duration

	// breaksDone 记录自上次长休息以来完成的短休息次数。
	breaksDone int

	idle   bool
	paused bool
	// autoPaused 标记当前暂停是否由会议/媒体检测自动触发。
	// 为 true 时条件消失会自动恢复；用户手动 Pause 时它为 false。
	autoPaused bool
	// meeting/media 记录最近一次外部检测的结果，用于边沿检测
	// （条件从不活跃变为活跃时触发自动暂停）。
	meeting bool
	media   bool
	// pausedRemaining 让 Pause/Resume 在不依赖时钟运行的情况下冻结倒计时。
	pausedRemaining time.Duration
	// pausedAccum 累计当前阶段内处于暂停的总时长，用于从统计的
	// 实际专注时长中扣除暂停部分。setPhase 时清零。
	pausedAccum time.Duration
	// pausedAt 记录本次暂停开始的时刻，Resume 时累加到 pausedAccum。
	pausedAt time.Time

	// lastTick 用于检测系统休眠（突然出现的大间隔）。
	lastTick time.Time

	// statsStore 记录每日专注/休息时长，供前端日历统计读取。
	// 可能为 nil（未启用统计时），所有记录方法对 nil 安全。
	statsStore *stats.Store
	// phaseStart 记录当前阶段的开始时刻，用于在阶段结束时
	// 计算实际持续时长并累加到统计。setPhase 每次切换都会刷新它。
	phaseStart time.Time

	// app 是 Wails 应用实例，在 Start 时取得；遮罩/通知窗口的句柄
	// 不放在这里——它们由 windowLoop 独占（见 windows.go 的 windowState）。
	app *application.App

	// audioProbe 是会议/媒体检测的探针实现。以字段而非直接调用
	// platform.AudioActivity 的形式存在，是为了让单测能替换掉真正的
	// CGo 探针（那会去遍历系统音频进程），从而断言"什么时候该查、
	// 什么时候不该查"而无需触碰系统状态。
	audioProbe func() (meeting, media bool)

	// playSound 是可替换的音效播放函数（默认 platform.PlaySound），
	// 让单测能在不出声的情况下断言是否触发了提示音。
	playSound func(name string)

	// lastEmitted 是上一次真正投递出去的状态快照，emit 据此跳过
	// 内容完全相同的重复事件。
	lastEmitted State
	// emitCount 累计真正投递的 tick 事件次数。emit 的去重逻辑必须
	// 可观测，否则"少发事件"和"发错事件"在测试里长得一样；
	// 生产代码不读取它。
	emitCount int

	// wants 是状态机对"当前屏幕上应该有什么窗口"的期望，由 mu 保护，
	// 只有状态机的各个阶段会写它（见 windows.go 的 publishWants）。
	wants winWants

	stopCh  chan struct{}
	winCh   chan winWants
	started bool
	// generation 在每次 Start 时递增，供后台循环确认自己仍属于当前这一代。
	// Stop→Start 可能在旧循环选出 stopCh 分支之前就完成，仅检查 started
	// 无法阻止旧循环在新一代运行期间继续 tick/idle 推进（旧循环即使
	// 选中的是 ticker 分支，stopCh 已关闭但 select 随机）。携带代际令牌
	// 让旧循环立即失效。
	generation uint64
}

// New 根据给定设置创建引擎。
func New(s config.Settings) *Engine {
	return &Engine{
		settings:   s.Clone(),
		audioProbe: platform.AudioActivity,
		playSound:  platform.PlaySound,
	}
}

// activeLocked 报告调用者是否仍有权推进状态机。gen 为 0 表示直接调用的
// 同步测试路径（不经过后台循环），此时只要求引擎处于启动态。
func (e *Engine) activeLocked(gen uint64) bool {
	return e.started && (gen == 0 || e.generation == gen)
}

// playSoundEffect 播放音效；测试注入为空时回退到平台实现。
func (e *Engine) playSoundEffect(name string) {
	if e.playSound != nil {
		e.playSound(name)
		return
	}
	platform.PlaySound(name)
}

// SetStatsStore 注入统计存储。必须在 Start 之前调用。
// 传入 nil 则禁用统计记录（记录方法对 nil 安全）。
func (e *Engine) SetStatsStore(store *stats.Store) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.statsStore = store
}

// Start 启动后台 ticker 和空闲检测器。该方法是幂等的，
// 因此从服务的 ServiceStartup 钩子中调用是安全的。
func (e *Engine) Start() {
	e.mu.Lock()
	if e.started {
		e.mu.Unlock()
		return
	}
	e.started = true
	e.generation++
	gen := e.generation
	// stopCh / winCh 属于"这一代"后台循环。必须以参数形式交给下面
	// 启动的 goroutine，而不是让它们回头去读 e.stopCh / e.winCh 字段：
	// Stop() 关闭的只是当前这一代的 channel，而 Start() 会立刻换上新的。
	// 若 goroutine 读的是字段，那么 Stop→Start 之后回到 select 的旧循环
	// 读到的会是新一代（未关闭）的 channel，于是永远等下去——同一个引擎
	// 从此有两套循环在驱动状态机（tick 翻倍、探测翻倍、emit 翻倍），
	// 且因为"停止后再开始"通常是最后一次 Start，僵尸循环会活到进程退出。
	stopCh := make(chan struct{})
	// 容量 1 就够：投递的是"期望状态"而非命令队列，新期望总是覆盖
	// 尚未消费的旧期望（见 windows.go 的 publishWants）。
	winCh := make(chan winWants, 1)
	e.stopCh = stopCh
	e.winCh = winCh
	app := application.Get()
	e.app = app
	now := time.Now()
	e.lastTick = now
	// 清零去重缓存：引擎重启后的第一次 emit 必须真正投递出去，
	// 否则若新状态恰好等于停止前那次快照，前端就收不到这次重启。
	e.lastEmitted = State{}
	// startFocus 会同时清除会议/媒体检测的旧边沿状态，确保重启期间
	// 条件仍活跃时首轮探测能重新触发自动暂停。
	// 若启用工作时间表且当前不在时段内，则直接进入 PhaseInactive，
	// 由每秒 tick 在时段开始时再启动专注周期。
	if e.settings.ScheduleEnabled && !e.settings.InSchedule(now) {
		e.resetExternalState()
		e.idle = false
		e.setPhase(PhaseInactive, 0)
		e.hideNotice()
		e.hideOverlays()
		e.emit()
	} else {
		e.startFocus()
	}
	e.mu.Unlock()

	go e.loop(stopCh, gen)
	go e.idleLoop(stopCh, gen)
	go e.windowLoop(stopCh, winCh, app)
}

// IsStarted 报告引擎的后台 ticker 是否正在运行。
func (e *Engine) IsStarted() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.started
}

// Stop 停止后台 goroutine。可以通过 Start 重新启动。
func (e *Engine) Stop() {
	e.mu.Lock()
	if !e.started {
		e.mu.Unlock()
		return
	}
	e.started = false
	// 先把"什么都不该显示"的期望投递出去，这样 windowLoop 在退出前
	// 必定能看到它（参见 windowLoop 的 stopCh 分支），否则 windowLoop
	// 可能在撤掉窗口前就返回，导致遮罩残留并挡住整个屏幕。
	e.hideNotice()
	e.hideOverlays()
	close(e.stopCh)
	e.mu.Unlock()
}

// ---- 状态快照 ----

// state 生成当前引擎状态的快照。调用者需持有互斥锁。
func (e *Engine) state() State {
	st := State{Phase: e.phase, Idle: e.idle, Paused: e.paused, AutoPaused: e.autoPaused, Meeting: e.meeting, MediaPlaying: e.media, ShortBreakCount: e.breaksDone}
	if e.settings.EnableLongBreaks {
		st.BreaksUntilLong = e.settings.LongBreakInterval - e.breaksDone
		if st.BreaksUntilLong < 0 {
			st.BreaksUntilLong = 0
		}
	}
	total := e.total
	remaining := total
	// 空闲和暂停阶段冻结倒计时：跳过 phaseEnd 查询，
	// 让 remaining 保持在 total。工作时间表外总量为 0。
	if !e.phaseEnd.IsZero() && e.phase != PhaseIdle && e.phase != PhaseInactive {
		remaining = time.Until(e.phaseEnd)
	}
	if e.paused {
		remaining = e.pausedRemaining
	}
	if remaining < 0 {
		remaining = 0
	}
	st.TotalSec = int(total / time.Second)
	st.RemainingSec = int(remaining / time.Second)
	return st
}

// emit 向前端发送 tick 事件。调用者需持有互斥锁。
//
// 内容与上次完全相同时跳过投递。暂停、空闲这类冻结状态下每秒算出的
// 快照一模一样，逐秒投递只是让 Go 侧多做一次 JSON 序列化、让事件总线
// 多广播一轮、让每个 webview 多赋一组相同的值。所有下游都不依赖这些
// 重复事件：托盘自带变更检测，提醒窗口走本地时钟，遮罩与设置页把值
// 直接交给 Vue 的响应式系统（值未变即不重渲染）。
func (e *Engine) emit() {
	st := e.state()
	if st == e.lastEmitted {
		return
	}
	e.lastEmitted = st
	e.emitCount++
	// emit 的所有调用点都持有 e.mu，因此这里直接读 e.app 是安全的
	// （写侧 Start 同样在锁内）。
	a := e.app
	if a == nil {
		return
	}
	a.Event.Emit(eventTick, st)
}

// loop 是每秒驱动一次的主循环，同时承担会议/媒体检测。
// stopCh 由 Start 传入并只对应本代循环，详见 Start 中的说明。
//
// 外部检测原本由独立的 externalSuspendLoop（同为 1 秒周期）承担，
// 合并进来有三个好处：少一个后台 goroutine；每秒只获取一次引擎锁
// （原本两个循环各抢一次，且相位随机）；以及确定执行次序——先检测
// 再推进，本轮检测出的自动暂停能立刻被这次 tick 看到，而不必等到
// 另一个 goroutine 的下一次唤醒。
func (e *Engine) loop(stopCh chan struct{}, gen uint64) {
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stopCh:
			return
		case now := <-ticker.C:
			e.tickOnceFor(now, gen)
		}
	}
}

// tickOnce 执行一个完整周期：会议/媒体检测 → 状态机推进（tick 内部会
// 投递事件）。gen=0 供同步测试直接驱动，不校验后台代际。
//
// 单独抽成方法而不是内联在 loop 里，是为了让"探测期间不得持有引擎锁"
// 这类并发契约能被测试直接验证——否则测试只能去驱动真实的 ticker。
func (e *Engine) tickOnce(now time.Time) {
	e.tickOnceFor(now, 0)
}

func (e *Engine) tickOnceFor(now time.Time, gen uint64) {
	// 先短暂持锁读取阶段和探测开关：休息/空闲期间 applyExternalSuspend
	// 会整体丢弃探测结果（这两个阶段不更新检测标志，语义上探测了也白探），
	// 与其每秒白付一次 ~2ms 的 CGo 遍历，不如直接跳过——空闲一小时的
	// 机器就省下 3600 次无效探测。注意要在锁外读 phase 快照后再放锁，
	// 与 probeExternal 的"锁外探测、锁内应用"纪律一致。
	if !e.probeNeededFor(gen) {
		e.mu.Lock()
		// 见下面对 activeLocked 的说明。
		if e.activeLocked(gen) {
			e.tick(now)
		}
		e.mu.Unlock()
		return
	}
	// 探测在锁外完成（CGo 调用约 2ms，见 probeExternal 的说明），
	// 只把结果的应用与状态机推进留在临界区内。
	meeting, media, probed := e.probeExternal()
	e.mu.Lock()
	// 锁外的这段时间里 Stop()（或 Stop→Start 的新一代）可能已经执行完：
	// 它只等锁、不会等本轮循环收尾。若这里不确认自己仍属于当前代就继续
	// tick，那么落在阶段边界的这一次推进会 startBreak() →
	// publishWants({overlays:true})，而停止时 windowLoop 的 select 里 stopCh
	// 已关闭、winCh 又刚有值，两者随机选中——选中 winCh 就会弹出一个
	// ScreenSaver 级别的全屏遮罩。此后没有任何 goroutine 会撤掉它（本代
	// windowLoop 已退出，新的一代还没起来），用户只能强杀进程。
	// 旧代循环同理：新一代可能已启动自己的循环，旧代加入只会重复推进。
	if e.activeLocked(gen) {
		e.applyExternalResult(meeting, media, probed)
		e.tick(now)
	}
	e.mu.Unlock()
}

// probeNeeded 报告本轮是否值得执行音频探测。调用者不应持有锁。
func (e *Engine) probeNeeded() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.probeNeededLocked()
}

// probeNeededFor 在 probeNeeded 的基础上要求调用者仍是当前运行代。
func (e *Engine) probeNeededFor(gen uint64) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	// gen=0 是同步测试路径：保留旧契约，停止态也会执行探测（只是结果
	// 之后的 tick 会被 activeLocked 拦下），以便测试"停止时在途探测
	// 不会推动状态机"。后台循环（gen!=0）必须在探测前就确认自己仍属于
	// 当前代，旧代循环应立即失效，不再白做 CGo 探测。
	if gen != 0 && !e.activeLocked(gen) {
		return false
	}
	return e.probeNeededLocked()
}

// probeNeededLocked 实现 probeNeeded 的判定。调用者持有 e.mu。
// false 的情形：两个自动暂停开关都关闭（探测结果必然无效），或当前
// 处于休息/空闲阶段（探测结果会被 applyExternalSuspend 整体丢弃）。
// 休息/空闲期间条件发生变化没有意义——阶段结束后条件若仍活跃，会以
// "边沿"形式再次触发自动暂停（见 applyExternalSuspend 的说明）。
func (e *Engine) probeNeededLocked() bool {
	if !e.settings.PauseOnMeeting && !e.settings.PauseOnMedia {
		return false
	}
	return !e.phase.IsBreak() && e.phase != PhaseIdle && e.phase != PhaseInactive
}

// idleLoop 定期采样系统空闲时间，当用户不活动超过阈值时
// 标记引擎为空闲状态（保持/重置专注计时器）。活动恢复时
// 清除标记并开始新的专注周期。
func (e *Engine) idleLoop(stopCh chan struct{}, gen uint64) {
	ticker := time.NewTicker(idleCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			idle := time.Duration(platform.IdleSeconds()) * time.Second
			e.mu.Lock()
			// 与 tickOnce 同理：stopCh 已关闭、或 Stop→Start 已换代，而本
			// goroutine 已走到这一分支时，不能再改状态、投递窗口期望。
			if !e.activeLocked(gen) {
				e.mu.Unlock()
				return
			}
			threshold := time.Duration(e.settings.IdleThresholdMin) * time.Minute
			wasIdle := e.idle
			if idle >= threshold {
				e.enterIdle(threshold)
			} else {
				e.idle = false
				if wasIdle && e.phase == PhaseIdle {
					log.Printf("blink/breakengine: 活动恢复，重新开始专注周期")
					e.startFocus()
				}
			}
			e.mu.Unlock()
		}
	}
}

// enterIdle 将非休息阶段切换到 PhaseIdle。调用者持有 e.mu。
// 无论从专注还是预提醒进入，对外都必须报告一个完整的新专注周期；
// 特别是预提醒阶段的 total 只有几秒，若直接沿用会把空闲倒计时显示成
// 0:10 之类的错误值。休息和手动暂停不会被打断，只记录用户仍处于空闲。
func (e *Engine) enterIdle(threshold time.Duration) {
	if e.phase == PhaseInactive {
		return
	}
	e.idle = true
	if e.phase == PhaseIdle || e.phase.IsBreak() || e.paused {
		return
	}
	// 进入空闲前记录已专注的时长（预提醒阶段已在创建提醒时记录过）。
	if e.phase == PhaseFocusing && !e.phaseStart.IsZero() {
		e.recordFocus()
	}
	e.setPhase(PhaseIdle, e.focusDur())
	log.Printf("blink/breakengine: 空闲阈值达到（%s），专注计时器保持满值", threshold)
	e.hideNotice()
	e.hideOverlays()
	e.emit()
}
