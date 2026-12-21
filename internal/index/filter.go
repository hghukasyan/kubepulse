package index

import (
	"github.com/kubepulse/kubepulse/internal/bits"
	"github.com/kubepulse/kubepulse/internal/kernel"
	"github.com/kubepulse/kubepulse/internal/schedule"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func (e *Engine) staticMask(podID int) bits.Set {
	if e.staticOK[podID] {
		e.Stats.CacheHits++
		return e.static[podID]
	}
	e.Stats.CacheMisses++
	p := e.Cluster.Pods[podID]
	mask := e.work
	mask.CopyFrom(e.ready)
	mask.AndNot(e.unsched)
	mask.AndNot(e.ignore)
	for k, v := range p.Selector {
		if vals := e.label[k]; vals != nil {
			if idx, ok := vals[v]; ok {
				mask.And(idx)
				continue
			}
		}
		mask.ClearAll()
		break
	}
	if arch := p.Selector["kubernetes.io/arch"]; arch != "" {
		if idx, ok := e.arch[arch]; ok {
			mask.And(idx)
		}
	}
	if p.NodeAffinity != nil && len(p.NodeAffinity.Required) > 0 {
		e.filterAffinity(mask, p)
	}
	e.filterTaints(mask, p)
	if e.static[podID] == nil {
		e.static[podID] = bits.New(len(e.Cluster.Nodes))
	}
	e.static[podID].CopyFrom(mask)
	e.staticOK[podID] = true
	return e.static[podID]
}

func (e *Engine) filterAffinity(mask bits.Set, p schedule.Pod) {
	e.keep.ClearAll()
	for i := mask.Next(0); i >= 0; i = mask.Next(i + 1) {
		if schedule.MatchNodeAffinity(e.Cluster.Nodes[i], p.NodeAffinity) {
			e.keep.SetBit(i)
		}
	}
	mask.CopyFrom(e.keep)
}

func (e *Engine) filterTaints(mask bits.Set, p schedule.Pod) {
	if len(p.Tolerations) == 0 {
		mask.And(e.noTaint)
		return
	}
	for i := mask.Next(0); i >= 0; i = mask.Next(i + 1) {
		if !tolerates(p, e.Cluster.Nodes[i]) {
			mask.ClearBit(i)
		}
	}
}

func (e *Engine) unconstrained(p schedule.Pod) bool {
	return len(p.Selector) == 0 && (p.NodeAffinity == nil || len(p.NodeAffinity.Required) == 0) && len(p.Tolerations) == 0
}

func (e *Engine) candidateMask(podID int) bits.Set {
	p := e.Cluster.Pods[podID]
	mask := e.scratch
	if e.unconstrained(p) {
		mask.CopyFrom(e.ready)
		mask.AndNot(e.unsched)
		mask.AndNot(e.ignore)
		mask.And(e.noTaint)
	} else {
		mask.CopyFrom(e.staticMask(podID))
	}
	n := len(e.Cluster.Nodes)
	kernel.FilterCapacity(e.capMask, e.remainCPU, e.remainMem, p.Request.CPUMillis, p.Request.MemoryBytes, n)
	mask.And(e.capMask)
	if len(p.Request.Extended) > 0 {
		for i := mask.Next(0); i >= 0; i = mask.Next(i + 1) {
			if !e.Fits(podID, i) {
				mask.ClearBit(i)
			}
		}
	}
	e.Stats.Candidates += int64(mask.Count())
	return mask
}

func tolerates(p schedule.Pod, node schedule.Node) bool {
	for _, taint := range node.Taints {
		if taint.Effect != "NoSchedule" && taint.Effect != "NoExecute" {
			continue
		}
		ok := false
		for _, tol := range p.Tolerations {
			if tolerationMatches(tol, taint) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

func tolerationMatches(tol model.Toleration, taint model.Taint) bool {
	if tol.Effect != "" && tol.Effect != taint.Effect {
		return false
	}
	op := tol.Operator
	if op == "" {
		op = "Equal"
	}
	if op == "Exists" {
		return tol.Key == "" || tol.Key == taint.Key
	}
	return tol.Key == taint.Key && tol.Value == taint.Value
}
