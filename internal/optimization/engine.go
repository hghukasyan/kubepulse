package optimization

import (
	"fmt"
	"sort"
	"time"

	"github.com/kubepulse/kubepulse/internal/index"
	"github.com/kubepulse/kubepulse/internal/pack"
	"github.com/kubepulse/kubepulse/internal/pricing"
	"github.com/kubepulse/kubepulse/internal/schedule"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func DefaultOptions() Options {
	return Options{Headroom: 0.10, Solver: string(pack.BestFitDecreasing), UnderutilizedBelow: 0.40}
}

func Analyze(snap *model.Snapshot, prices *pricing.File, opts Options) Plan {
	plan, _ := AnalyzeWithStats(snap, prices, opts)
	return plan
}

func AnalyzeWithStats(snap *model.Snapshot, prices *pricing.File, opts Options) (Plan, schedule.Stats) {
	plan, cluster, state, opts := baseline(snap, prices, opts)
	if snap == nil {
		return plan, schedule.Stats{}
	}
	var eng *index.Engine
	ignored := []string{}
	if !opts.Reference {
		eng = index.New(cluster, opts.Headroom)
		eng.SetPrices(nodePrices(cluster, prices))
	}
	removed := map[string]struct{}{}
	candidates := rankedCandidates(plan.Fragmentation)
	if prices != nil || opts.Catalog != nil {
		candidates = rankedCandidatesCostAware(plan.Fragmentation, nodePrices(cluster, prices))
	}
	for _, name := range candidates {
		if _, done := removed[name]; done {
			continue
		}
		persist := !opts.Stale && cluster.Complete
		var cand Candidate
		if opts.Reference {
			cand = evaluateRemoval(cluster, state, opts, prices, []string{name}, persist)
		} else {
			cand = evaluateRemovalIndexed(cluster, eng, opts, prices, []string{name}, persist, &ignored)
		}
		if cand.Removable && persist {
			plan.Candidates = append(plan.Candidates, cand)
			plan.RemovableNodes = append(plan.RemovableNodes, name)
			removed[name] = struct{}{}
			continue
		}
		if cand.Removable && (opts.Stale || !cluster.Complete) {
			cand.Removable = false
			cand.Confidence = ConfidenceLow
			if opts.Stale {
				cand.Reasons = append(cand.Reasons, "stale telemetry blocks a safe-removal claim")
			}
			if !cluster.Complete {
				cand.Reasons = append(cand.Reasons, "incomplete scheduling inventory blocks a safe-removal claim")
			}
		}
		plan.Blocked = append(plan.Blocked, cand)
	}
	plan.Cost = costViewResolved(cluster, plan, prices, opts.SnapshotNodes, opts.Catalog, opts.Resolve)
	stats := schedule.Stats{}
	if opts.Reference && state != nil {
		stats = state.Stats
	} else if eng != nil {
		stats = schedule.Stats{
			FeasibleCalls:   eng.Stats.FeasibleCalls,
			Rejected:        eng.Stats.Rejected,
			NodeComparisons: eng.Stats.NodeComparisons,
		}
	}
	return plan, stats
}

func ReferenceStats(snap *model.Snapshot) schedule.Stats {
	opts := DefaultOptions()
	opts.Reference = true
	_, stats := AnalyzeWithStats(snap, nil, opts)
	return stats
}

func OptimizedStats(snap *model.Snapshot) schedule.Stats {
	_, stats := AnalyzeWithStats(snap, nil, DefaultOptions())
	return stats
}

func SimulateRemove(snap *model.Snapshot, prices *pricing.File, opts Options, nodes []string) Plan {
	plan, cluster, state, opts := baseline(snap, prices, opts)
	if snap == nil {
		return plan
	}
	var cand Candidate
	if opts.Reference {
		cand = evaluateRemoval(cluster, state, opts, prices, nodes, false)
	} else {
		eng := index.New(cluster, opts.Headroom)
		eng.SetPrices(nodePrices(cluster, prices))
		ignored := []string{}
		cand = evaluateRemovalIndexed(cluster, eng, opts, prices, nodes, false, &ignored)
	}
	if cand.Removable && (opts.Stale || !cluster.Complete) {
		cand.Removable = false
		cand.Confidence = ConfidenceLow
		if opts.Stale {
			cand.Reasons = append(cand.Reasons, "stale telemetry blocks a safe-removal claim")
		}
		if !cluster.Complete {
			cand.Reasons = append(cand.Reasons, "incomplete scheduling inventory blocks a safe-removal claim")
		}
	}
	plan.Candidates = nil
	plan.RemovableNodes = nil
	plan.Blocked = nil
	if cand.Removable {
		plan.Candidates = []Candidate{cand}
		plan.RemovableNodes = append([]string{}, nodes...)
	} else {
		plan.Blocked = []Candidate{cand}
	}
	plan.Cost = costViewResolved(cluster, plan, prices, opts.SnapshotNodes, opts.Catalog, opts.Resolve)
	plan.Notes = append(plan.Notes, "simulate remove-node is a dry-run placement study")
	return plan
}

func baseline(snap *model.Snapshot, prices *pricing.File, opts Options) (Plan, schedule.Cluster, *schedule.EvalState, Options) {
	if opts.Headroom <= 0 {
		opts.Headroom = 0.10
	}
	if opts.Solver == "" {
		opts.Solver = string(pack.BestFitDecreasing)
	}
	if opts.UnderutilizedBelow <= 0 {
		opts.UnderutilizedBelow = 0.40
	}
	cluster := schedule.FromSnapshot(snap)
	plan := Plan{
		DryRun:             true,
		Solver:             opts.Solver,
		Headroom:           opts.Headroom,
		SchedulingComplete: cluster.Complete,
		Notes:              append([]string{"read-only simulation; no workloads or nodes are mutated"}, cluster.Notes...),
		Confidence:         ConfidenceHigh,
	}
	if snap == nil {
		plan.Confidence = ConfidenceNone
		plan.Notes = append(plan.Notes, "snapshot is missing")
		return plan, cluster, nil, opts
	}
	if opts.Namespace != "" || opts.LabelSelector != "" {
		plan.Notes = append(plan.Notes, "namespace or label filters do not drop other pods; consolidation uses cluster-wide remaining capacity")
	}
	if !cluster.Complete {
		plan.Confidence = ConfidenceLow
		plan.Notes = append(plan.Notes, "incomplete scheduling inventory blocks safe-removal claims")
	}
	if opts.Stale || (!snap.CollectedAt.IsZero() && time.Since(snap.CollectedAt) > 24*time.Hour && !snap.Demo) {
		plan.Confidence = ConfidenceLow
		plan.Notes = append(plan.Notes, "telemetry is stale; consolidation recommendations are withheld or low confidence")
		opts.Stale = true
	}
	state := schedule.NewState(cluster, opts.Headroom)
	plan.Fragmentation = fragmentation(cluster, state, prices, opts)
	for _, n := range plan.Fragmentation {
		if n.Underutilized {
			plan.UnderutilizedNodes = append(plan.UnderutilizedNodes, n.Name)
		}
	}
	plan.Cost = costViewResolved(cluster, plan, prices, opts.SnapshotNodes, opts.Catalog, opts.Resolve)
	return plan, cluster, state, opts
}

func rankedCandidatesCostAware(nodes []NodeView, prices map[string]float64) []string {
	type pair struct {
		name   string
		util   float64
		cost   float64
		priced bool
	}
	var rows []pair
	for _, n := range nodes {
		if n.ControlPlane || !n.Ready {
			continue
		}
		p := pair{name: n.Name, util: n.CPUUtilization + n.MemoryUtilization}
		if c, ok := prices[n.Name]; ok {
			p.cost = c
			p.priced = true
		}
		rows = append(rows, p)
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.util != b.util {
			return a.util < b.util
		}
		if a.priced && b.priced && a.cost != b.cost {
			return a.cost > b.cost
		}
		return a.name < b.name
	})
	names := make([]string, 0, len(rows))
	for _, r := range rows {
		names = append(names, r.name)
	}
	return names
}

