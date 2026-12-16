// Package nav 保存「下一屏应打开哪个设置标签页」这类一次性导航意图。
//
// 托盘/窗口层写入，前端在就绪后通过绑定读取并清空。跨 goroutine 访问，
// 用互斥锁保证 Set 与 Take 的原子性：早期 atomic.Value 实现里
// Take 是「Load 后 Store 空串」，并发 Set 落在两者之间会被静默覆盖丢失。
package nav

import "sync"

var (
	mu      sync.Mutex
	pending string
)

// Set 记录待处理导航目标标签页。
func Set(tab string) {
	mu.Lock()
	pending = tab
	mu.Unlock()
}

// Take 读取并清空待处理导航目标。空串表示无待处理项。
func Take() string {
	mu.Lock()
	s := pending
	pending = ""
	mu.Unlock()
	return s
}
