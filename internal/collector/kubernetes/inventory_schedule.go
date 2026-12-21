package kubernetes

import (
	"context"

	corev1 "k8s.io/api/core/v1"
	policyv1 "k8s.io/api/policy/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/intstr"

	"github.com/kubepulse/kubepulse/pkg/model"
)

func attachPodScheduling(out *model.PodInventory, p *corev1.Pod) {
	out.NodeSelector = p.Spec.NodeSelector
	out.SchedulerName = p.Spec.SchedulerName
	if p.Spec.Priority != nil {
		v := *p.Spec.Priority
		out.Priority = &v
	}
	if owner := controllerOwner(p.OwnerReferences); owner != nil && owner.Kind == "DaemonSet" {
		out.DaemonSet = true
	}
	for _, c := range p.Spec.InitContainers {
		spec := model.ContainerSpec{Name: c.Name, Resources: convertResources(c.Resources)}
		if c.RestartPolicy != nil && *c.RestartPolicy == corev1.ContainerRestartPolicyAlways {
			spec.Sidecar = true
		}
		out.InitContainers = append(out.InitContainers, spec)
	}
	if p.Spec.Overhead != nil {
		out.Overhead = resourceList(p.Spec.Overhead)
	}
	for _, t := range p.Spec.Tolerations {
		tol := model.Toleration{Key: t.Key, Operator: string(t.Operator), Value: t.Value, Effect: string(t.Effect)}
		if t.TolerationSeconds != nil {
			v := *t.TolerationSeconds
			tol.TolerationSeconds = &v
		}
		out.Tolerations = append(out.Tolerations, tol)
	}
	if p.Spec.Affinity != nil {
		if p.Spec.Affinity.NodeAffinity != nil {
			na := &model.NodeAffinity{}
			if req := p.Spec.Affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution; req != nil {
				for _, term := range req.NodeSelectorTerms {
					na.Required = append(na.Required, convertNodeSelectorTerm(term))
				}
			}
			if len(p.Spec.Affinity.NodeAffinity.PreferredDuringSchedulingIgnoredDuringExecution) > 0 {
				na.Preferred = true
				out.Unsupported = append(out.Unsupported, "preferred-node-affinity")
			}
			out.NodeAffinity = na
		}
		pa := &model.PodAffinity{}
		if p.Spec.Affinity.PodAffinity != nil {
			for _, term := range p.Spec.Affinity.PodAffinity.RequiredDuringSchedulingIgnoredDuringExecution {
				pa.Required = append(pa.Required, convertPodAffinityTerm(term))
				if term.NamespaceSelector != nil {
					out.Unsupported = append(out.Unsupported, "pod-affinity-namespace-selector")
				}
			}
			if len(p.Spec.Affinity.PodAffinity.PreferredDuringSchedulingIgnoredDuringExecution) > 0 {
				pa.Preferred = true
				out.Unsupported = append(out.Unsupported, "preferred-pod-affinity")
			}
		}
		if p.Spec.Affinity.PodAntiAffinity != nil {
			for _, term := range p.Spec.Affinity.PodAntiAffinity.RequiredDuringSchedulingIgnoredDuringExecution {
				pa.AntiRequired = append(pa.AntiRequired, convertPodAffinityTerm(term))
				if term.NamespaceSelector != nil {
					out.Unsupported = append(out.Unsupported, "pod-anti-affinity-namespace-selector")
				}
			}
			if len(p.Spec.Affinity.PodAntiAffinity.PreferredDuringSchedulingIgnoredDuringExecution) > 0 {
				pa.Preferred = true
				out.Unsupported = append(out.Unsupported, "preferred-pod-anti-affinity")
			}
		}
		if len(pa.Required)+len(pa.AntiRequired) > 0 || pa.Preferred {
			out.PodAffinity = pa
		}
	}
	for _, c := range p.Spec.TopologySpreadConstraints {
		ts := model.TopologySpread{
			MaxSkew:           int(c.MaxSkew),
			TopologyKey:       c.TopologyKey,
			WhenUnsatisfiable: string(c.WhenUnsatisfiable),
			MinDomains:        c.MinDomains,
		}
		if c.LabelSelector != nil {
			sel := convertLabelSelector(c.LabelSelector)
			ts.LabelSelector = &sel
		}
		if c.WhenUnsatisfiable == corev1.ScheduleAnyway {
			out.Unsupported = append(out.Unsupported, "topology-spread-schedule-anyway")
		}
		if c.MinDomains != nil {
			out.Unsupported = append(out.Unsupported, "topology-spread-min-domains")
		}
		if len(c.MatchLabelKeys) > 0 {
			out.Unsupported = append(out.Unsupported, "topology-spread-match-label-keys")
		}
		if c.NodeAffinityPolicy != nil || c.NodeTaintsPolicy != nil {
			out.Unsupported = append(out.Unsupported, "topology-spread-node-policy")
		}
		out.TopologySpread = append(out.TopologySpread, ts)
	}
	for _, c := range append(append([]corev1.Container{}, p.Spec.InitContainers...), p.Spec.Containers...) {
		for _, port := range c.Ports {
			if port.HostPort > 0 {
				out.HostPorts = append(out.HostPorts, model.HostPort{Protocol: string(port.Protocol), Port: port.HostPort, HostIP: port.HostIP})
			}
		}
	}
	ext := map[string]int64{}
	addExt := func(rl corev1.ResourceList) {
		for name, q := range rl {
			if name == corev1.ResourceCPU || name == corev1.ResourceMemory || name == corev1.ResourceEphemeralStorage {
				continue
			}
			ext[string(name)] += q.Value()
		}
	}
	for _, c := range p.Spec.Containers {
		addExt(c.Resources.Requests)
	}
	if len(ext) > 0 {
		out.ExtendedRequests = ext
	}
	for _, v := range p.Spec.Volumes {
		ref := model.VolumeRef{Name: v.Name}
		if v.PersistentVolumeClaim != nil {
			ref.ClaimName = v.PersistentVolumeClaim.ClaimName
		}
		if v.HostPath != nil {
			ref.HostPath = v.HostPath.Path
		}
		if v.EmptyDir != nil {
			ref.EmptyDir = true
		}
		if v.CSI != nil || hasFlexVolume(v) {
			out.Unsupported = append(out.Unsupported, "csi-or-flexvolume")
		}
		out.Volumes = append(out.Volumes, ref)
	}
	if len(p.Spec.ResourceClaims) > 0 {
		out.Unsupported = append(out.Unsupported, "dynamic-resource-allocation")
	}
	if p.Spec.SchedulerName != "" && p.Spec.SchedulerName != "default-scheduler" {
		out.Unsupported = append(out.Unsupported, "custom-scheduler")
	}
}

