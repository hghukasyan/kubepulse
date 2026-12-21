package schedule

import (
	"fmt"

	"github.com/kubepulse/kubepulse/pkg/model"
)

type Stats struct {
	FeasibleCalls   int64
	Rejected        int64
	NodeComparisons int64
	MapLookups      int64
	AffinityChecks  int64
	TopologyChecks  int64
	ResourceChecks  int64
}

type EvalState struct {
	Cluster     Cluster
	Headroom    float64
	Assigned    map[string]string
	Used        map[string]Resources
	HostPorts   map[string]map[string]struct{}
	IgnoreNodes map[string]struct{}
	Stats       Stats
}

func NewState(c Cluster, headroom float64) *EvalState {
	st := &EvalState{
		Cluster:     c,
		Headroom:    headroom,
		Assigned:    map[string]string{},
		Used:        map[string]Resources{},
		HostPorts:   map[string]map[string]struct{}{},
		IgnoreNodes: map[string]struct{}{},
	}
	for _, n := range c.Nodes {
		st.Used[n.Name] = Resources{Extended: map[string]int64{}}
		st.HostPorts[n.Name] = map[string]struct{}{}
	}
	for _, p := range c.Pods {
		if p.NodeName == "" {
			continue
		}
		st.PlaceKnown(p, p.NodeName)
	}
	return st
}

func (st *EvalState) PlaceKnown(p Pod, node string) {
	st.Assigned[p.Key] = node
	st.Used[node] = st.Used[node].Add(p.Request)
	for _, hp := range p.HostPorts {
		st.HostPorts[node][hostPortKey(hp)] = struct{}{}
	}
}

func (st *EvalState) Unplace(p Pod) {
	node := st.Assigned[p.Key]
	if node == "" {
		return
	}
	delete(st.Assigned, p.Key)
	st.Used[node] = st.Used[node].Sub(p.Request)
	for _, hp := range p.HostPorts {
		delete(st.HostPorts[node], hostPortKey(hp))
	}
}

func hostPortKey(hp model.HostPort) string {
	proto := hp.Protocol
	if proto == "" {
		proto = "TCP"
	}
	return fmt.Sprintf("%s/%d/%s", proto, hp.Port, hp.HostIP)
}

func (st *EvalState) Remaining(node Node) Resources {
	alloc := node.Allocatable
	if st.Headroom > 0 && st.Headroom < 1 {
		alloc.CPUMillis = int64(float64(alloc.CPUMillis) * (1 - st.Headroom))
		alloc.MemoryBytes = int64(float64(alloc.MemoryBytes) * (1 - st.Headroom))
	}
	return alloc.Sub(st.Used[node.Name])
}

func (st *EvalState) Feasible(p Pod, node Node) []string {
	st.Stats.FeasibleCalls++
	st.Stats.NodeComparisons++
	var reasons []string
	if _, skip := st.IgnoreNodes[node.Name]; skip {
		st.Stats.MapLookups++
		reasons = append(reasons, "node is excluded from this simulation")
	}
	if !node.Ready {
		reasons = append(reasons, "node is not ready")
	}
	if node.Unschedulable {
		reasons = append(reasons, "node is unschedulable")
	}
	if !st.Cluster.Complete && (len(p.Tolerations) > 0 || len(node.Taints) > 0 || p.Affinity != nil || len(p.Volumes) > 0) {
		reasons = append(reasons, "scheduling inventory is incomplete")
	}
	if len(p.Unsupported) > 0 {
		reasons = append(reasons, "unsupported constraints: "+join(p.Unsupported))
	}
	if !MatchNodeSelector(node, p.Selector) {
		reasons = append(reasons, "node selector does not match")
	}
	if p.Selector["kubernetes.io/arch"] != "" && node.Arch != "" && p.Selector["kubernetes.io/arch"] != node.Arch {
		reasons = append(reasons, "node architecture does not match")
	}
	if !MatchNodeAffinity(node, p.NodeAffinity) {
		reasons = append(reasons, "required node affinity does not match")
	}
	if !tolerates(p, node) {
		reasons = append(reasons, "taints are not tolerated")
	}
	st.Stats.ResourceChecks++
	if !p.Request.Fits(st.Remaining(node)) {
		reasons = append(reasons, "insufficient CPU, memory, or extended resources after headroom")
	}
	for _, hp := range p.HostPorts {
		st.Stats.MapLookups++
		if _, used := st.HostPorts[node.Name][hostPortKey(hp)]; used {
			reasons = append(reasons, fmt.Sprintf("host port %d is already in use", hp.Port))
		}
	}
	if why := st.volumeReasons(p, node); why != "" {
		reasons = append(reasons, why)
	}
	if p.Affinity != nil {
		st.Stats.AffinityChecks++
	}
	if why := st.affinityReasons(p, node); why != "" {
		reasons = append(reasons, why)
	}
	if len(p.Spread) > 0 {
		st.Stats.TopologyChecks++
	}
	if why := st.spreadReasons(p, node); why != "" {
		reasons = append(reasons, why)
	}
	if len(reasons) > 0 {
		st.Stats.Rejected++
	}
	return reasons
}

