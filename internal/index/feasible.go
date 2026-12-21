package index

import (
	"fmt"

	"github.com/kubepulse/kubepulse/internal/schedule"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func (e *Engine) Feasible(podKey, nodeName string) []string {
	podID, ok1 := e.podOf[podKey]
	nodeID, ok2 := e.nodeOf[nodeName]
	if !ok1 || !ok2 {
		return []string{"pod or node was not found"}
	}
	return e.feasible(podID, nodeID, true)
}

func (e *Engine) feasible(podID, nodeID int, explain bool) []string {
	e.Stats.FeasibleCalls++
	e.Stats.NodeComparisons++
	p := e.Cluster.Pods[podID]
	n := e.Cluster.Nodes[nodeID]
	var reasons []string
	add := func(msg string) {
		if explain {
			reasons = append(reasons, msg)
		} else if reasons == nil {
			reasons = []string{msg}
		}
	}
	if e.ignore.Has(nodeID) {
		add("node is excluded from this simulation")
	}
	if !n.Ready {
		add("node is not ready")
	}
	if n.Unschedulable {
		add("node is unschedulable")
	}
	if !e.Cluster.Complete && (len(p.Tolerations) > 0 || len(n.Taints) > 0 || p.Affinity != nil || len(p.Volumes) > 0) {
		add("scheduling inventory is incomplete")
	}
	if len(p.Unsupported) > 0 {
		add("unsupported constraints: " + joinComma(p.Unsupported))
	}
	if !schedule.MatchNodeSelector(n, p.Selector) {
		add("node selector does not match")
	}
	if p.Selector["kubernetes.io/arch"] != "" && n.Arch != "" && p.Selector["kubernetes.io/arch"] != n.Arch {
		add("node architecture does not match")
	}
	if !schedule.MatchNodeAffinity(n, p.NodeAffinity) {
		add("required node affinity does not match")
	}
	if !tolerates(p, n) {
		add("taints are not tolerated")
	}
	if !e.Fits(podID, nodeID) {
		add("insufficient CPU, memory, or extended resources after headroom")
	}
	for _, hp := range p.HostPorts {
		if _, used := e.hostPorts[nodeID][hostPortKey(hp)]; used {
			add(fmt.Sprintf("host port %d is already in use", hp.Port))
		}
	}
	if why := e.volumeReasons(p, n); why != "" {
		add(why)
	}
	if why := e.affinityReasons(podID, nodeID); why != "" {
		add(why)
	}
	if why := e.spreadReasons(podID, nodeID); why != "" {
		add(why)
	}
	if len(reasons) > 0 {
		e.Stats.Rejected++
	}
	return reasons
}

func (e *Engine) dynamicOK(podID, nodeID int) bool {
	p := e.Cluster.Pods[podID]
	if len(p.Unsupported) > 0 {
		return false
	}
	if !e.Cluster.Complete && (len(p.Tolerations) > 0 || len(e.Cluster.Nodes[nodeID].Taints) > 0 || p.Affinity != nil || len(p.Volumes) > 0) {
		return false
	}
	for _, hp := range p.HostPorts {
		if _, used := e.hostPorts[nodeID][hostPortKey(hp)]; used {
			return false
		}
	}
	if e.volumeReasons(p, e.Cluster.Nodes[nodeID]) != "" {
		return false
	}
	if e.affinityReasons(podID, nodeID) != "" {
		return false
	}
	if e.spreadReasons(podID, nodeID) != "" {
		return false
	}
	return true
}

func (e *Engine) volumeReasons(p schedule.Pod, node schedule.Node) string {
	for _, ref := range p.Volumes {
		if ref.HostPath != "" {
			if p.NodeName != "" && p.NodeName != node.Name {
				return "hostPath volume pins the pod to its current node"
			}
		}
		if ref.ClaimName == "" {
			continue
		}
		vol, ok := e.volumes[p.Namespace+"/"+ref.ClaimName]
		if !ok {
			return "persistent volume claim topology is unknown"
		}
		if vol.Local || vol.HostPath {
			if p.NodeName != "" && p.NodeName != node.Name {
				return "local or hostPath volume cannot move to another node"
			}
		}
		if !schedule.MatchVolumeAffinity(node, vol.NodeAffinity) {
			return "persistent volume node affinity does not match"
		}
	}
	return ""
}

func (e *Engine) affinityReasons(podID, nodeID int) string {
	p := e.Cluster.Pods[podID]
	if p.Affinity == nil {
		return ""
	}
	for _, term := range p.Affinity.Required {
		if !e.hasPeer(podID, nodeID, term) {
			return "required pod affinity is not satisfied"
		}
	}
	for _, term := range p.Affinity.AntiRequired {
		if e.hasPeer(podID, nodeID, term) {
			return "required pod anti-affinity is violated"
		}
	}
	return ""
}

func (e *Engine) hasPeer(podID, nodeID int, term model.PodAffinityTerm) bool {
	if term.TopologyKey == "" {
		return false
	}
	p := e.Cluster.Pods[podID]
	domain := topologyDomain(e.Cluster.Nodes[nodeID], term.TopologyKey)
	for i, other := range e.Cluster.Pods {
		if i == podID || e.assigned[i] < 0 {
			continue
		}
		if len(term.Namespaces) > 0 && !contains(term.Namespaces, other.Namespace) {
			continue
		}
		if len(term.Namespaces) == 0 && other.Namespace != p.Namespace {
			continue
		}
		if !schedule.MatchSelector(other.Labels, term.LabelSelector) {
			continue
		}
		if topologyDomain(e.Cluster.Nodes[e.assigned[i]], term.TopologyKey) == domain {
			return true
		}
	}
	return false
}

func (e *Engine) spreadReasons(podID, nodeID int) string {
	p := e.Cluster.Pods[podID]
	for _, spread := range p.Spread {
		if spread.WhenUnsatisfiable != "" && spread.WhenUnsatisfiable != "DoNotSchedule" {
			continue
		}
		counts := map[string]int{}
		for i, other := range e.Cluster.Pods {
			if i == podID || e.assigned[i] < 0 {
				continue
			}
			if other.Namespace != p.Namespace {
				continue
			}
			if !schedule.MatchSelector(other.Labels, spread.LabelSelector) {
				continue
			}
			counts[topologyDomain(e.Cluster.Nodes[e.assigned[i]], spread.TopologyKey)]++
		}
		target := topologyDomain(e.Cluster.Nodes[nodeID], spread.TopologyKey)
		counts[target]++
		min, max := counts[target], counts[target]
		for i, n := range e.Cluster.Nodes {
			if e.ignore.Has(i) {
				continue
			}
			c := counts[topologyDomain(n, spread.TopologyKey)]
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

func topologyDomain(n schedule.Node, key string) string {
	domain := n.Labels[key]
	if key == "kubernetes.io/hostname" && domain == "" {
		return n.Name
	}
	return domain
}

func contains(in []string, v string) bool {
	for _, s := range in {
		if s == v {
			return true
		}
	}
	return false
}

func joinComma(in []string) string {
	out := ""
	for i, s := range in {
		if i > 0 {
			out += ","
		}
		out += s
	}
	return out
}
