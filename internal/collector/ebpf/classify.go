package ebpf

const taskRunning = 0

// SwitchOutKind classifies a raw sched_switch prev task.
// Kernel semantics: if preempt is true the previous task remains runnable
// even if raw prev_state is not inspected. Sleeping tasks have preempt=false
// and prev_state != TASK_RUNNING.
type SwitchOutKind int

const (
	SwitchOutSleep SwitchOutKind = iota
	SwitchOutPreempt
	SwitchOutYield
)

func ClassifySwitchOut(preempt bool, prevState uint32) SwitchOutKind {
	return ClassifySwitchOutLive(preempt, prevState, prevState, false)
}

// ClassifySwitchOutLive classifies switch-out using the raw preempt argument
// and, when available, the live task state after schedule-entry sampling.
// A pending signal can restore TASK_RUNNING while raw prev_state still shows
// the attempted sleep state.
func ClassifySwitchOutLive(preempt bool, prevState, liveState uint32, liveKnown bool) SwitchOutKind {
	if preempt {
		return SwitchOutPreempt
	}
	state := prevState
	if liveKnown {
		state = liveState
	}
	if state == taskRunning {
		return SwitchOutYield
	}
	return SwitchOutSleep
}

func SameTaskLifetime(recorded, observed uint64) bool {
	if recorded == 0 || observed == 0 {
		return true
	}
	return recorded == observed
}
