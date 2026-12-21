package index

import (
	"fmt"
	"testing"

	"github.com/kubepulse/kubepulse/internal/schedule"
)

func TestBestFirstMatchesFullScan(t *testing.T) {
	cluster := schedule.Cluster{Complete: true}
	for i := 0; i < 6; i++ {
		name := string(rune('a' + i))
		cluster.Nodes = append(cluster.Nodes, schedule.Node{
			Name: name, Ready: true,
			Allocatable: schedule.Resources{CPUMillis: int64(1000 + i*50), MemoryBytes: int64(2000 + i*80)},
		})
	}
	pod := schedule.Pod{Key: "ns/p", Request: schedule.Resources{CPUMillis: 120, MemoryBytes: 200}}
	cluster.Pods = []schedule.Pod{pod}
	eng := New(cluster, 0)
	id, _ := eng.PodID("ns/p")
	fast, _ := eng.chooseBestFirst(id, false)
	slow, _ := eng.chooseUnconstrained(id, BestFit)
	if fast != slow {
		t.Fatalf("best-first=%d full-scan=%d", fast, slow)
	}
}

func TestChooseUsesBestFirstOnLargeClusters(t *testing.T) {
	cluster := schedule.Cluster{Complete: true}
	for i := 0; i < 160; i++ {
		cluster.Nodes = append(cluster.Nodes, schedule.Node{
			Name:        fmt.Sprintf("n-%03d", i),
			Ready:       true,
			Allocatable: schedule.Resources{CPUMillis: int64(800 + (i%11)*40), MemoryBytes: int64(1600 + (i%7)*80)},
		})
	}
	cluster.Pods = []schedule.Pod{
		{Key: "ns/p", Request: schedule.Resources{CPUMillis: 120, MemoryBytes: 200}},
		{Key: "ns/q", Request: schedule.Resources{CPUMillis: 90, MemoryBytes: 160}},
	}
	eng := New(cluster, 0)
	p, _ := eng.PodID("ns/p")
	fast, _ := eng.choose(p, BestFit)
	slow, _ := eng.chooseUnconstrained(p, BestFit)
	if fast != slow {
		t.Fatalf("choose best-first=%d full-scan=%d", fast, slow)
	}
	eng.place(p, fast)
	q, _ := eng.PodID("ns/q")
	fast, _ = eng.choose(q, BestFit)
	slow, _ = eng.chooseUnconstrained(q, BestFit)
	if fast != slow {
		t.Fatalf("after place choose best-first=%d full-scan=%d", fast, slow)
	}
}

func TestScoreOrderUpdatesAfterPlace(t *testing.T) {
	cluster := schedule.Cluster{Complete: true, Nodes: []schedule.Node{
		{Name: "a", Ready: true, Allocatable: schedule.Resources{CPUMillis: 500, MemoryBytes: 500}},
		{Name: "b", Ready: true, Allocatable: schedule.Resources{CPUMillis: 500, MemoryBytes: 500}},
	}, Pods: []schedule.Pod{
		{Key: "ns/p", Request: schedule.Resources{CPUMillis: 100, MemoryBytes: 100}},
		{Key: "ns/q", Request: schedule.Resources{CPUMillis: 100, MemoryBytes: 100}},
	}}
	eng := New(cluster, 0)
	p, _ := eng.PodID("ns/p")
	q, _ := eng.PodID("ns/q")
	first, _ := eng.chooseBestFirst(p, false)
	eng.place(p, first)
	fast, _ := eng.chooseBestFirst(q, false)
	slow, _ := eng.chooseUnconstrained(q, BestFit)
	if fast != slow {
		t.Fatalf("after place best-first=%d full-scan=%d", fast, slow)
	}
	if fast != first {
		t.Fatal("best fit should keep packing onto the tighter feasible node")
	}
}

func TestChooseBestFirstMatchesFullScanOnLargeCluster(t *testing.T) {
	cluster := schedule.Cluster{Complete: true}
	for i := 0; i < 160; i++ {
		cluster.Nodes = append(cluster.Nodes, schedule.Node{
			Name:  "n" + string(rune('A'+i%26)) + string(rune('0'+i/26)),
			Ready: true,
			Allocatable: schedule.Resources{
				CPUMillis:   int64(2000 + (i%9)*100),
				MemoryBytes: int64(4000 + (i%7)*200),
			},
		})
	}
	cluster.Pods = []schedule.Pod{
		{Key: "ns/p", Request: schedule.Resources{CPUMillis: 150, MemoryBytes: 180}},
		{Key: "ns/q", Request: schedule.Resources{CPUMillis: 150, MemoryBytes: 180}},
		{Key: "ns/r", Request: schedule.Resources{CPUMillis: 150, MemoryBytes: 180}},
	}
	fast := New(cluster, 0)
	slow := New(cluster, 0)
	for _, key := range []string{"ns/p", "ns/q", "ns/r"} {
		id, _ := fast.PodID(key)
		got, _ := fast.choose(id, BestFit)
		want, _ := slow.chooseUnconstrained(id, BestFit)
		if got != want {
			t.Fatalf("%s best-first=%d full-scan=%d", key, got, want)
		}
		fast.place(id, got)
		slow.place(id, want)
	}
}
