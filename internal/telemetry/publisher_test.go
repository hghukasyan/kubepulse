package telemetry

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/kubepulse/kubepulse/internal/history"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestPublisherBackpressure(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	p := NewPublisher(blockingTransport{started: started, release: release})
	p.Attempts = 1
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = p.Publish(context.Background(), "kubepulse", "n1", Payload{Snapshot: &model.AgentSnapshot{SchemaVersion: 2}}, 10)
	}()
	<-started
	if err := p.Publish(context.Background(), "kubepulse", "n1", Payload{Snapshot: &model.AgentSnapshot{SchemaVersion: 2}}, 10); err == nil {
		t.Fatal("expected backpressure")
	}
	close(release)
	wg.Wait()
	if p.Stats().Backpressure != 1 {
		t.Fatalf("stats=%+v", p.Stats())
	}
}

func TestSimulatedMultiNodePublishLoad(t *testing.T) {
	for _, nodes := range []int{10, 100, 1000} {
		client := fake.NewSimpleClientset(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "kubepulse"}})
		tr := NewConfigMapTransport(client, DefaultBudget)
		start := time.Now()
		var bytes int
		for i := 0; i < nodes; i++ {
			node := fmt.Sprintf("node-%d", i)
			snap := &model.AgentSnapshot{
				SchemaVersion: model.SchemaVersion,
				Kind:          model.TelemetryKind,
				Cluster:       model.ClusterIdentity{ID: "c1"},
				Node:          model.NodeIdentity{Name: node},
				CollectedAt:   time.Now().UTC(),
				Samples:       []model.AgentSample{{PodUID: "u", ContainerID: "c", ClusterID: "c1"}},
			}
			exp := &history.Export{SchemaVersion: 2, Kind: "kubepulse.history", Cluster: snap.Cluster, Node: snap.Node, Summaries: []history.WindowSummary{{Window: history.Window15m}}}
			if err := tr.Publish(context.Background(), "kubepulse", node, Payload{Snapshot: snap, Summary: exp}); err != nil {
				t.Fatal(err)
			}
			bytes += 256
		}
		elapsed := time.Since(start)
		bundle, err := tr.Fetch(context.Background(), "kubepulse")
		if err != nil {
			t.Fatal(err)
		}
		if len(bundle.Snapshots) != nodes {
			t.Fatalf("nodes=%d snapshots=%d", nodes, len(bundle.Snapshots))
		}
		t.Logf("simulated nodes=%d writes=%d elapsed=%s", nodes, nodes, elapsed)
		_ = bytes
	}
}

type blockingTransport struct {
	started chan struct{}
	release chan struct{}
}

func (b blockingTransport) Publish(context.Context, string, string, Payload) error {
	close(b.started)
	<-b.release
	return nil
}

func (b blockingTransport) Fetch(context.Context, string) (Bundle, error) {
	return Bundle{}, nil
}
