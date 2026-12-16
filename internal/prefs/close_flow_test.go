package prefs

import "testing"

func TestCloseAskSingleFlight(t *testing.T) {
	m := &Manager{}
	if !m.beginCloseAsk() {
		t.Fatal("first beginCloseAsk() = false, want true")
	}
	defer m.AckClose()
	if m.beginCloseAsk() {
		t.Fatal("second beginCloseAsk() = true, want false while pending")
	}
	if !m.finishCloseAsk() {
		t.Fatal("finishCloseAsk() = false, want true")
	}
	if m.finishCloseAsk() {
		t.Fatal("second finishCloseAsk() = true, want false")
	}
	// 认领后可以开启下一次询问。
	if !m.beginCloseAsk() {
		t.Fatal("beginCloseAsk() after finish = false, want true")
	}
}

func TestAckCloseKeepsPending(t *testing.T) {
	m := &Manager{}
	if !m.beginCloseAsk() {
		t.Fatal("beginCloseAsk() = false")
	}
	m.AckClose()
	// 接管只停兜底定时器，不结束询问：用户决定仍可通过 ResolveClose 认领。
	if !m.finishCloseAsk() {
		t.Fatal("finishCloseAsk() after AckClose = false, want true (pending must remain)")
	}
}

func TestAckCloseWithoutAskIsNoop(t *testing.T) {
	m := &Manager{}
	m.AckClose()
	if m.finishCloseAsk() {
		t.Fatal("finishCloseAsk() without pending ask = true, want false")
	}
}

func TestResolveCloseWithoutAskIsNoop(t *testing.T) {
	m := &Manager{}
	if err := m.ResolveClose("cancel", false); err != nil {
		t.Fatalf("ResolveClose() error = %v", err)
	}
}

func TestResolveCloseCancelConsumesAsk(t *testing.T) {
	m := &Manager{}
	if !m.beginCloseAsk() {
		t.Fatal("beginCloseAsk() = false")
	}
	if err := m.ResolveClose(closeActionCancel, false); err != nil {
		t.Fatalf("ResolveClose(cancel) error = %v", err)
	}
	// 取消消费掉这次询问；后续再来一次回应不应产生动作。
	if m.finishCloseAsk() {
		t.Fatal("pending still set after ResolveClose(cancel)")
	}
}

func TestResolveCloseActionsConsumeAskWithNilApp(t *testing.T) {
	// app/engine 为 nil 时动作是安全的空操作（Hide/Quit 都检查 nil），
	// 但记忆选择会写真实用户配置，因此 remember=false。
	for _, action := range []string{"background", "quit", "unknown-action"} {
		t.Run(action, func(t *testing.T) {
			m := &Manager{}
			if !m.beginCloseAsk() {
				t.Fatal("beginCloseAsk() = false")
			}
			m.AckClose()
			if err := m.ResolveClose(action, false); err != nil {
				t.Fatalf("ResolveClose(%q) error = %v", action, err)
			}
			if m.finishCloseAsk() {
				t.Fatalf("pending still set after ResolveClose(%q)", action)
			}
		})
	}
}