func evaluateRemovalIndexed(cluster schedule.Cluster, eng *index.Engine, opts Options, prices *pricing.File, nodes []string, keep bool, ignored *[]string) Candidate {
	cand := Candidate{Node: joinNodes(nodes), Confidence: ConfidenceHigh}
	if eng == nil {
		cand.Reasons = []string{"simulation state is missing"}
		cand.Confidence = ConfidenceNone
		return cand
	}
	for _, name := range nodes {
		node, ok := findNode(cluster, name)
		if !ok {
			cand.Reasons = append(cand.Reasons, "node "+name+" was not found")
			cand.Confidence = ConfidenceNone
			return cand
		}
		if node.ControlPlane {
			cand.Reasons = append(cand.Reasons, "control-plane nodes are not consolidation candidates")
		}
		if !node.Ready {
			cand.Reasons = append(cand.Reasons, "node is not ready; failure recovery is reported separately from planned removal")
		}
	}
	var moving []schedule.Pod
	original := map[string]string{}
	for _, name := range nodes {
		nodeID, ok := eng.NodeID(name)
		if !ok {
			continue
		}
		onNode := append([]int(nil), eng.PodIDsOn(nodeID)...)
		for _, podID := range onNode {
			p := eng.Cluster.Pods[podID]
			if p.DaemonSet {
				continue
			}
			p.NodeName = name
			moving = append(moving, p)
			original[p.Key] = name
			cand.MovedPods = append(cand.MovedPods, p.Key)
			if len(p.Unsupported) > 0 {
				cand.Reasons = append(cand.Reasons, p.Key+" has unsupported constraints: "+join(p.Unsupported))
				cand.Confidence = ConfidenceLow
			}
			if p.Affinity != nil && p.Affinity.Preferred {
				cand.Confidence = ConfidenceMedium
			}
		}
	}
	var assigned map[string]string
	if len(cluster.PDBs) > 0 || !cluster.Complete {
		assigned = eng.AssignedMap()
	}
	if reasons := schedule.PDBBlocksAssigned(cluster, moving, assigned); len(reasons) > 0 {
		cand.Reasons = append(cand.Reasons, reasons...)
	}
	prevIgnore := append([]string{}, (*ignored)...)
	nextIgnore := append(append([]string{}, prevIgnore...), nodes...)
	eng.SetIgnore(nextIgnore)
	tx := eng.Begin(nextIgnore)
	for _, p := range moving {
		tx.Unplace(p.Key)
	}
	strategy := index.Strategy(opts.Solver)
	if strategy == "" {
		strategy = index.BestFit
	}
	result := tx.PlaceResult(moving, strategy)
	for _, fail := range result.Failed {
		cand.Reasons = append(cand.Reasons, fail.Pod+" cannot be placed: "+join(fail.Reasons))
	}
	for _, place := range result.Placements {
		cand.Placements = append(cand.Placements, Placement{Pod: place.Pod, From: original[place.Pod], To: place.Node, Reason: place.Reason})
	}
	success := len(cand.Reasons) == 0 && len(result.Failed) == 0
	if success {
		cand.Removable = true
		cand.Reasons = []string{"all movable pods have a feasible placement under supported constraints"}
		for _, name := range nodes {
			if n, ok := findNode(cluster, name); ok {
				cand.ReclaimCPU += n.Allocatable.CPUMillis
				cand.ReclaimMemory += n.Allocatable.MemoryBytes
			}
		}
		if prices != nil {
			var sum float64
			ok := true
			for _, name := range nodes {
				h, priced, note := nodeHourly(name, cluster, prices)
				if note != "" {
					cand.Reasons = append(cand.Reasons, note)
				}
				if !priced {
					ok = false
				}
				sum += h
			}
			if ok {
				cand.EstimatedHourly = &sum
			}
		}
	} else {
		cand.Confidence = ConfidenceNone
	}
	if len(cand.Reasons) == 0 {
		cand.Reasons = []string{"consolidation blocked without a recorded placement"}
	}
	if !success || !keep {
		tx.Rollback()
		eng.SetIgnore(prevIgnore)
	} else {
		tx.Commit()
		*ignored = nextIgnore
	}
	sort.Strings(cand.MovedPods)
	return cand
}

