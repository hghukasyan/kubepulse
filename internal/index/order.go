package index

import (
	"sort"

	"github.com/kubepulse/kubepulse/internal/kernel"
)

func (e *Engine) scoreNode(i int, reqCPU, reqMem int64, cost bool) int64 {
	if cost {
		return kernel.CostScore(e.remainCPU[i], e.remainMem[i], reqCPU, reqMem, e.prices[i])
	}
	return kernel.BestFitScore(e.remainCPU[i], e.remainMem[i], reqCPU, reqMem)
}

func (e *Engine) ensureScoreOrder(reqCPU, reqMem int64, cost bool) {
	if e.scoreOK && e.scoreCPU == reqCPU && e.scoreMem == reqMem && e.scoreCost == cost {
		return
	}
	n := len(e.Cluster.Nodes)
	if len(e.scoreOrd) != n {
		e.scoreOrd = make([]int, n)
		e.scorePos = make([]int, n)
	}
	for i := 0; i < n; i++ {
		e.scoreOrd[i] = i
	}
	sort.Slice(e.scoreOrd, func(i, j int) bool {
		a, b := e.scoreOrd[i], e.scoreOrd[j]
		sa, sb := e.scoreNode(a, reqCPU, reqMem, cost), e.scoreNode(b, reqCPU, reqMem, cost)
		if sa != sb {
			return sa > sb
		}
		return e.nameRank[a] < e.nameRank[b]
	})
	for pos, id := range e.scoreOrd {
		e.scorePos[id] = pos
	}
	e.scoreCPU = reqCPU
	e.scoreMem = reqMem
	e.scoreCost = cost
	e.scoreOK = true
}

func (e *Engine) repositionScore(nodeID int) {
	if !e.scoreOK || nodeID < 0 || nodeID >= len(e.scorePos) {
		return
	}
	n := len(e.scoreOrd)
	pos := e.scorePos[nodeID]
	if pos < 0 || pos >= n || e.scoreOrd[pos] != nodeID {
		e.scoreOK = false
		return
	}
	copy(e.scoreOrd[pos:], e.scoreOrd[pos+1:])
	e.scoreOrd = e.scoreOrd[:n-1]
	insert := sort.Search(len(e.scoreOrd), func(i int) bool {
		return !e.scoreBetter(e.scoreOrd[i], nodeID)
	})
	e.scoreOrd = append(e.scoreOrd, 0)
	copy(e.scoreOrd[insert+1:], e.scoreOrd[insert:n-1])
	e.scoreOrd[insert] = nodeID
	start := pos
	if insert < start {
		start = insert
	}
	for i := start; i < len(e.scoreOrd); i++ {
		e.scorePos[e.scoreOrd[i]] = i
	}
}

func (e *Engine) scoreBetter(a, b int) bool {
	sa := e.scoreNode(a, e.scoreCPU, e.scoreMem, e.scoreCost)
	sb := e.scoreNode(b, e.scoreCPU, e.scoreMem, e.scoreCost)
	if sa != sb {
		return sa > sb
	}
	return e.nameRank[a] < e.nameRank[b]
}
