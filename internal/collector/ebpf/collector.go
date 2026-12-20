package ebpf

import "github.com/kubepulse/kubepulse/pkg/model"

const (
	TaskMapCapacity   = 32768
	CgroupMapCapacity = 4096
)

// Snapshot is one incremental scheduler collection.
type Snapshot struct {
	ByCgroup map[uint64]model.SchedulerStats
	Node     model.SchedulerNodeStats
}

// Collector loads optional BPF programs. The zero value is disabled.
type Collector struct {
	inner collector
}

type Config struct {
	Enabled   bool
	ClusterID string
	Node      string
}

func Open(cfg Config) (*Collector, error) {
	c := &Collector{}
	if !cfg.Enabled {
		c.inner = disabledCollector{statusText: "eBPF scheduler telemetry is disabled"}
		return c, nil
	}
	inner, err := openEnabled(cfg)
	if err != nil {
		c.inner = disabledCollector{statusText: "eBPF load failed; falling back to cgroup v2 and PSI: " + err.Error()}
		return c, err
	}
	c.inner = inner
	return c, nil
}

func (c *Collector) Enabled() bool {
	return c != nil && c.inner != nil && c.inner.enabled()
}

func (c *Collector) Name() string { return "ebpf" }

func (c *Collector) Detail() string {
	if c == nil || c.inner == nil {
		return Status()
	}
	return c.inner.detail()
}

func (c *Collector) SetIdentities(ids []ContainerIdentity) {
	if c == nil || c.inner == nil {
		return
	}
	c.inner.setIdentities(ids)
}

func (c *Collector) Collect() (Snapshot, error) {
	if c == nil || c.inner == nil {
		return Snapshot{Node: model.SchedulerNodeStats{Detail: Status()}}, nil
	}
	return c.inner.collect()
}

func (c *Collector) Close() error {
	if c == nil || c.inner == nil {
		return nil
	}
	return c.inner.close()
}

func (c *Collector) Memory() MapMemory {
	if c == nil || c.inner == nil {
		return MapMemory{}
	}
	return c.inner.memory()
}

func Status() string {
	f := DetectFeatures()
	if !f.Linux {
		return "eBPF scheduler telemetry is optional and requires Linux"
	}
	if !f.Supported {
		return f.Detail
	}
	return "eBPF scheduler telemetry is optional and disabled unless --enable-ebpf is set"
}

type collector interface {
	enabled() bool
	detail() string
	setIdentities([]ContainerIdentity)
	collect() (Snapshot, error)
	close() error
	memory() MapMemory
}

type disabledCollector struct {
	statusText string
}

func (d disabledCollector) enabled() bool { return false }
func (d disabledCollector) detail() string {
	if d.statusText == "" {
		return Status()
	}
	return d.statusText
}
func (d disabledCollector) setIdentities([]ContainerIdentity) {}
func (d disabledCollector) collect() (Snapshot, error) {
	return Snapshot{Node: model.SchedulerNodeStats{Detail: d.detail()}}, nil
}
func (d disabledCollector) close() error      { return nil }
func (d disabledCollector) memory() MapMemory { return MapMemory{} }