func evaluateRemoval(cluster schedule.Cluster, state *schedule.EvalState, opts Options, prices *pricing.File, nodes []string, keep bool) Candidate {
	cand := Candidate{Node: joinNodes(nodes), Confidence: ConfidenceHigh}
	if state == nil {
		cand.Reasons = []string{"simulation state is missing"}
		cand.Confidence = ConfidenceNone
		return cand
	}
	ignore := cloneIgnore(state.IgnoreNodes)
	for _, name := range nodes {
		node, ok := findNode(cluster, name)
		if !ok {
			cand.Reasons = append(cand.Reasons, "node "+name+" was not found")
			cand.Confidence = ConfidenceNone
			return cand
		}
		if node.ControlPlane {
			cand.Reasons = append(cand.Reasons, "control-plane nodes are not consolidation candidates")
		}
		if !node.Ready {
			cand.Reasons = append(cand.Reasons, "node is not ready; failure recovery is reported separately from planned removal")
		}
		ignore[name] = struct{}{}
	}
	var moving []schedule.Pod
	original := map[string]string{}
	for _, p := range cluster.Pods {
		current := state.Assigned[p.Key]
		if current == "" {
			current = p.NodeName
		}
		hit := false
		for _, name := range nodes {
			if current == name {
				hit = true
				break
			}
		}
		if !hit || p.DaemonSet {
			continue
		}
		p.NodeName = current
		moving = append(moving, p)
		original[p.Key] = current
		cand.MovedPods = append(cand.MovedPods, p.Key)
		if len(p.Unsupported) > 0 {
			cand.Reasons = append(cand.Reasons, p.Key+" has unsupported constraints: "+join(p.Unsupported))
			cand.Confidence = ConfidenceLow
		}
		if p.Affinity != nil && p.Affinity.Preferred {
			cand.Confidence = ConfidenceMedium
		}
	}
	if reasons := schedule.PDBBlocksAssigned(cluster, moving, state.Assigned); len(reasons) > 0 {
		cand.Reasons = append(cand.Reasons, reasons...)
	}
	prevIgnore := state.IgnoreNodes
	state.IgnoreNodes = ignore
	for _, p := range moving {
		state.Unplace(p)
	}
	solver := pack.New(cluster, pack.Options{Strategy: pack.Strategy(opts.Solver), Headroom: opts.Headroom, Prices: nodePrices(cluster, prices)})
	result := solver.Place(moving, state)
	for _, fail := range result.Failed {
		cand.Reasons = append(cand.Reasons, fail.Pod+" cannot be placed: "+join(fail.Reasons))
	}
	for _, place := range result.Placements {
		cand.Placements = append(cand.Placements, Placement{Pod: place.Pod, From: original[place.Pod], To: place.Node, Reason: place.Reason})
	}
	success := len(cand.Reasons) == 0 && len(result.Failed) == 0
	if success {
		cand.Removable = true
		cand.Reasons = []string{"all movable pods have a feasible placement under supported constraints"}
		for _, name := range nodes {
			if n, ok := findNode(cluster, name); ok {
				cand.ReclaimCPU += n.Allocatable.CPUMillis
				cand.ReclaimMemory += n.Allocatable.MemoryBytes
			}
		}
		if prices != nil {
			var sum float64
			ok := true
			for _, name := range nodes {
				h, priced, note := nodeHourly(name, cluster, prices)
				if note != "" {
					cand.Reasons = append(cand.Reasons, note)
				}
				if !priced {
					ok = false
				}
				sum += h
			}
			if ok {
				cand.EstimatedHourly = &sum
			}
		}
	} else {
		cand.Confidence = ConfidenceNone
	}
	if len(cand.Reasons) == 0 {
		cand.Reasons = []string{"consolidation blocked without a recorded placement"}
	}
	if !success || !keep {
		for _, place := range result.Placements {
			if p, ok := podByKey(cluster, place.Pod); ok {
				state.Unplace(p)
			}
		}
		for _, p := range moving {
			state.PlaceKnown(p, original[p.Key])
		}
		state.IgnoreNodes = prevIgnore
	}
	sort.Strings(cand.MovedPods)
	return cand
}

