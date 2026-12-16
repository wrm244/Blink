package nav

import (
	"sync"
	"testing"
)

func TestTakeEmpty(t *testing.T) {
	if got := Take(); got != "" {
		t.Fatalf("Take() = %q, want empty", got)
	}
}

func TestSetTakeIsOneShot(t *testing.T) {
	Set("stats")
	if got := Take(); got != "stats" {
		t.Fatalf("first Take() = %q, want stats", got)
	}
	if got := Take(); got != "" {
		t.Fatalf("second Take() = %q, want empty", got)
	}
}

func TestSetOverwritesLatest(t *testing.T) {
	Set("stats")
	Set("shortcuts")
	if got := Take(); got != "shortcuts" {
		t.Fatalf("Take() = %q, want shortcuts", got)
	}
}

func TestConcurrentSetTake(t *testing.T) {
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				Set("stats")
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				if v := Take(); v != "" && v != "stats" {
					t.Errorf("unexpected value %q", v)
				}
			}
		}()
	}
	wg.Wait()
}
