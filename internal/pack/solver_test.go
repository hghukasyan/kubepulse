package pack

import (
	"testing"

	"github.com/kubepulse/kubepulse/internal/schedule"
)

func TestBitsetAndDeterministicBFD(t *testing.T) {
	b := NewBitset(70)
	b.Set(1)
	b.Set(65)
	if !b.Has(1) || !b.Has(65) || b.Next(0) != 1 {
		t.Fatal("bitset failed")
	}
	cluster := schedule.Cluster{Complete: true, Nodes: []schedule.Node{
		{Name: "a", Ready: true, Allocatable: schedule.Resources{CPUMillis: 1000, MemoryBytes: 1000, Extended: map[string]int64{}}},
		{Name: "b", Ready: true, Allocatable: schedule.Resources{CPUMillis: 1000, MemoryBytes: 1000, Extended: map[string]int64{}}},
	}}
	pods := []schedule.Pod{
		{Key: "ns/p1", Request: schedule.Resources{CPUMillis: 400, MemoryBytes: 100, Extended: map[string]int64{}}},
		{Key: "ns/p2", Request: schedule.Resources{CPUMillis: 400, MemoryBytes: 100, Extended: map[string]int64{}}},
	}
	st := schedule.NewState(cluster, 0)
	res := New(cluster, Options{Strategy: BestFitDecreasing}).Place(pods, st)
	if len(res.Failed) != 0 || len(res.Placements) != 2 {
		t.Fatalf("%+v", res)
	}
	st2 := schedule.NewState(cluster, 0)
	res2 := New(cluster, Options{Strategy: BestFitDecreasing}).Place(pods, st2)
	if res.Placements[0] != res2.Placements[0] || res.Placements[1] != res2.Placements[1] {
		t.Fatalf("non-deterministic placement: %+v vs %+v", res.Placements, res2.Placements)
	}
}

func TestFirstFitAndCostAwarePlace(t *testing.T) {
	cluster := schedule.Cluster{Complete: true, Nodes: []schedule.Node{
		{Name: "cheap", Ready: true, Allocatable: schedule.Resources{CPUMillis: 1000, MemoryBytes: 1000, Extended: map[string]int64{}}},
		{Name: "fullish", Ready: true, Allocatable: schedule.Resources{CPUMillis: 1000, MemoryBytes: 1000, Extended: map[string]int64{}}},
	}}
	seed := schedule.Pod{Key: "ns/seed", NodeName: "fullish", Request: schedule.Resources{CPUMillis: 700, MemoryBytes: 100, Extended: map[string]int64{}}}
	cluster.Pods = []schedule.Pod{seed}
	pod := schedule.Pod{Key: "ns/p1", Request: schedule.Resources{CPUMillis: 200, MemoryBytes: 100, Extended: map[string]int64{}}}
	st := schedule.NewState(cluster, 0)
	ffd := New(cluster, Options{Strategy: FirstFitDecreasing}).Place([]schedule.Pod{pod}, st)
	if len(ffd.Placements) != 1 || ffd.Placements[0].Node != "cheap" {
		t.Fatalf("ffd=%+v", ffd.Placements)
	}
	st = schedule.NewState(cluster, 0)
	cost := New(cluster, Options{Strategy: CostAware, Prices: map[string]float64{"cheap": 0.4, "fullish": 0.1}}).Place([]schedule.Pod{pod}, st)
	if len(cost.Failed) != 0 || len(cost.Placements) != 1 {
		t.Fatalf("cost=%+v", cost)
	}
}
