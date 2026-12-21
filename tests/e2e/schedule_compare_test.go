package e2e

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"

	kcollect "github.com/kubepulse/kubepulse/internal/collector/kubernetes"
	"github.com/kubepulse/kubepulse/internal/schedule"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestSimulatedPlacementAgreesWithClusterFeasibility(t *testing.T) {
	kubeconfig, ctxName := disposableKube(t)
	cfg, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	if err != nil {
		t.Fatal(err)
	}
	client, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ns := "kubepulse-sched-compare"
	ctx := context.Background()
	_, _ = client.CoreV1().Namespaces().Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}, metav1.CreateOptions{})
	t.Cleanup(func() {
		_ = client.CoreV1().Namespaces().Delete(context.Background(), ns, metav1.DeleteOptions{})
	})

	blocked := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "needs-no-such-label", Namespace: ns, Labels: map[string]string{"app": "compare"}},
		Spec: corev1.PodSpec{
			NodeSelector: map[string]string{"kubepulse.invalid/label": "missing"},
			Containers:   []corev1.Container{{Name: "app", Image: "registry.k8s.io/pause:3.10", Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("10m"), corev1.ResourceMemory: resource.MustParse("16Mi")}}}},
		},
	}
	ready := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: "fits-any-worker", Namespace: ns, Labels: map[string]string{"app": "compare-ok"}},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Name: "app", Image: "registry.k8s.io/pause:3.10", Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceCPU: resource.MustParse("10m"), corev1.ResourceMemory: resource.MustParse("16Mi")}}}},
			Tolerations: []corev1.Toleration{{
				Operator: corev1.TolerationOpExists,
			}},
		},
	}
	if _, err := client.CoreV1().Pods(ns).Create(ctx, blocked, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := client.CoreV1().Pods(ns).Create(ctx, ready, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(90 * time.Second)
	var unsched, scheduled bool
	var assigned string
	for time.Now().Before(deadline) {
		gotBlocked, err := client.CoreV1().Pods(ns).Get(ctx, blocked.Name, metav1.GetOptions{})
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range gotBlocked.Status.Conditions {
			if c.Type == corev1.PodScheduled && c.Status == corev1.ConditionFalse && c.Reason == "Unschedulable" {
				unsched = true
			}
		}
		gotReady, err := client.CoreV1().Pods(ns).Get(ctx, ready.Name, metav1.GetOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if gotReady.Spec.NodeName != "" {
			scheduled = true
			assigned = gotReady.Spec.NodeName
		}
		if unsched && scheduled {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if !unsched {
		t.Fatal("cluster scheduled a pod that should be unschedulable")
	}
	if !scheduled {
		t.Fatal("cluster did not schedule a pod that should fit")
	}

	clients, err := kcollect.New(kcollect.Options{Kubeconfig: kubeconfig, Context: ctxName})
	if err != nil {
		t.Fatal(err)
	}
	inv, err := kcollect.Discover(ctx, clients, kcollect.InventoryOptions{})
	if err != nil {
		t.Fatal(err)
	}
	snap := &model.Snapshot{CollectedAt: time.Now().UTC(), Nodes: inv.Nodes, Pods: inv.Pods, Scheduling: &inv.Scheduling}
	cluster := schedule.FromSnapshot(snap)
	if !cluster.Complete {
		t.Fatalf("scheduling inventory incomplete: %v", cluster.Notes)
	}
	state := schedule.NewState(cluster, 0.10)
	var blockedPod, readyPod schedule.Pod
	for _, p := range cluster.Pods {
		switch p.Name {
		case blocked.Name:
			blockedPod = p
		case ready.Name:
			readyPod = p
		}
	}
	if blockedPod.Key == "" || readyPod.Key == "" {
		t.Fatal("inventory did not observe comparison pods")
	}
	feasibleBlocked := 0
	for _, n := range cluster.Nodes {
		if len(state.Feasible(blockedPod, n)) == 0 {
			feasibleBlocked++
		}
	}
	if feasibleBlocked != 0 {
		t.Fatalf("simulator considered the unschedulable pod feasible on %d nodes", feasibleBlocked)
	}
	node, ok := nodeNamed(cluster, assigned)
	if !ok {
		t.Fatalf("assigned node %s missing from inventory", assigned)
	}
	state.Unplace(readyPod)
	if reasons := state.Feasible(readyPod, node); len(reasons) != 0 {
		t.Fatalf("simulator rejected the node Kubernetes selected: %v", reasons)
	}
}

func nodeNamed(cluster schedule.Cluster, name string) (schedule.Node, bool) {
	for _, n := range cluster.Nodes {
		if n.Name == name {
			return n, true
		}
	}
	return schedule.Node{}, false
}

func disposableKube(t *testing.T) (string, string) {
	t.Helper()
	if os.Getenv("KUBEPULSE_E2E_AUTHORIZED") != "disposable" {
		t.Skip("NOT RUN: scheduling comparison requires a disposable cluster")
	}
	kubeconfig := os.Getenv("KUBEPULSE_E2E_KUBECONFIG")
	ctx := os.Getenv("KUBEPULSE_E2E_CONTEXT")
	if kubeconfig == "" || ctx == "" {
		t.Fatal("isolated kubeconfig and context are required")
	}
	home, _ := os.UserHomeDir()
	if filepath.Clean(kubeconfig) == filepath.Join(home, ".kube", "config") {
		t.Fatal("refusing default kubeconfig")
	}
	if strings.Contains(ctx, "gke_") || strings.Contains(ctx, "production") || strings.Contains(ctx, "k8s-lab") {
		t.Fatalf("refusing context %q", ctx)
	}
	return kubeconfig, ctx
}
