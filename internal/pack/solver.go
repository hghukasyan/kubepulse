package pack

import (
	"sort"

	"github.com/kubepulse/kubepulse/internal/schedule"
)

type Strategy string

const (
	FirstFitDecreasing Strategy = "ffd"
	BestFitDecreasing  Strategy = "bfd"
	CostAware          Strategy = "cost"
)

type Options struct {
	Strategy Strategy
	Headroom float64
	Prices   map[string]float64
}

type Solver struct {
	cluster schedule.Cluster
	opts    Options
	index   map[string]int
	// Structure-of-arrays remaining capacity for cache-friendly scoring.
	remainCPU []int64
	remainMem []int64
	names     []string
}

func New(cluster schedule.Cluster, opts Options) *Solver {
	if opts.Strategy == "" {
		opts.Strategy = BestFitDecreasing
	}
	s := &Solver{cluster: cluster, opts: opts, index: map[string]int{}}
	for i, n := range cluster.Nodes {
		s.index[n.Name] = i
		s.names = append(s.names, n.Name)
		cpu := n.Allocatable.CPUMillis
		mem := n.Allocatable.MemoryBytes
		if opts.Headroom > 0 && opts.Headroom < 1 {
			cpu = int64(float64(cpu) * (1 - opts.Headroom))
			mem = int64(float64(mem) * (1 - opts.Headroom))
		}
		s.remainCPU = append(s.remainCPU, cpu)
		s.remainMem = append(s.remainMem, mem)
	}
	return s
}

func (s *Solver) Place(pods []schedule.Pod, state *schedule.EvalState) schedule.Result {
	ordered := append([]schedule.Pod{}, pods...)
	sort.SliceStable(ordered, func(i, j int) bool {
		si, sj := scorePod(ordered[i]), scorePod(ordered[j])
		if si != sj {
			return si > sj
		}
		return ordered[i].Key < ordered[j].Key
	})
	var out schedule.Result
	out.Remaining = map[string]schedule.Resources{}
	s.syncRemaining(state)
	for _, p := range ordered {
		node, reasons := s.choose(p, state)
		if node == "" {
			out.Failed = append(out.Failed, schedule.Decision{Pod: p.Key, Feasible: false, Reasons: reasons})
			continue
		}
		state.PlaceKnown(p, node)
		s.consume(node, p.Request)
		out.Placements = append(out.Placements, schedule.Placement{Pod: p.Key, Node: node, Reason: string(s.opts.Strategy)})
	}
	for _, n := range s.cluster.Nodes {
		out.Remaining[n.Name] = state.Remaining(n)
	}
	return out
}

func (s *Solver) choose(p schedule.Pod, state *schedule.EvalState) (string, []string) {
	static := s.staticCandidates(p, state)
	var last []string
	best := ""
	bestScore := int64(-1 << 62)
	for i := static.Next(0); i >= 0; i = static.Next(i + 1) {
		node := s.cluster.Nodes[i]
		reasons := state.Feasible(p, node)
		if len(reasons) > 0 {
			last = reasons
			continue
		}
		state.Stats.NodeComparisons++
		switch s.opts.Strategy {
		case FirstFitDecreasing:
			return node.Name, nil
		case CostAware:
			score := s.costScore(node.Name, p)
			if best == "" || score > bestScore || (score == bestScore && node.Name < best) {
				best, bestScore = node.Name, score
			}
		default:
			score := s.bestFitScore(i, p)
			if best == "" || score > bestScore || (score == bestScore && node.Name < best) {
				best, bestScore = node.Name, score
			}
		}
	}
	if best != "" {
		return best, nil
	}
	if len(last) == 0 {
		last = []string{"no candidate node satisfies scheduling constraints"}
	}
	return "", last
}

func (s *Solver) staticCandidates(p schedule.Pod, state *schedule.EvalState) Bitset {
	b := NewBitset(len(s.cluster.Nodes))
	for i, n := range s.cluster.Nodes {
		if !n.Ready || n.Unschedulable {
			continue
		}
		if _, skip := state.IgnoreNodes[n.Name]; skip {
			continue
		}
		if !schedule.MatchNodeSelector(n, p.Selector) {
			continue
		}
		if !schedule.MatchNodeAffinity(n, p.NodeAffinity) {
			continue
		}
		b.Set(i)
	}
	return b
}

func (s *Solver) bestFitScore(i int, p schedule.Pod) int64 {
	// Prefer the node that leaves the least residual dominant resource.
	leftCPU := s.remainCPU[i] - p.Request.CPUMillis
	leftMem := s.remainMem[i] - p.Request.MemoryBytes
	return -(leftCPU + leftMem/1024/1024)
}

func (s *Solver) costScore(node string, p schedule.Pod) int64 {
	price := s.opts.Prices[node]
	if price <= 0 {
		price = 1
	}
	i := s.index[node]
	return s.bestFitScore(i, p) - int64(price*1000)
}

func (s *Solver) consume(node string, req schedule.Resources) {
	i, ok := s.index[node]
	if !ok {
		return
	}
	s.remainCPU[i] -= req.CPUMillis
	s.remainMem[i] -= req.MemoryBytes
}

func (s *Solver) syncRemaining(state *schedule.EvalState) {
	for i, n := range s.cluster.Nodes {
		remain := state.Remaining(n)
		s.remainCPU[i] = remain.CPUMillis
		s.remainMem[i] = remain.MemoryBytes
	}
}

func scorePod(p schedule.Pod) int64 {
	return p.Request.CPUMillis*1_000_000 + p.Request.MemoryBytes/1024
}
