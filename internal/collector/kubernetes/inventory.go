package kubernetes

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"

	"github.com/kubepulse/kubepulse/internal/quantity"
	"github.com/kubepulse/kubepulse/pkg/model"
)

type InventoryOptions struct {
	Namespace     string
	LabelSelector string
}

type Inventory struct {
	Cluster    model.ClusterIdentity
	Nodes      []model.NodeInventory
	Pods       []model.PodInventory
	Workloads  []model.WorkloadInventory
	HPAs       map[string]string
	VPAs       map[string]string
	Scheduling model.SchedulingInventory
}

func Discover(ctx context.Context, c *Clients, opts InventoryOptions) (Inventory, error) {
	listOpts := metav1.ListOptions{}
	if opts.LabelSelector != "" {
		if _, err := labels.Parse(opts.LabelSelector); err != nil {
			return Inventory{}, fmt.Errorf("invalid label selector: %w", err)
		}
		listOpts.LabelSelector = opts.LabelSelector
	}

	nodeList, err := c.Core.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return Inventory{}, fmt.Errorf("list nodes: %w", err)
	}
	ns := opts.Namespace
	if ns == "" {
		ns = metav1.NamespaceAll
	}
	podList, err := c.Core.CoreV1().Pods(ns).List(ctx, listOpts)
	if err != nil {
		return Inventory{}, fmt.Errorf("list pods: %w", err)
	}

	inv := Inventory{
		Nodes: make([]model.NodeInventory, 0, len(nodeList.Items)),
		Pods:  make([]model.PodInventory, 0, len(podList.Items)),
		HPAs:  map[string]string{},
		VPAs:  map[string]string{},
	}
	if nsObj, err := c.Core.CoreV1().Namespaces().Get(ctx, "kube-system", metav1.GetOptions{}); err == nil {
		inv.Cluster = model.ClusterIdentity{ID: string(nsObj.UID), Context: c.Context, Server: c.Config.Host}
	} else {
		inv.Cluster = model.ClusterIdentity{ID: c.Context, Context: c.Context, Server: c.Config.Host}
	}
	if hpas, err := c.Core.AutoscalingV2().HorizontalPodAutoscalers(ns).List(ctx, metav1.ListOptions{}); err == nil {
		for i := range hpas.Items {
			h := &hpas.Items[i]
			inv.HPAs[h.Namespace+"/"+h.Spec.ScaleTargetRef.Kind+"/"+h.Spec.ScaleTargetRef.Name] = h.Name
		}
	}
	listVPAs(ctx, c, ns, inv.HPAs, inv.VPAs)
	for i := range nodeList.Items {
		inv.Nodes = append(inv.Nodes, convertNode(&nodeList.Items[i]))
	}

	rsMap, depMap, stsSet, dsSet := map[string]model.ObjectRef{}, map[string]model.ObjectRef{}, map[string]struct{}{}, map[string]struct{}{}
	if rss, err := c.Core.AppsV1().ReplicaSets(ns).List(ctx, metav1.ListOptions{}); err == nil {
		for i := range rss.Items {
			rs := &rss.Items[i]
			ref := model.ObjectRef{Kind: "ReplicaSet", Namespace: rs.Namespace, Name: rs.Name, UID: string(rs.UID)}
			if owner := controllerOwner(rs.OwnerReferences); owner != nil && owner.Kind == "Deployment" {
				depMap[rs.Namespace+"/"+rs.Name] = model.ObjectRef{Kind: "Deployment", Namespace: rs.Namespace, Name: owner.Name, UID: string(owner.UID)}
			}
			rsMap[rs.Namespace+"/"+rs.Name] = ref
		}
	}
	if stss, err := c.Core.AppsV1().StatefulSets(ns).List(ctx, metav1.ListOptions{}); err == nil {
		for i := range stss.Items {
			sts := &stss.Items[i]
			stsSet[sts.Namespace+"/"+sts.Name] = struct{}{}
			inv.Workloads = append(inv.Workloads, model.WorkloadInventory{
				Ref:      model.ObjectRef{Kind: "StatefulSet", Namespace: sts.Namespace, Name: sts.Name, UID: string(sts.UID)},
				Replicas: deref32(sts.Spec.Replicas),
				Ready:    sts.Status.ReadyReplicas,
			})
		}
	}
	if dss, err := c.Core.AppsV1().DaemonSets(ns).List(ctx, metav1.ListOptions{}); err == nil {
		for i := range dss.Items {
			ds := &dss.Items[i]
			dsSet[ds.Namespace+"/"+ds.Name] = struct{}{}
			inv.Workloads = append(inv.Workloads, model.WorkloadInventory{
				Ref:      model.ObjectRef{Kind: "DaemonSet", Namespace: ds.Namespace, Name: ds.Name, UID: string(ds.UID)},
				Replicas: ds.Status.DesiredNumberScheduled,
				Ready:    ds.Status.NumberReady,
			})
		}
	}
	if deps, err := c.Core.AppsV1().Deployments(ns).List(ctx, metav1.ListOptions{}); err == nil {
		for i := range deps.Items {
			d := &deps.Items[i]
			inv.Workloads = append(inv.Workloads, model.WorkloadInventory{
				Ref:      model.ObjectRef{Kind: "Deployment", Namespace: d.Namespace, Name: d.Name, UID: string(d.UID)},
				Replicas: deref32(d.Spec.Replicas),
				Ready:    d.Status.ReadyReplicas,
			})
		}
	}

	for i := range podList.Items {
		pod := convertPod(&podList.Items[i], depMap)
		inv.Pods = append(inv.Pods, pod)
	}
	inv.Scheduling = collectScheduling(ctx, c, ns, inv.Pods)
	return inv, nil
}

