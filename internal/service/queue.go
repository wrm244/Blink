package service

import "sync"

// latestQueue 串行执行后台副作用，并且只保留最新一份待处理任务。
//
// SaveSettings / CompleteOnboarding 需要触发快捷键重绑、托盘语言切换、
// 开机自启同步等可能阻塞或调度到主线程的操作，不能阻塞绑定调用本身。
// 早期实现每次调用直接 `go func(){...}`：连续快速保存（或引导完成紧接
// 保存）会产生多个并发 goroutine，执行顺序不确定，旧配置可能晚到并
// 覆盖新配置，导致快捷键/托盘语言/登录项与已保存设置不一致。
//
// 这里保证：
//   - 同一时刻最多一个 goroutine 在执行任务；
//   - 执行期间新入队的任务覆盖尚未开始的旧任务（最新状态胜出，也是
//     所有副作用都期望的"最终一致"语义）；
//   - 若当前没有任务在跑，入队立即启动 drain goroutine。
//
// 注意：不保证每个中间状态都被应用——只保证最终应用的是最后入队的值。
type latestQueue[T any] struct {
	mu         sync.Mutex
	apply      func(T)
	pending    T
	hasPending bool
	running    bool
}

// init 设置任务执行函数。应在首次 enqueue 前调用。
func (q *latestQueue[T]) init(apply func(T)) {
	q.mu.Lock()
	q.apply = apply
	q.mu.Unlock()
}

// enqueue 记录最新任务；若没有正在运行的 drain goroutine 则启动一个。
func (q *latestQueue[T]) enqueue(v T) {
	q.mu.Lock()
	if q.apply == nil {
		q.mu.Unlock()
		return
	}
	q.pending = v
	q.hasPending = true
	if q.running {
		q.mu.Unlock()
		return
	}
	q.running = true
	q.mu.Unlock()
	go q.drain()
}

func (q *latestQueue[T]) drain() {
	for {
		q.mu.Lock()
		if !q.hasPending {
			q.running = false
			q.mu.Unlock()
			return
		}
		task := q.pending
		var zero T
		q.pending = zero
		q.hasPending = false
		apply := q.apply
		q.mu.Unlock()

		apply(task)
	}
}
