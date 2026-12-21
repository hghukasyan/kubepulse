package ebpf

// Collector is a Phase 2 placeholder. Phase 1 never loads BPF programs.
type Collector struct{}

func (Collector) Enabled() bool { return false }

func (Collector) Name() string { return "ebpf" }

func Status() string {
	return "eBPF collectors are experimental and are not loaded on this branch"
}