func convertNodeSelectorTerm(term corev1.NodeSelectorTerm) model.NodeSelectorTerm {
	out := model.NodeSelectorTerm{}
	for _, e := range term.MatchExpressions {
		out.MatchExpressions = append(out.MatchExpressions, model.LabelSelectorRequirement{Key: e.Key, Operator: string(e.Operator), Values: append([]string{}, e.Values...)})
	}
	for _, e := range term.MatchFields {
		out.MatchFields = append(out.MatchFields, model.LabelSelectorRequirement{Key: e.Key, Operator: string(e.Operator), Values: append([]string{}, e.Values...)})
	}
	return out
}

func convertPodAffinityTerm(term corev1.PodAffinityTerm) model.PodAffinityTerm {
	out := model.PodAffinityTerm{TopologyKey: term.TopologyKey, Namespaces: append([]string{}, term.Namespaces...)}
	if term.LabelSelector != nil {
		sel := convertLabelSelector(term.LabelSelector)
		out.LabelSelector = &sel
	}
	return out
}

func convertLabelSelector(sel *metav1.LabelSelector) model.LabelSelector {
	out := model.LabelSelector{MatchLabels: sel.MatchLabels}
	for _, e := range sel.MatchExpressions {
		out.MatchExpressions = append(out.MatchExpressions, model.LabelSelectorRequirement{Key: e.Key, Operator: string(e.Operator), Values: append([]string{}, e.Values...)})
	}
	return out
}

