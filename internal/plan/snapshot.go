package plan

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/kubepulse/kubepulse/pkg/model"
)

// CloneSnapshot returns a deep copy so scenario mutations never touch the baseline.
func CloneSnapshot(snap *model.Snapshot) *model.Snapshot {
	if snap == nil {
		return nil
	}
	b, err := json.Marshal(snap)
	if err != nil {
		cp := *snap
		return &cp
	}
	var out model.Snapshot
	if err := json.Unmarshal(b, &out); err != nil {
		cp := *snap
		return &cp
	}
	return &out
}

func SnapshotDigest(snap *model.Snapshot) string {
	if snap == nil {
		return ""
	}
	type view struct {
		CollectedAt time.Time
		ClusterID   string
		Nodes       []string
		Pods        []string
	}
	v := view{CollectedAt: snap.CollectedAt, ClusterID: snap.Cluster.ID}
	for _, n := range snap.Nodes {
		v.Nodes = append(v.Nodes, n.Name)
	}
	for _, p := range snap.Pods {
		v.Pods = append(v.Pods, p.Ref.Namespace+"/"+p.Ref.Name)
	}
	sort.Strings(v.Nodes)
	sort.Strings(v.Pods)
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

func BaselineFrom(snap *model.Snapshot) BaselineIdentity {
	b := BaselineIdentity{}
	if snap == nil {
		return b
	}
	b.ClusterID = snap.Cluster.ID
	b.Context = snap.Context
	b.CollectedAt = snap.CollectedAt
	b.ObservationWindow = snap.Window
	b.SnapshotDigest = SnapshotDigest(snap)
	b.NodeCount = len(snap.Nodes)
	b.PodCount = len(snap.Pods)
	if snap.Scheduling != nil {
		b.SchedulingComplete = snap.Scheduling.Complete
	}
	return b
}

// ApplyRightsizing mutates a cloned snapshot's pod requests from accepted patches.
func ApplyRightsizing(snap *model.Snapshot, patches []WorkloadPatch, policy Policy) (cpuSave, memSave int64) {
	if snap == nil {
		return 0, 0
	}
	byKey := map[string]WorkloadPatch{}
	for _, p := range patches {
		if p.Withheld || p.Workload.Name == "" {
			continue
		}
		key := p.Workload.Namespace + "/" + p.Workload.Kind + "/" + p.Workload.Name + "/" + p.Container
		byKey[key] = p
	}
	for i := range snap.Pods {
		pod := &snap.Pods[i]
		wl := pod.Workload
		if wl.Name == "" {
			wl = model.ObjectRef{Kind: "Pod", Namespace: pod.Ref.Namespace, Name: pod.Ref.Name}
		}
		if protectedWorkload(policy, wl) || protectedNamespace(policy, pod.Ref.Namespace) {
			continue
		}
		for j := range pod.Containers {
			c := &pod.Containers[j]
			key := wl.Namespace + "/" + wl.Kind + "/" + wl.Name + "/" + c.Name
			p, ok := byKey[key]
			if !ok {
				continue
			}
			if p.CPURequest != nil && c.Resources.Requests.CPUMillis != nil {
				cur := *c.Resources.Requests.CPUMillis
				next := clampReduction(cur, *p.CPURequest, policy.MaxCPUReductionPct)
				if next < cur {
					cpuSave += cur - next
					c.Resources.Requests.CPUMillis = int64Ptr(next)
				}
			}
			if p.MemoryRequest != nil && c.Resources.Requests.MemoryBytes != nil {
				cur := *c.Resources.Requests.MemoryBytes
				next := clampReduction(cur, *p.MemoryRequest, policy.MaxMemoryReductionPct)
				if next < cur {
					memSave += cur - next
					c.Resources.Requests.MemoryBytes = int64Ptr(next)
				}
			}
		}
	}
	return cpuSave, memSave
}

func clampReduction(current, recommended int64, maxPct float64) int64 {
	if recommended >= current || current <= 0 {
		return current
	}
	floor := current - int64(float64(current)*maxPct/100.0)
	if floor < 1 {
		floor = 1
	}
	if recommended < floor {
		return floor
	}
	return recommended
}

func protectedNamespace(p Policy, ns string) bool {
	for _, x := range p.ProtectedNamespaces {
		if x == ns {
			return true
		}
	}
	return false
}

func protectedWorkload(p Policy, wl model.ObjectRef) bool {
	key := wl.Namespace + "/" + wl.Kind + "/" + wl.Name
	for _, x := range p.ProtectedWorkloads {
		if strings.EqualFold(x, key) {
			return true
		}
	}
	return false
}

func int64Ptr(v int64) *int64 { return &v }

func workerNodeCount(snap *model.Snapshot) int {
	n := 0
	for _, node := range snap.Nodes {
		if isControlPlane(node) {
			continue
		}
		n++
	}
	return n
}

func isControlPlane(n model.NodeInventory) bool {
	if n.Labels == nil {
		return false
	}
	if _, ok := n.Labels["node-role.kubernetes.io/control-plane"]; ok {
		return true
	}
	if _, ok := n.Labels["node-role.kubernetes.io/master"]; ok {
		return true
	}
	return false
}

func formatWorkloadKey(wl model.ObjectRef) string {
	return fmt.Sprintf("%s/%s/%s", wl.Namespace, wl.Kind, wl.Name)
}
