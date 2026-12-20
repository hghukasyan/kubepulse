package telemetry

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"

	"github.com/kubepulse/kubepulse/internal/history"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestPublishFetchRoundTrip(t *testing.T) {
	client := fake.NewSimpleClientset(&corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "kubepulse"}})
	snap := &model.AgentSnapshot{
		SchemaVersion: model.SchemaVersion,
		Kind:          model.TelemetryKind,
		Cluster:       model.ClusterIdentity{ID: "c1"},
		Node:          model.NodeIdentity{Name: "node-a"},
		CollectedAt:   time.Now().UTC(),
		Samples:       []model.AgentSample{{PodUID: "u", ContainerID: "cid", ClusterID: "c1"}},
	}
	exp := &history.Export{SchemaVersion: 2, Kind: "kubepulse.history", Cluster: snap.Cluster, Node: snap.Node}
	if err := Publish(context.Background(), client, "kubepulse", "node-a", snap, exp); err != nil {
		t.Fatal(err)
	}
	snap.Notes = []string{"updated"}
	if err := Publish(context.Background(), client, "kubepulse", "node-a", snap, exp); err != nil {
		t.Fatal(err)
	}
	bundle, err := Fetch(context.Background(), client, "kubepulse")
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Snapshots) != 1 || bundle.Snapshots[0].Notes[0] != "updated" {
		t.Fatalf("%+v", bundle)
	}
	if len(bundle.Exports) != 1 {
		t.Fatalf("exports=%d", len(bundle.Exports))
	}
}

func TestPublishTruncatesOversizedHistory(t *testing.T) {
	client := fake.NewSimpleClientset()
	snap := &model.AgentSnapshot{SchemaVersion: model.SchemaVersion, Kind: model.TelemetryKind, Node: model.NodeIdentity{Name: "n1"}}
	big := make([]byte, 3<<20)
	if _, err := rand.Read(big); err != nil {
		t.Fatal(err)
	}
	exp := &history.Export{SchemaVersion: 2, Kind: "kubepulse.history", Series: []history.SeriesFile{{Key: base64.StdEncoding.EncodeToString(big)}}}
	if err := Publish(context.Background(), client, "kubepulse", "n1", snap, exp); err != nil {
		t.Fatal(err)
	}
	cm, err := client.CoreV1().ConfigMaps("kubepulse").Get(context.Background(), ConfigMapName("n1"), metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := historyPayload(cm.Data)
	if err != nil {
		t.Fatal(err)
	}
	var got history.Export
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Truncated || !got.IncompleteCoverage || len(got.Series) != 0 || len(got.Summaries) != 0 {
		t.Fatalf("expected incomplete history, truncated=%v incomplete=%v series=%d summaries=%d", got.Truncated, got.IncompleteCoverage, len(got.Series), len(got.Summaries))
	}
	if payloadSize(cm.Data) > DefaultBudget {
		t.Fatalf("published payload exceeded budget: %d", payloadSize(cm.Data))
	}
}

func TestPublishCompressesOversizedCompactHistory(t *testing.T) {
	client := fake.NewSimpleClientset()
	snap := &model.AgentSnapshot{SchemaVersion: model.SchemaVersion, Kind: model.TelemetryKind, Node: model.NodeIdentity{Name: "n1"}, CollectedAt: time.Now().UTC()}
	big := make([]byte, 600<<10)
	for i := range big {
		big[i] = 'a'
	}
	exp := &history.Export{SchemaVersion: 2, Kind: "kubepulse.history", IncompleteReason: string(big), Summaries: []history.WindowSummary{{Window: history.Window15m}}}
	if err := Publish(context.Background(), client, "kubepulse", "n1", snap, exp); err != nil {
		t.Fatal(err)
	}
	cm, err := client.CoreV1().ConfigMaps("kubepulse").Get(context.Background(), ConfigMapName("n1"), metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if cm.Data["history.json.gz"] == "" {
		t.Fatal("expected compressed history payload")
	}
	if payloadSize(cm.Data) > DefaultBudget {
		t.Fatalf("published payload exceeded budget: %d", payloadSize(cm.Data))
	}
	bundle, err := Fetch(context.Background(), client, "kubepulse")
	if err != nil {
		t.Fatal(err)
	}
	if len(bundle.Exports) != 1 || bundle.Exports[0].IncompleteCoverage || len(bundle.Exports[0].Summaries) != 1 {
		t.Fatalf("compressed history was not restored: %+v", bundle)
	}
}

func TestPublishRejectsSnapshotOverBudget(t *testing.T) {
	client := fake.NewSimpleClientset()
	big := make([]byte, DefaultBudget)
	for i := range big {
		big[i] = 'a'
	}
	snap := &model.AgentSnapshot{
		SchemaVersion: model.SchemaVersion,
		Kind:          model.TelemetryKind,
		Node:          model.NodeIdentity{Name: "n1"},
		Notes:         []string{string(big)},
	}
	if err := Publish(context.Background(), client, "kubepulse", "n1", snap, nil); err == nil {
		t.Fatal("expected budget rejection before API write")
	}
	list, err := client.CoreV1().ConfigMaps("kubepulse").List(context.Background(), metav1.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 0 {
		t.Fatal("oversized payload must not be written")
	}
}
