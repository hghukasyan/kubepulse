package schedule

import "github.com/kubepulse/kubepulse/pkg/model"

type Resources struct {
	CPUMillis   int64
	MemoryBytes int64
	Extended    map[string]int64
}

func (r Resources) Fits(remain Resources) bool {
	if r.CPUMillis > remain.CPUMillis || r.MemoryBytes > remain.MemoryBytes {
		return false
	}
	for name, need := range r.Extended {
		if need > remain.Extended[name] {
			return false
		}
	}
	return true
}

func (r Resources) Add(o Resources) Resources {
	out := Resources{CPUMillis: r.CPUMillis + o.CPUMillis, MemoryBytes: r.MemoryBytes + o.MemoryBytes, Extended: copyExt(r.Extended)}
	for k, v := range o.Extended {
		if out.Extended == nil {
			out.Extended = map[string]int64{}
		}
		out.Extended[k] += v
	}
	return out
}

func (r Resources) Sub(o Resources) Resources {
	out := Resources{CPUMillis: r.CPUMillis - o.CPUMillis, MemoryBytes: r.MemoryBytes - o.MemoryBytes, Extended: copyExt(r.Extended)}
	for k, v := range o.Extended {
		if out.Extended == nil {
			out.Extended = map[string]int64{}
		}
		out.Extended[k] -= v
	}
	return out
}

func copyExt(in map[string]int64) map[string]int64 {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]int64, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

type Node struct {
	Name          string
	Labels        map[string]string
	Allocatable   Resources
	Ready         bool
	Unschedulable bool
	Taints        []model.Taint
	Arch          string
	Zone          string
	ControlPlane  bool
}

type Pod struct {
	Key          string
	Namespace    string
	Name         string
	NodeName     string
	Labels       map[string]string
	Request      Resources
	Selector     map[string]string
	Tolerations  []model.Toleration
	NodeAffinity *model.NodeAffinity
	Affinity     *model.PodAffinity
	Spread       []model.TopologySpread
	HostPorts    []model.HostPort
	Volumes      []model.VolumeRef
	DaemonSet    bool
	Unsupported  []string
	Phase        string
}

type Cluster struct {
	Nodes     []Node
	Pods      []Pod
	PDBs      []model.PDBInventory
	Volumes   []model.VolumeInventory
	Complete  bool
	Notes     []string
	Collected bool
}

type Placement struct {
	Pod    string
	Node   string
	Reason string
}

type Decision struct {
	Pod      string
	Node     string
	Feasible bool
	Reasons  []string
}

type Result struct {
	Placements []Placement
	Failed     []Decision
	Remaining  map[string]Resources
}