func extendedResources(rl corev1.ResourceList) map[string]int64 {
	out := map[string]int64{}
	for name, q := range rl {
		if name == corev1.ResourceCPU || name == corev1.ResourceMemory || name == corev1.ResourcePods || name == corev1.ResourceEphemeralStorage {
			continue
		}
		out[string(name)] = q.Value()
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func collectScheduling(ctx context.Context, c *Clients, ns string, pods []model.PodInventory) model.SchedulingInventory {
	out := model.SchedulingInventory{Complete: true}
	pdbNS := ns
	if pdbNS == "" {
		pdbNS = metav1.NamespaceAll
	}
	if pdbs, err := c.Core.PolicyV1().PodDisruptionBudgets(pdbNS).List(ctx, metav1.ListOptions{}); err != nil {
		out.Complete = false
		out.Notes = append(out.Notes, "pod disruption budgets unavailable: "+err.Error())
	} else {
		for i := range pdbs.Items {
			out.PDBs = append(out.PDBs, convertPDB(&pdbs.Items[i]))
		}
	}
	pvcNS := ns
	if pvcNS == "" {
		pvcNS = metav1.NamespaceAll
	}
	pvcs, pvcErr := c.Core.CoreV1().PersistentVolumeClaims(pvcNS).List(ctx, metav1.ListOptions{})
	pvs, pvErr := c.Core.CoreV1().PersistentVolumes().List(ctx, metav1.ListOptions{})
	if pvcErr != nil {
		out.Complete = false
		out.Notes = append(out.Notes, "persistent volume claims unavailable: "+pvcErr.Error())
	}
	if pvErr != nil {
		out.Complete = false
		out.Notes = append(out.Notes, "persistent volumes unavailable: "+pvErr.Error())
	}
	pvByName := map[string]*corev1.PersistentVolume{}
	if pvErr == nil {
		for i := range pvs.Items {
			pvByName[pvs.Items[i].Name] = &pvs.Items[i]
		}
	}
	if pvcErr == nil {
		for i := range pvcs.Items {
			pvc := &pvcs.Items[i]
			vol := model.VolumeInventory{ClaimNamespace: pvc.Namespace, ClaimName: pvc.Name, VolumeName: pvc.Spec.VolumeName}
			if pvc.Spec.StorageClassName != nil {
				vol.StorageClass = *pvc.Spec.StorageClassName
			}
			if pv := pvByName[pvc.Spec.VolumeName]; pv != nil {
				if pv.Spec.Local != nil {
					vol.Local = true
				}
				if pv.Spec.HostPath != nil {
					vol.HostPath = true
				}
				if pv.Spec.NodeAffinity != nil && pv.Spec.NodeAffinity.Required != nil {
					for _, term := range pv.Spec.NodeAffinity.Required.NodeSelectorTerms {
						vol.NodeAffinity = append(vol.NodeAffinity, convertNodeSelectorTerm(term))
					}
				}
				if q, ok := pv.Spec.Capacity[corev1.ResourceStorage]; ok {
					vol.CapacityBytes = q.Value()
				}
			}
			out.Volumes = append(out.Volumes, vol)
		}
	}
	_ = pods
	if !out.Complete {
		out.Notes = append(out.Notes, "scheduling inventory incomplete; consolidation confidence is reduced")
	}
	return out
}

func hasFlexVolume(v corev1.Volume) bool {
	// FlexVolume is deprecated, but clusters can still report it and it remains
	// an unsupported scheduling constraint for consolidation.
	return v.VolumeSource.FlexVolume != nil //nolint:staticcheck
}

func convertPDB(p *policyv1.PodDisruptionBudget) model.PDBInventory {
	out := model.PDBInventory{Namespace: p.Namespace, Name: p.Name}
	if p.Spec.Selector != nil {
		sel := convertLabelSelector(p.Spec.Selector)
		out.Selector = &sel
	}
	if p.Spec.MinAvailable != nil {
		if p.Spec.MinAvailable.Type == intstr.String {
			out.MinAvailablePct = p.Spec.MinAvailable.StrVal
		} else {
			v := int32(p.Spec.MinAvailable.IntValue())
			out.MinAvailable = &v
		}
	}
	if p.Spec.MaxUnavailable != nil {
		if p.Spec.MaxUnavailable.Type == intstr.String {
			out.MaxUnavailablePct = p.Spec.MaxUnavailable.StrVal
		} else {
			v := int32(p.Spec.MaxUnavailable.IntValue())
			out.MaxUnavailable = &v
		}
	}
	return out
}
