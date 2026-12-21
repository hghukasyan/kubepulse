package optimization

import "github.com/kubepulse/kubepulse/pkg/model"

// Planner is the Phase 4/5 surface. Phase 1 ships interfaces only.
type Planner interface {
	Fragmentation(nodes []model.NodeInventory, pods []model.PodInventory) []NodeFragmentation
	SimulateConsolidation(nodes []model.NodeInventory, pods []model.PodInventory) ConsolidationPlan
}

type NodeFragmentation struct {
	Node                 string
	AllocatableCPUMillis int64
	RequestedCPUMillis   int64
	UsedCPUMillis        int64
	AllocatableMemory    int64
	RequestedMemory      int64
	UsedMemory           int64
	CPUFragmentation     float64
	MemoryFragmentation  float64
}

type ConsolidationPlan struct {
	RemovableNodes []string
	Notes          []string
}

type NoopPlanner struct{}

func (NoopPlanner) Fragmentation(nodes []model.NodeInventory, pods []model.PodInventory) []NodeFragmentation {
	byNode := map[string]*NodeFragmentation{}
	for _, n := range nodes {
		nf := &NodeFragmentation{Node: n.Name}
		if n.Allocatable.CPUMillis != nil {
			nf.AllocatableCPUMillis = *n.Allocatable.CPUMillis
		}
		if n.Allocatable.MemoryBytes != nil {
			nf.AllocatableMemory = *n.Allocatable.MemoryBytes
		}
		byNode[n.Name] = nf
	}
	for _, p := range pods {
		nf := byNode[p.NodeName]
		if nf == nil {
			continue
		}
		for _, c := range p.Containers {
			if c.Resources.Requests.CPUMillis != nil {
				nf.RequestedCPUMillis += *c.Resources.Requests.CPUMillis
			}
			if c.Resources.Requests.MemoryBytes != nil {
				nf.RequestedMemory += *c.Resources.Requests.MemoryBytes
			}
		}
	}
	out := make([]NodeFragmentation, 0, len(byNode))
	for _, n := range nodes {
		nf := byNode[n.Name]
		if nf.AllocatableCPUMillis > 0 {
			nf.CPUFragmentation = 1 - float64(nf.RequestedCPUMillis)/float64(nf.AllocatableCPUMillis)
		}
		if nf.AllocatableMemory > 0 {
			nf.MemoryFragmentation = 1 - float64(nf.RequestedMemory)/float64(nf.AllocatableMemory)
		}
		out = append(out, *nf)
	}
	return out
}

func (NoopPlanner) SimulateConsolidation(nodes []model.NodeInventory, pods []model.PodInventory) ConsolidationPlan {
	plan := Analyze(&model.Snapshot{Nodes: nodes, Pods: pods}, nil, DefaultOptions())
	return ConsolidationPlan{RemovableNodes: plan.RemovableNodes, Notes: plan.Notes}
}