func tolerates(p Pod, node Node) bool {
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

func (st *EvalState) volumeReasons(p Pod, node Node) string {
	for _, ref := range p.Volumes {
		if ref.HostPath != "" {
			if p.NodeName != "" && p.NodeName != node.Name {
				return "hostPath volume pins the pod to its current node"
			}
		}
		if ref.ClaimName == "" {
			continue
		}
		vol, ok := st.lookupVolume(p.Namespace, ref.ClaimName)
		if !ok {
			return "persistent volume claim topology is unknown"
		}
		if vol.Local || vol.HostPath {
			if p.NodeName != "" && p.NodeName != node.Name {
				return "local or hostPath volume cannot move to another node"
			}
		}
		if !MatchVolumeAffinity(node, vol.NodeAffinity) {
			return "persistent volume node affinity does not match"
		}
	}
	return ""
}

func (st *EvalState) lookupVolume(ns, claim string) (model.VolumeInventory, bool) {
	for _, v := range st.Cluster.Volumes {
		if v.ClaimNamespace == ns && v.ClaimName == claim {
			return v, true
		}
	}
	return model.VolumeInventory{}, false
}

func (st *EvalState) affinityReasons(p Pod, node Node) string {
	if p.Affinity == nil {
		return ""
	}
	for _, term := range p.Affinity.Required {
		if !st.hasPeer(p, node, term) {
			return "required pod affinity is not satisfied"
		}
	}
	for _, term := range p.Affinity.AntiRequired {
		if st.hasPeer(p, node, term) {
			return "required pod anti-affinity is violated"
		}
	}
	return ""
}

func (st *EvalState) hasPeer(p Pod, node Node, term model.PodAffinityTerm) bool {
	if term.TopologyKey == "" {
		return false
	}
	domain := node.Labels[term.TopologyKey]
	if term.TopologyKey == "kubernetes.io/hostname" && domain == "" {
		domain = node.Name
	}
	for _, other := range st.Cluster.Pods {
		if other.Key == p.Key {
			continue
		}
		assigned := st.Assigned[other.Key]
		if assigned == "" {
			continue
		}
		if len(term.Namespaces) > 0 && !contains(term.Namespaces, other.Namespace) {
			continue
		}
		if len(term.Namespaces) == 0 && other.Namespace != p.Namespace {
			continue
		}
		if !MatchSelector(other.Labels, term.LabelSelector) {
			continue
		}
		on := st.nodeByName(assigned)
		otherDomain := on.Labels[term.TopologyKey]
		if term.TopologyKey == "kubernetes.io/hostname" && otherDomain == "" {
			otherDomain = on.Name
		}
		if otherDomain == domain {
			return true
		}
	}
	return false
}

func (st *EvalState) spreadReasons(p Pod, node Node) string {
	for _, spread := range p.Spread {
		if spread.WhenUnsatisfiable != "" && spread.WhenUnsatisfiable != "DoNotSchedule" {
			continue
		}
		counts := map[string]int{}
		for _, other := range st.Cluster.Pods {
			if other.Key == p.Key {
				continue
			}
			assigned := st.Assigned[other.Key]
			if assigned == "" {
				continue
			}
			if other.Namespace != p.Namespace {
				continue
			}
			if !MatchSelector(other.Labels, spread.LabelSelector) {
				continue
			}
			on := st.nodeByName(assigned)
			domain := on.Labels[spread.TopologyKey]
			if spread.TopologyKey == "kubernetes.io/hostname" && domain == "" {
				domain = on.Name
			}
			counts[domain]++
		}
		target := node.Labels[spread.TopologyKey]
		if spread.TopologyKey == "kubernetes.io/hostname" && target == "" {
			target = node.Name
		}
		counts[target]++
		min, max := counts[target], counts[target]
		for _, n := range st.Cluster.Nodes {
			if _, skip := st.IgnoreNodes[n.Name]; skip {
				continue
			}
			domain := n.Labels[spread.TopologyKey]
			if spread.TopologyKey == "kubernetes.io/hostname" && domain == "" {
				domain = n.Name
			}
			c := counts[domain]
			if c < min {
				min = c
			}
			if c > max {
				max = c
			}
		}
		if max-min > spread.MaxSkew {
			return "topology spread maxSkew would be exceeded"
		}
	}
	return ""
}

func (st *EvalState) nodeByName(name string) Node {
	for _, n := range st.Cluster.Nodes {
		if n.Name == name {
			return n
		}
	}
	return Node{Name: name, Labels: map[string]string{}}
}

func join(in []string) string {
	out := ""
	for i, s := range in {
		if i > 0 {
			out += ","
		}
		out += s
	}
	return out
}
