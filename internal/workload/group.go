package workload

import "github.com/kubepulse/kubepulse/pkg/model"

type Key struct {
	Kind      string
	Namespace string
	Name      string
	Container string
}

func GroupPods(pods []model.PodInventory) map[Key][]model.PodInventory {
	out := map[Key][]model.PodInventory{}
	for _, p := range pods {
		for _, c := range p.Containers {
			k := Key{Kind: p.Workload.Kind, Namespace: p.Workload.Namespace, Name: p.Workload.Name, Container: c.Name}
			out[k] = append(out[k], p)
		}
	}
	return out
}

func ContainerSpec(p model.PodInventory, name string) (model.ContainerSpec, bool) {
	for _, c := range p.Containers {
		if c.Name == name {
			return c, true
		}
	}
	return model.ContainerSpec{}, false
}

func ContainerStatus(p model.PodInventory, name string) model.ContainerStatus {
	for _, s := range p.Statuses {
		if s.Name == name {
			return s
		}
	}
	return model.ContainerStatus{Name: name}
}

func SystemNamespace(ns string) bool {
	switch ns {
	case "kube-system", "kube-public", "kube-node-lease", "local-path-storage":
		return true
	default:
		return false
	}
}