func podByKey(cluster schedule.Cluster, key string) (schedule.Pod, bool) {
	for _, p := range cluster.Pods {
		if p.Key == key {
			return p, true
		}
	}
	return schedule.Pod{}, false
}

func cloneIgnore(in map[string]struct{}) map[string]struct{} {
	out := map[string]struct{}{}
	for k := range in {
		out[k] = struct{}{}
	}
	return out
}

func fragmentation(cluster schedule.Cluster, state *schedule.EvalState, prices *pricing.File, opts Options) []NodeView {
	var out []NodeView
	for _, n := range cluster.Nodes {
		used := state.Used[n.Name]
		view := NodeView{
			Name:                 n.Name,
			Ready:                n.Ready,
			ControlPlane:         n.ControlPlane,
			AllocatableCPUMillis: n.Allocatable.CPUMillis,
			RequestedCPUMillis:   used.CPUMillis,
			AllocatableMemory:    n.Allocatable.MemoryBytes,
			RequestedMemory:      used.MemoryBytes,
		}
		if n.Allocatable.CPUMillis > 0 {
			view.CPUUtilization = float64(used.CPUMillis) / float64(n.Allocatable.CPUMillis)
			view.CPUFragmentation = 1 - view.CPUUtilization
		}
		if n.Allocatable.MemoryBytes > 0 {
			view.MemoryUtilization = float64(used.MemoryBytes) / float64(n.Allocatable.MemoryBytes)
			view.MemoryFragmentation = 1 - view.MemoryUtilization
		}
		view.StrandedCPUMillis = n.Allocatable.CPUMillis - used.CPUMillis
		view.StrandedMemoryBytes = n.Allocatable.MemoryBytes - used.MemoryBytes
		view.Underutilized = n.Ready && !n.ControlPlane && view.CPUUtilization < opts.UnderutilizedBelow && view.MemoryUtilization < opts.UnderutilizedBelow
		if prices != nil {
			if h, ok, _ := nodeHourly(n.Name, cluster, prices); ok {
				view.HourlyCost = &h
			}
		}
		out = append(out, view)
	}
	return out
}

func rankedCandidates(nodes []NodeView) []string {
	var names []string
	type pair struct {
		name string
		util float64
	}
	var rows []pair
	for _, n := range nodes {
		if n.ControlPlane || !n.Ready {
			continue
		}
		rows = append(rows, pair{name: n.Name, util: n.CPUUtilization + n.MemoryUtilization})
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].util != rows[j].util {
			return rows[i].util < rows[j].util
		}
		return rows[i].name < rows[j].name
	})
	for _, r := range rows {
		names = append(names, r.name)
	}
	return names
}

func findNode(c schedule.Cluster, name string) (schedule.Node, bool) {
	for _, n := range c.Nodes {
		if n.Name == name {
			return n, true
		}
	}
	return schedule.Node{}, false
}

func joinNodes(nodes []string) string {
	if len(nodes) == 1 {
		return nodes[0]
	}
	return fmt.Sprintf("%v", nodes)
}

func join(in []string) string {
	out := ""
	for i, s := range in {
		if i > 0 {
			out += "; "
		}
		out += s
	}
	return out
}
