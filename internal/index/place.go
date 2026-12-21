package index

import (
	"github.com/kubepulse/kubepulse/internal/schedule"
)

type Result struct {
	Placements []schedule.Placement
	Failed     []schedule.Decision
}

func (e *Engine) Place(pods []schedule.Pod, strategy Strategy) Result {
	ordered := sortPods(pods)
	var out Result
	for _, p := range ordered {
		podID, ok := e.podOf[p.Key]
		if !ok {
			out.Failed = append(out.Failed, schedule.Decision{Pod: p.Key, Feasible: false, Reasons: []string{"pod was not found"}})
			continue
		}
		// Keep NodeName for volume pinning identical to the reference path.
		e.Cluster.Pods[podID].NodeName = p.NodeName
		nodeID, reasons := e.choose(podID, strategy)
		if nodeID < 0 {
			out.Failed = append(out.Failed, schedule.Decision{Pod: p.Key, Feasible: false, Reasons: reasons})
			continue
		}
		if e.assigned[podID] >= 0 {
			e.unplace(podID)
		}
		e.place(podID, nodeID)
		out.Placements = append(out.Placements, schedule.Placement{Pod: p.Key, Node: e.Cluster.Nodes[nodeID].Name, Reason: string(strategy)})
	}
	return out
}

func (e *Engine) choose(podID int, strategy Strategy) (int, []string) {
	p := e.Cluster.Pods[podID]
	needDynamic := e.hasDyn || !e.Cluster.Complete
	if !needDynamic && e.unconstrained(p) {
		if strategy != FirstFit && len(e.Cluster.Nodes) >= 128 {
			return e.chooseBestFirst(podID, strategy == Cost)
		}
		return e.chooseUnconstrained(podID, strategy)
	}
	mask := e.candidateMask(podID)
	var last []string
	if strategy != FirstFit && len(e.Cluster.Nodes) >= 128 {
		e.ensureScoreOrder(p.Request.CPUMillis, p.Request.MemoryBytes, strategy == Cost)
		for _, i := range e.scoreOrd {
			if !mask.Has(i) {
				continue
			}
			e.Stats.NodeComparisons++
			if needDynamic && !e.dynamicOK(podID, i) {
				last = e.feasible(podID, i, true)
				continue
			}
			return i, nil
		}
	} else {
		for i := mask.Next(0); i >= 0; i = mask.Next(i + 1) {
			e.Stats.NodeComparisons++
			if needDynamic && !e.dynamicOK(podID, i) {
				last = e.feasible(podID, i, true)
				continue
			}
			return i, nil
		}
	}
	if len(last) == 0 {
		// Fall back to explained reference-equivalent rejection from the first static miss.
		for i := range e.Cluster.Nodes {
			if reasons := e.feasible(podID, i, true); len(reasons) > 0 {
				last = reasons
				break
			}
		}
	}
	if len(last) == 0 {
		last = []string{"no candidate node satisfies scheduling constraints"}
	}
	return -1, last
}

func (e *Engine) chooseUnconstrained(podID int, strategy Strategy) (int, []string) {
	e.unconstrainedBase()
	p := e.Cluster.Pods[podID]
	best := -1
	bestScore := int64(-1 << 62)
	remainCPU := e.remainCPU
	remainMem := e.remainMem
	reqCPU := p.Request.CPUMillis
	reqMem := p.Request.MemoryBytes
	for i := e.baseMask.Next(0); i >= 0; i = e.baseMask.Next(i + 1) {
		e.Stats.NodeComparisons++
		if reqCPU > remainCPU[i] || reqMem > remainMem[i] {
			e.Stats.Rejected++
			continue
		}
		if strategy == FirstFit {
			return i, nil
		}
		score := e.scoreNode(i, reqCPU, reqMem, strategy == Cost)
		if e.better(i, best, score, bestScore) {
			best, bestScore = i, score
		}
	}
	if best >= 0 {
		return best, nil
	}
	return -1, []string{"insufficient CPU, memory, or extended resources after headroom"}
}

func (e *Engine) chooseBestFirst(podID int, cost bool) (int, []string) {
	e.unconstrainedBase()
	p := e.Cluster.Pods[podID]
	e.ensureScoreOrder(p.Request.CPUMillis, p.Request.MemoryBytes, cost)
	reqCPU := p.Request.CPUMillis
	reqMem := p.Request.MemoryBytes
	for _, i := range e.scoreOrd {
		if !e.baseMask.Has(i) {
			continue
		}
		e.Stats.NodeComparisons++
		if reqCPU > e.remainCPU[i] || reqMem > e.remainMem[i] {
			e.Stats.Rejected++
			continue
		}
		return i, nil
	}
	return -1, []string{"insufficient CPU, memory, or extended resources after headroom"}
}

func (e *Engine) better(i, best int, score, bestScore int64) bool {
	if best < 0 || score > bestScore {
		return true
	}
	return score == bestScore && e.nameRank[i] < e.nameRank[best]
}

func (e *Engine) unconstrainedBase() {
	if e.baseOK {
		return
	}
	e.baseMask.CopyFrom(e.ready)
	e.baseMask.AndNot(e.unsched)
	e.baseMask.AndNot(e.ignore)
	e.baseMask.And(e.noTaint)
	e.baseOK = true
}

type Txn struct {
	engine *Engine
	deltas []delta
	ignore []string
}

func (e *Engine) Begin(ignore []string) *Txn {
	tx := &Txn{engine: e, ignore: append([]string{}, ignore...)}
	return tx
}

func (tx *Txn) Unplace(key string) {
	id, ok := tx.engine.podOf[key]
	if !ok {
		return
	}
	from := tx.engine.assigned[id]
	tx.engine.unplace(id)
	tx.deltas = append(tx.deltas, delta{pod: id, from: from, to: -1})
}

func (tx *Txn) PlaceResult(pods []schedule.Pod, strategy Strategy) Result {
	before := make([]int, len(pods))
	for i, p := range pods {
		if id, ok := tx.engine.podOf[p.Key]; ok {
			before[i] = tx.engine.assigned[id]
		}
	}
	res := tx.engine.Place(pods, strategy)
	for i, p := range pods {
		id, ok := tx.engine.podOf[p.Key]
		if !ok {
			continue
		}
		tx.deltas = append(tx.deltas, delta{pod: id, from: before[i], to: tx.engine.assigned[id]})
	}
	return res
}

func (tx *Txn) Rollback() {
	for i := len(tx.deltas) - 1; i >= 0; i-- {
		d := tx.deltas[i]
		if tx.engine.assigned[d.pod] >= 0 {
			tx.engine.unplace(d.pod)
		}
		if d.from >= 0 {
			tx.engine.place(d.pod, d.from)
		}
	}
	tx.deltas = nil
}

func (tx *Txn) Commit() {
	tx.deltas = nil
}
