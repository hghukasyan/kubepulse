package index

import (
	"testing"

	"github.com/kubepulse/kubepulse/internal/schedule"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func FuzzFeasibleAgreesWithReference(f *testing.F) {
	f.Add(int64(100), int64(200), true, false, "amd64")
	f.Add(int64(1900), int64(50), false, true, "arm64")
	f.Fuzz(func(t *testing.T, cpu, mem int64, ready, taint bool, arch string) {
		if cpu < 0 {
			cpu = -cpu
		}
		if mem < 0 {
			mem = -mem
		}
		if arch == "" {
			arch = "amd64"
		}
		node := schedule.Node{
			Name: "n1", Ready: ready, Arch: "amd64",
			Labels:      map[string]string{"kubernetes.io/arch": "amd64"},
			Allocatable: schedule.Resources{CPUMillis: 2000, MemoryBytes: 4 << 30},
		}
		if taint {
			node.Taints = []model.Taint{{Key: "dedicated", Value: "gpu", Effect: "NoSchedule"}}
		}
		pod := schedule.Pod{
			Key: "ns/p", Namespace: "ns",
			Request:  schedule.Resources{CPUMillis: cpu % 3000, MemoryBytes: (mem % 1024) << 20},
			Selector: map[string]string{"kubernetes.io/arch": arch},
		}
		cluster := schedule.Cluster{Complete: true, Nodes: []schedule.Node{node}, Pods: []schedule.Pod{pod}}
		ref := schedule.NewState(cluster, 0.10)
		eng := New(cluster, 0.10)
		want := len(ref.Feasible(pod, cluster.Nodes[0])) == 0
		got := len(eng.Feasible(pod.Key, "n1")) == 0
		if want != got {
			t.Fatalf("reference=%v indexed=%v ref=%v idx=%v", want, got, ref.Feasible(pod, cluster.Nodes[0]), eng.Feasible(pod.Key, "n1"))
		}
	})
}
