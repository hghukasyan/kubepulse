package e2e

import (
	"context"
	"testing"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"

	kcollect "github.com/kubepulse/kubepulse/internal/collector/kubernetes"
	"github.com/kubepulse/kubepulse/internal/optimization"
	"github.com/kubepulse/kubepulse/internal/schedule"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func TestMultiNodeSchedulingComparison(t *testing.T) {
	kubeconfig, ctxName := disposableKube(t)
	cfg, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	if err != nil {
		t.Fatal(err)
	}
	client, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	nodes, err := client.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		t.Fatal(err)
	}
	var workers []string
	for _, n := range nodes.Items {
		if _, cp := n.Labels["node-role.kubernetes.io/control-plane"]; cp {
			continue
		}
		workers = append(workers, n.Name)
		n.Labels["kubepulse.io/pool"] = "general"
		if _, err := client.CoreV1().Nodes().Update(ctx, &n, metav1.UpdateOptions{}); err != nil {
			t.Fatal(err)
		}
	}
	if len(workers) < 2 {
		t.Fatal("multi-node comparison requires at least two worker nodes")
	}

	node, err := client.CoreV1().Nodes().Get(ctx, workers[0], metav1.GetOptions{})
	if err != nil {
		t.Fatal(err)
	}
	node.Spec.Taints = append(node.Spec.Taints, corev1.Taint{Key: "kubepulse.io/dedicated", Value: "batch", Effect: corev1.TaintEffectNoSchedule})
	if _, err := client.CoreV1().Nodes().Update(ctx, node, metav1.UpdateOptions{}); err != nil {
		t.Fatal(err)
	}

	ns := "kubepulse-sched-multi"
	_, _ = client.CoreV1().Namespaces().Create(ctx, &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: ns}}, metav1.CreateOptions{})
	t.Cleanup(func() {
		_ = client.CoreV1().Namespaces().Delete(context.Background(), ns, metav1.DeleteOptions{})
		for _, name := range workers {
			node, err := client.CoreV1().Nodes().Get(context.Background(), name, metav1.GetOptions{})
			if err != nil {
				continue
			}
			var kept []corev1.Taint
			for _, taint := range node.Spec.Taints {
				if taint.Key != "kubepulse.io/dedicated" {
					kept = append(kept, taint)
				}
			}
			node.Spec.Taints = kept
			delete(node.Labels, "kubepulse.io/pool")
			_, _ = client.CoreV1().Nodes().Update(context.Background(), node, metav1.UpdateOptions{})
		}
	})

	pause := func(name string, mutate func(*corev1.Pod)) *corev1.Pod {
		p := &corev1.Pod{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns, Labels: map[string]string{"app": name}},
			Spec: corev1.PodSpec{
				Tolerations: []corev1.Toleration{{Operator: corev1.TolerationOpExists}},
				Containers: []corev1.Container{{
					Name:  "app",
					Image: "registry.k8s.io/pause:3.10",
					Resources: corev1.ResourceRequirements{Requests: corev1.ResourceList{
						corev1.ResourceCPU:    resource.MustParse("10m"),
						corev1.ResourceMemory: resource.MustParse("16Mi"),
					}},
				}},
			},
		}
		if mutate != nil {
			mutate(p)
		}
		return p
	}

	mustCreate := func(p *corev1.Pod) {
		t.Helper()
		if _, err := client.CoreV1().Pods(ns).Create(ctx, p, metav1.CreateOptions{}); err != nil {
			t.Fatal(err)
		}
	}

	mustCreate(pause("select-pool", func(p *corev1.Pod) {
		p.Spec.NodeSelector = map[string]string{"kubepulse.io/pool": "general"}
	}))
	mustCreate(pause("too-big", func(p *corev1.Pod) {
		p.Spec.Containers[0].Resources.Requests[corev1.ResourceCPU] = resource.MustParse("1000")
	}))
	mustCreate(pause("need-taint", func(p *corev1.Pod) {
		p.Spec.Tolerations = nil
		p.Spec.NodeSelector = map[string]string{"kubernetes.io/hostname": workers[0]}
	}))
	anti := pause("anti-a", func(p *corev1.Pod) {
		p.Labels["app"] = "anti"
		p.Spec.Affinity = &corev1.Affinity{PodAntiAffinity: &corev1.PodAntiAffinity{
			RequiredDuringSchedulingIgnoredDuringExecution: []corev1.PodAffinityTerm{{
				LabelSelector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "anti"}},
				TopologyKey:   "kubernetes.io/hostname",
			}},
		}}
	})
	mustCreate(anti)
	mustCreate(pause("anti-b", func(p *corev1.Pod) {
		p.Labels["app"] = "anti"
		p.Spec.Affinity = anti.Spec.Affinity
	}))
	mustCreate(pause("spread-a", func(p *corev1.Pod) {
		p.Labels["app"] = "spread"
		p.Spec.TopologySpreadConstraints = []corev1.TopologySpreadConstraint{{
			MaxSkew: 1, TopologyKey: "kubernetes.io/hostname", WhenUnsatisfiable: corev1.DoNotSchedule,
			LabelSelector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "spread"}},
		}}
	}))
	mustCreate(pause("spread-b", func(p *corev1.Pod) {
		p.Labels["app"] = "spread"
		p.Spec.TopologySpreadConstraints = []corev1.TopologySpreadConstraint{{
			MaxSkew: 1, TopologyKey: "kubernetes.io/hostname", WhenUnsatisfiable: corev1.DoNotSchedule,
			LabelSelector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "spread"}},
		}}
	}))
	mustCreate(pause("host-a", func(p *corev1.Pod) {
		p.Spec.Containers[0].Ports = []corev1.ContainerPort{{ContainerPort: 18080, HostPort: 18080}}
		p.Spec.NodeSelector = map[string]string{"kubernetes.io/hostname": workers[0]}
	}))
	mustCreate(pause("host-b", func(p *corev1.Pod) {
		p.Spec.Containers[0].Ports = []corev1.ContainerPort{{ContainerPort: 18080, HostPort: 18080}}
		p.Spec.NodeSelector = map[string]string{"kubernetes.io/hostname": workers[0]}
	}))

	ds := &appsv1.DaemonSet{
		ObjectMeta: metav1.ObjectMeta{Name: "node-agent", Namespace: ns},
		Spec: appsv1.DaemonSetSpec{
			Selector: &metav1.LabelSelector{MatchLabels: map[string]string{"app": "node-agent"}},
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{"app": "node-agent"}},
				Spec: corev1.PodSpec{
					Tolerations: []corev1.Toleration{{Operator: corev1.TolerationOpExists}},
					Containers:  []corev1.Container{{Name: "app", Image: "registry.k8s.io/pause:3.10"}},
				},
			},
		},
	}
	if _, err := client.AppsV1().DaemonSets(ns).Create(ctx, ds, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}

	pvc := &corev1.PersistentVolumeClaim{
		ObjectMeta: metav1.ObjectMeta{Name: "data", Namespace: ns},
		Spec: corev1.PersistentVolumeClaimSpec{
			AccessModes: []corev1.PersistentVolumeAccessMode{corev1.ReadWriteOnce},
			Resources:   corev1.VolumeResourceRequirements{Requests: corev1.ResourceList{corev1.ResourceStorage: resource.MustParse("16Mi")}},
		},
	}
	if _, err := client.CoreV1().PersistentVolumeClaims(ns).Create(ctx, pvc, metav1.CreateOptions{}); err != nil {
		t.Fatal(err)
	}
	mustCreate(pause("with-pvc", func(p *corev1.Pod) {
		p.Spec.Volumes = []corev1.Volume{{Name: "data", VolumeSource: corev1.VolumeSource{PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{ClaimName: "data"}}}}
		p.Spec.Containers[0].VolumeMounts = []corev1.VolumeMount{{Name: "data", MountPath: "/data"}}
	}))

	waitPod(t, client, ns, "select-pool", true)
	waitPod(t, client, ns, "too-big", false)
	waitPod(t, client, ns, "anti-a", true)
	waitPod(t, client, ns, "anti-b", true)
	waitPod(t, client, ns, "spread-a", true)
	waitPod(t, client, ns, "spread-b", true)
	waitPod(t, client, ns, "host-a", true)
	waitPod(t, client, ns, "host-b", false)
	waitPod(t, client, ns, "with-pvc", true)
	waitPod(t, client, ns, "need-taint", false)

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

	assertUnsched := func(name string) {
		t.Helper()
		pod := podByName(cluster, name)
		if pod.Key == "" {
			t.Fatalf("missing pod %s", name)
		}
		for _, n := range cluster.Nodes {
			if len(state.Feasible(pod, n)) == 0 {
				t.Fatalf("simulator considered unschedulable pod %s feasible on %s", name, n.Name)
			}
		}
	}
	assertScheduled := func(name string) {
		t.Helper()
		pod := podByName(cluster, name)
		if pod.NodeName == "" {
			t.Fatalf("%s was not scheduled", name)
		}
		n, ok := nodeNamed(cluster, pod.NodeName)
		if !ok {
			t.Fatalf("node %s missing", pod.NodeName)
		}
		state.Unplace(pod)
		if reasons := state.Feasible(pod, n); len(reasons) != 0 {
			t.Fatalf("simulator rejected cluster node for %s: %v", name, reasons)
		}
		state.PlaceKnown(pod, pod.NodeName)
	}

	assertScheduled("select-pool")
	assertUnsched("too-big")
	assertUnsched("need-taint")
	assertScheduled("anti-a")
	assertScheduled("anti-b")
	a := podByName(cluster, "anti-a")
	b := podByName(cluster, "anti-b")
	if a.NodeName == b.NodeName {
		t.Fatal("cluster placed anti-affinity pods on the same node")
	}
	assertScheduled("spread-a")
	assertScheduled("spread-b")
	assertScheduled("host-a")
	hostB := podByName(cluster, "host-b")
	if hostB.NodeName != "" {
		t.Fatal("cluster scheduled a conflicting hostPort pod")
	} else {
		assertUnsched("host-b")
	}
	assertScheduled("with-pvc")

	dsCount := 0
	for _, p := range cluster.Pods {
		if p.DaemonSet && p.Namespace == ns {
			dsCount++
		}
	}
	if dsCount < 2 {
		t.Fatalf("expected daemonset pods on multiple nodes, got %d", dsCount)
	}

	plan := optimization.SimulateRemove(snap, nil, optimization.DefaultOptions(), []string{workers[1]})
	if len(plan.Candidates)+len(plan.Blocked) != 1 {
		t.Fatalf("consolidation simulation did not return a decision: %+v", plan)
	}
}

func waitPod(t *testing.T, client kubernetes.Interface, ns, name string, wantScheduled bool) {
	t.Helper()
	deadline := time.Now().Add(90 * time.Second)
	for time.Now().Before(deadline) {
		got, err := client.CoreV1().Pods(ns).Get(context.Background(), name, metav1.GetOptions{})
		if err != nil {
			t.Fatal(err)
		}
		if wantScheduled && got.Spec.NodeName != "" {
			return
		}
		if !wantScheduled {
			for _, c := range got.Status.Conditions {
				if c.Type == corev1.PodScheduled && c.Status == corev1.ConditionFalse && c.Reason == "Unschedulable" {
					return
				}
			}
		}
		time.Sleep(500 * time.Millisecond)
	}
	t.Fatalf("pod %s did not reach scheduled=%v", name, wantScheduled)
}

func podByName(cluster schedule.Cluster, name string) schedule.Pod {
	for _, p := range cluster.Pods {
		if p.Name == name {
			return p
		}
	}
	return schedule.Pod{}
}
