package schedule

import (
	"sort"

	"github.com/kubepulse/kubepulse/pkg/model"
)

func FromSnapshot(snap *model.Snapshot) Cluster {
	c := Cluster{Collected: snap != nil}
	if snap == nil {
		c.Notes = append(c.Notes, "snapshot is missing")
		return c
	}
	if snap.Scheduling != nil {
		c.Complete = snap.Scheduling.Complete
		c.Notes = append(c.Notes, snap.Scheduling.Notes...)
		c.PDBs = append([]model.PDBInventory{}, snap.Scheduling.PDBs...)
		c.Volumes = append([]model.VolumeInventory{}, snap.Scheduling.Volumes...)
	} else {
		c.Notes = append(c.Notes, "scheduling inventory is absent; taints, affinity, PDBs, and volumes cannot be treated as unconstrained")
	}
	for _, n := range snap.Nodes {
		c.Nodes = append(c.Nodes, convertNode(n))
	}
	sort.Slice(c.Nodes, func(i, j int) bool { return c.Nodes[i].Name < c.Nodes[j].Name })
	for _, p := range snap.Pods {
		if p.Phase == "Succeeded" || p.Phase == "Failed" {
			continue
		}
		c.Pods = append(c.Pods, convertPod(p))
	}
	sort.Slice(c.Pods, func(i, j int) bool { return c.Pods[i].Key < c.Pods[j].Key })
	return c
}

func convertNode(n model.NodeInventory) Node {
	out := Node{
		Name:          n.Name,
		Labels:        n.Labels,
		Ready:         n.Ready,
		Unschedulable: n.Unschedulable,
		Taints:        n.Taints,
		Arch:          n.Arch,
		Zone:          n.Zone,
		Allocatable: Resources{
			CPUMillis:   deref(n.Allocatable.CPUMillis),
			MemoryBytes: deref(n.Allocatable.MemoryBytes),
			Extended:    copyExt(n.ExtendedAllocatable),
		},
	}
	if n.Labels != nil {
		if _, ok := n.Labels["node-role.kubernetes.io/control-plane"]; ok {
			out.ControlPlane = true
		}
		if _, ok := n.Labels["node-role.kubernetes.io/master"]; ok {
			out.ControlPlane = true
		}
		if out.Zone == "" {
			out.Zone = n.Labels["topology.kubernetes.io/zone"]
		}
		if out.Arch == "" {
			out.Arch = n.Labels["kubernetes.io/arch"]
		}
	}
	return out
}

func convertPod(p model.PodInventory) Pod {
	return Pod{
		Key:          p.Ref.Namespace + "/" + p.Ref.Name,
		Namespace:    p.Ref.Namespace,
		Name:         p.Ref.Name,
		NodeName:     p.NodeName,
		Labels:       p.Labels,
		Request:      EffectiveRequest(p),
		Selector:     p.NodeSelector,
		Tolerations:  p.Tolerations,
		NodeAffinity: p.NodeAffinity,
		Affinity:     p.PodAffinity,
		Spread:       p.TopologySpread,
		HostPorts:    p.HostPorts,
		Volumes:      p.Volumes,
		DaemonSet:    p.DaemonSet || p.Workload.Kind == "DaemonSet",
		Unsupported:  append([]string{}, p.Unsupported...),
		Phase:        p.Phase,
	}
}

func EffectiveRequest(p model.PodInventory) Resources {
	var cpu, mem int64
	ext := map[string]int64{}
	add := func(c model.ContainerSpec) {
		if c.Resources.Requests.CPUMillis != nil {
			cpu += *c.Resources.Requests.CPUMillis
		}
		if c.Resources.Requests.MemoryBytes != nil {
			mem += *c.Resources.Requests.MemoryBytes
		}
	}
	for _, c := range p.Containers {
		add(c)
	}
	for _, c := range p.InitContainers {
		if c.Sidecar {
			add(c)
		}
	}
	var initCPU, initMem int64
	for _, c := range p.InitContainers {
		if c.Sidecar {
			continue
		}
		if c.Resources.Requests.CPUMillis != nil && *c.Resources.Requests.CPUMillis > initCPU {
			initCPU = *c.Resources.Requests.CPUMillis
		}
		if c.Resources.Requests.MemoryBytes != nil && *c.Resources.Requests.MemoryBytes > initMem {
			initMem = *c.Resources.Requests.MemoryBytes
		}
	}
	if initCPU > cpu {
		cpu = initCPU
	}
	if initMem > mem {
		mem = initMem
	}
	if p.Overhead.CPUMillis != nil {
		cpu += *p.Overhead.CPUMillis
	}
	if p.Overhead.MemoryBytes != nil {
		mem += *p.Overhead.MemoryBytes
	}
	for k, v := range p.ExtendedRequests {
		ext[k] += v
	}
	return Resources{CPUMillis: cpu, MemoryBytes: mem, Extended: ext}
}

func deref(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}
