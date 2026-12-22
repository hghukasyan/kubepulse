package plan

import (
	"testing"
	"time"

	"github.com/kubepulse/kubepulse/pkg/model"
)

func FuzzClampReduction(f *testing.F) {
	f.Add(int64(1000), int64(100), 40.0)
	f.Add(int64(100), int64(200), 50.0)
	f.Add(int64(0), int64(0), 10.0)
	f.Fuzz(func(t *testing.T, current, recommended int64, maxPct float64) {
		if maxPct < 0 || maxPct > 100 || current < 0 || recommended < 0 {
			return
		}
		got := clampReduction(current, recommended, maxPct)
		if got > current && current > 0 {
			t.Fatalf("increased request %d -> %d", current, got)
		}
		if current > 0 && recommended < current {
			floor := current - int64(float64(current)*maxPct/100.0)
			if floor < 1 {
				floor = 1
			}
			if got < floor {
				t.Fatalf("below floor: got=%d floor=%d", got, floor)
			}
		}
	})
}

func FuzzSnapshotDigestStable(f *testing.F) {
	f.Add("a", "b")
	f.Fuzz(func(t *testing.T, n1, n2 string) {
		snap := &model.Snapshot{
			CollectedAt: time.Unix(1, 0).UTC(),
			Nodes:       []model.NodeInventory{{Name: n1}, {Name: n2}},
			Pods:        []model.PodInventory{{Ref: model.ObjectRef{Namespace: "ns", Name: n1}}},
		}
		a := SnapshotDigest(snap)
		b := SnapshotDigest(CloneSnapshot(snap))
		if a != b {
			t.Fatalf("%s != %s", a, b)
		}
	})
}
