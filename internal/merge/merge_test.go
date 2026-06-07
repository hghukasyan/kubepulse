package merge

import (
	"testing"
	"time"

	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestMergeMatchesIdentityAndRejectsForeignCluster(t *testing.T) {
	pods := []model.PodInventory{{
		Ref:        model.ObjectRef{Namespace: "prod", Name: "api-1", UID: "uid-1"},
		Containers: []model.ContainerSpec{{Name: "app"}},
		Statuses: []model.ContainerStatus{{
			Name: "app", ContainerID: "containerd://aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", RestartCount: 2,
		}},
	}}
	usage := uint64(1000)
	snap := &model.AgentSnapshot{
		SchemaVersion: 2,
		Kind:          model.TelemetryKind,
		Cluster:       model.ClusterIdentity{ID: "cluster-a"},
		Node:          model.NodeIdentity{Name: "n1"},
		CollectedAt:   time.Now().UTC(),
		Samples: []model.AgentSample{
			{Timestamp: time.Now().UTC(), ClusterID: "cluster-a", PodUID: "uid-1", ContainerID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", CPU: model.CPUStats{UsageUsec: &usage}},
			{Timestamp: time.Now().UTC(), ClusterID: "cluster-a", PodUID: "uid-1", ContainerID: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
		},
	}
	res, err := AgentSnapshots(pods, []*model.AgentSnapshot{snap}, Options{ClusterID: "cluster-a"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Samples) != 1 || res.Samples[0].Container != "app" || res.Samples[0].RestartCount != 2 {
		t.Fatalf("%+v", res)
	}
	snap.Cluster.ID = "cluster-b"
	if _, err := AgentSnapshots(pods, []*model.AgentSnapshot{snap}, Options{ClusterID: "cluster-a"}); err == nil {
		t.Fatal("expected cluster mismatch")
	}
}

func TestStaleDropped(t *testing.T) {
	snap := &model.AgentSnapshot{
		SchemaVersion: 2,
		Cluster:       model.ClusterIdentity{ID: "c"},
		CollectedAt:   time.Now().Add(-time.Hour),
		Samples:       []model.AgentSample{{PodUID: "u", ContainerID: "a"}},
	}
	res, err := AgentSnapshots(nil, []*model.AgentSnapshot{snap}, Options{ClusterID: "c", Now: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Samples) != 0 {
		t.Fatal("stale samples should be dropped")
	}
}

func TestDeletedAndRestartedIdentitiesDropped(t *testing.T) {
	pods := []model.PodInventory{{
		Ref:        model.ObjectRef{Namespace: "prod", Name: "api-2", UID: "uid-new"},
		Containers: []model.ContainerSpec{{Name: "app"}},
		Statuses: []model.ContainerStatus{{
			Name: "app", ContainerID: "containerd://cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc", RestartCount: 1,
		}},
	}}
	snap := &model.AgentSnapshot{
		SchemaVersion: 2,
		Cluster:       model.ClusterIdentity{ID: "c"},
		CollectedAt:   time.Now().UTC(),
		Samples: []model.AgentSample{
			{Timestamp: time.Now().UTC(), ClusterID: "c", PodUID: "uid-old", ContainerID: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
			{Timestamp: time.Now().UTC(), ClusterID: "c", PodUID: "uid-new", ContainerID: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
			{Timestamp: time.Now().UTC(), ClusterID: "c", PodUID: "uid-new", ContainerID: "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"},
		},
	}
	res, err := AgentSnapshots(pods, []*model.AgentSnapshot{snap}, Options{ClusterID: "c"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Samples) != 1 || res.Samples[0].PodUID != "uid-new" || res.Samples[0].RestartCount != 1 {
		t.Fatalf("%+v", res.Samples)
	}
}

func TestDuplicateDropped(t *testing.T) {
	ts := time.Now().UTC()
	pods := []model.PodInventory{{
		Ref:        model.ObjectRef{Namespace: "prod", Name: "api-1", UID: "uid-1"},
		Containers: []model.ContainerSpec{{Name: "app"}},
		Statuses:   []model.ContainerStatus{{Name: "app", ContainerID: "id1"}},
	}}
	sample := model.AgentSample{Timestamp: ts, ClusterID: "c", PodUID: "uid-1", ContainerID: "id1"}
	snap := &model.AgentSnapshot{SchemaVersion: 2, Cluster: model.ClusterIdentity{ID: "c"}, CollectedAt: ts, Samples: []model.AgentSample{sample, sample}}
	res, err := AgentSnapshots(pods, []*model.AgentSnapshot{snap}, Options{ClusterID: "c", Now: ts})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Samples) != 1 {
		t.Fatalf("duplicates=%d", len(res.Samples))
	}
}
