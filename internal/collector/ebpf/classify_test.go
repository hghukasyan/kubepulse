package ebpf

import "testing"

func TestClassifySwitchOutUsesPreemptNotOnlyPrevState(t *testing.T) {
	if got := ClassifySwitchOut(true, 1); got != SwitchOutPreempt {
		t.Fatalf("preempt=true must be involuntary runnable, got %v", got)
	}
	if got := ClassifySwitchOut(true, 0); got != SwitchOutPreempt {
		t.Fatalf("preempt=true prev_state=0: %v", got)
	}
	if got := ClassifySwitchOut(false, 0); got != SwitchOutYield {
		t.Fatalf("voluntary runnable switch: %v", got)
	}
	if got := ClassifySwitchOut(false, 1); got != SwitchOutSleep {
		t.Fatalf("interruptible sleep: %v", got)
	}
	if got := ClassifySwitchOut(false, 2); got != SwitchOutSleep {
		t.Fatalf("uninterruptible sleep: %v", got)
	}
}

func TestClassifySwitchOutUsesLiveStateWhenSignalRestoresRunning(t *testing.T) {
	if got := ClassifySwitchOutLive(false, 1, 0, true); got != SwitchOutYield {
		t.Fatalf("signal-pending task restored to TASK_RUNNING must stay runnable, got %v", got)
	}
	if got := ClassifySwitchOutLive(false, 1, 1, true); got != SwitchOutSleep {
		t.Fatalf("live interruptible sleep must be ignored, got %v", got)
	}
	if got := ClassifySwitchOutLive(true, 1, 1, true); got != SwitchOutPreempt {
		t.Fatalf("preempt must ignore raw/live sleep bits, got %v", got)
	}
	if got := ClassifySwitchOutLive(false, 0, 1, false); got != SwitchOutYield {
		t.Fatalf("unknown live state falls back to prev_state, got %v", got)
	}
}

func TestPIDReuseRequiresLifetimeMismatch(t *testing.T) {
	if !SameTaskLifetime(100, 100) {
		t.Fatal("same lifetime must match")
	}
	if SameTaskLifetime(100, 200) {
		t.Fatal("different lifetime is PID reuse")
	}
	if !SameTaskLifetime(0, 200) {
		t.Fatal("unknown recorded lifetime cannot prove reuse")
	}
}
