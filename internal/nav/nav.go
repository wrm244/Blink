// Package nav 保存「下一屏应打开哪个设置标签页」这类一次性导航意图。
//
// 托盘/窗口层写入，前端在就绪后通过绑定读取并清空。跨 goroutine 访问，
// 使用 atomic.Value 避免数据竞争。
package nav

import "sync/atomic"

var pending atomic.Value // string

// Set 记录待处理导航目标标签页。
func Set(tab string) {
	pending.Store(tab)
}

// Take 读取并清空待处理导航目标。空串表示无待处理项。
func Take() string {
	v := pending.Load()
	if v == nil {
		return ""
	}
	s := v.(string)
	pending.Store("")
	return s
}
