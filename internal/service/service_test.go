package service

import (
	"testing"
	"time"
)

func TestLatestQueueCoalescesToLatestAndSerializes(t *testing.T) {
	applied := make(chan int, 8)
	release := make(chan struct{})
	var q latestQueue[int]
	q.init(func(v int) {
		applied <- v
		if v == 1 {
			<-release
		}
	})

	q.enqueue(1)
	select {
	case got := <-applied:
		if got != 1 {
			t.Fatalf("第一个任务 = %d，应为 1", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("等待第一个任务执行超时")
	}

	// 第一个任务阻塞期间连续入队：中间值应被覆盖，只保留最新值。
	q.enqueue(2)
	q.enqueue(3)
	q.enqueue(4)
	close(release)

	select {
	case got := <-applied:
		if got != 4 {
			t.Fatalf("后续执行任务 = %d，应为最新值 4（中间任务应被合并）", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("等待最终任务执行超时")
	}

	select {
	case got := <-applied:
		t.Fatalf("不应再执行多余任务，收到 %d", got)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestOpenURLRejectsUnsafeOrMalformed(t *testing.T) {
	s := &BreakService{}
	bad := []string{
		"",
		"file:///etc/passwd",
		"javascript:alert(1)",
		"ftp://example.com",
		"mailto:someone@example.com",
		"http://",
		"https:///no-host",
		"://missing-scheme",
		"http://exa mple.com/%zz",
	}
	for _, url := range bad {
		if err := s.OpenURL(url); err == nil {
			t.Errorf("OpenURL(%q) = nil, want validation error", url)
		}
	}
}