func listVPAs(ctx context.Context, c *Clients, ns string, autoscalers, vpas map[string]string) {
	path := "/apis/autoscaling.k8s.io/v1/verticalpodautoscalers"
	if ns != "" && ns != metav1.NamespaceAll {
		path = "/apis/autoscaling.k8s.io/v1/namespaces/" + ns + "/verticalpodautoscalers"
	}
	raw, err := c.Core.CoreV1().RESTClient().Get().AbsPath(path).DoRaw(ctx)
	if err != nil {
		return
	}
	var list struct {
		Items []struct {
			Metadata struct {
				Name      string `json:"name"`
				Namespace string `json:"namespace"`
			} `json:"metadata"`
			Spec struct {
				TargetRef struct {
					Kind string `json:"kind"`
					Name string `json:"name"`
				} `json:"targetRef"`
			} `json:"spec"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return
	}
	for _, item := range list.Items {
		key := "vpa/" + item.Metadata.Namespace + "/" + item.Spec.TargetRef.Kind + "/" + item.Spec.TargetRef.Name
		vpas[key] = item.Metadata.Name
		autoscalers[key] = item.Metadata.Name
	}
}

func convertNode(n *corev1.Node) model.NodeInventory {
	ready := false
	for _, c := range n.Status.Conditions {
		if c.Type == corev1.NodeReady && c.Status == corev1.ConditionTrue {
			ready = true
		}
	}
	out := model.NodeInventory{
		Name:                n.Name,
		Labels:              n.Labels,
		Allocatable:         resourceList(n.Status.Allocatable),
		Capacity:            resourceList(n.Status.Capacity),
		Ready:               ready,
		Kernel:              n.Status.NodeInfo.KernelVersion,
		OSImage:             n.Status.NodeInfo.OSImage,
		Arch:                n.Status.NodeInfo.Architecture,
		Unschedulable:       n.Spec.Unschedulable,
		ProviderID:          n.Spec.ProviderID,
		ExtendedAllocatable: extendedResources(n.Status.Allocatable),
	}
	if n.Labels != nil {
		if z := n.Labels["topology.kubernetes.io/zone"]; z != "" {
			out.Zone = z
		} else {
			out.Zone = n.Labels["failure-domain.beta.kubernetes.io/zone"]
		}
		if r := n.Labels["topology.kubernetes.io/region"]; r != "" {
			out.Region = r
		} else {
			out.Region = n.Labels["failure-domain.beta.kubernetes.io/region"]
		}
		if out.Arch == "" {
			out.Arch = n.Labels["kubernetes.io/arch"]
		}
	}
	for _, t := range n.Spec.Taints {
		out.Taints = append(out.Taints, model.Taint{Key: t.Key, Value: t.Value, Effect: string(t.Effect)})
	}
	if q, ok := n.Status.Allocatable[corev1.ResourceEphemeralStorage]; ok {
		v := q.Value()
		out.LocalStorageBytes = &v
	}
	for _, addr := range n.Status.Addresses {
		if addr.Type == corev1.NodeInternalIP {
			out.InternalIP = addr.Address
			break
		}
	}
	return out
}

func convertPod(p *corev1.Pod, depMap map[string]model.ObjectRef) model.PodInventory {
	out := model.PodInventory{
		Ref: model.ObjectRef{
			Kind:      "Pod",
			Namespace: p.Namespace,
			Name:      p.Name,
			UID:       string(p.UID),
		},
		NodeName: p.Spec.NodeName,
		Phase:    string(p.Status.Phase),
		QOSClass: string(p.Status.QOSClass),
		Labels:   p.Labels,
	}
	if p.Status.StartTime != nil {
		t := p.Status.StartTime.Time
		out.StartTime = &t
	}
	for _, o := range p.OwnerReferences {
		ref := model.ObjectRef{Kind: o.Kind, Namespace: p.Namespace, Name: o.Name, UID: string(o.UID)}
		out.Owners = append(out.Owners, ref)
	}
	out.Workload = resolveWorkload(p, depMap)
	for _, c := range p.Spec.Containers {
		out.Containers = append(out.Containers, model.ContainerSpec{
			Name:      c.Name,
			Resources: convertResources(c.Resources),
		})
	}
	attachPodScheduling(&out, p)
	for _, st := range p.Status.ContainerStatuses {
		cs := model.ContainerStatus{
			Name:         st.Name,
			ContainerID:  st.ContainerID,
			RestartCount: st.RestartCount,
			Ready:        st.Ready,
		}
		if st.LastTerminationState.Terminated != nil {
			cs.LastReason = st.LastTerminationState.Terminated.Reason
			if st.LastTerminationState.Terminated.Reason == "OOMKilled" {
				cs.OOMKilled = true
			}
		}
		if st.State.Terminated != nil && st.State.Terminated.Reason == "OOMKilled" {
			cs.OOMKilled = true
			cs.LastReason = "OOMKilled"
		}
		out.Statuses = append(out.Statuses, cs)
	}
	return out
}

func resolveWorkload(p *corev1.Pod, depMap map[string]model.ObjectRef) model.ObjectRef {
	owner := controllerOwner(p.OwnerReferences)
	if owner == nil {
		return model.ObjectRef{Kind: "Pod", Namespace: p.Namespace, Name: p.Name, UID: string(p.UID)}
	}
	if owner.Kind == "ReplicaSet" {
		if dep, ok := depMap[p.Namespace+"/"+owner.Name]; ok {
			return dep
		}
	}
	return model.ObjectRef{Kind: owner.Kind, Namespace: p.Namespace, Name: owner.Name, UID: string(owner.UID)}
}

func controllerOwner(refs []metav1.OwnerReference) *metav1.OwnerReference {
	for i := range refs {
		if refs[i].Controller != nil && *refs[i].Controller {
			return &refs[i]
		}
	}
	if len(refs) > 0 {
		return &refs[0]
	}
	return nil
}

func convertResources(r corev1.ResourceRequirements) model.ResourceRequirements {
	return model.ResourceRequirements{
		Requests: resourceList(r.Requests),
		Limits:   resourceList(r.Limits),
	}
}

func resourceList(rl corev1.ResourceList) model.ResourceValues {
	var out model.ResourceValues
	if q, ok := rl[corev1.ResourceCPU]; ok {
		v := q.MilliValue()
		out.CPUMillis = &v
	}
	if q, ok := rl[corev1.ResourceMemory]; ok {
		v := q.Value()
		out.MemoryBytes = &v
	}
	return out
}

func deref32(v *int32) int32 {
	if v == nil {
		return 1
	}
	return *v
}

func ContainerIDIndex(pods []model.PodInventory) map[string]model.PodInventory {
	out := make(map[string]model.PodInventory)
	for _, p := range pods {
		out[p.Ref.UID] = p
		for _, st := range p.Statuses {
			id := st.ContainerID
			if i := strings.Index(id, "://"); i >= 0 {
				id = id[i+3:]
			}
			if id != "" {
				out[id] = p
			}
		}
	}
	return out
}

func FormatResource(v *int64, cpu bool) string {
	if v == nil {
		return "-"
	}
	if cpu {
		return quantity.FormatCPU(*v)
	}
	return quantity.FormatMemory(*v)
}
