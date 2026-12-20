package scan

import (
	"context"
	"fmt"
	"runtime"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/kubepulse/kubepulse/internal/collector/ebpf"
	kcollect "github.com/kubepulse/kubepulse/internal/collector/kubernetes"
	"github.com/kubepulse/kubepulse/internal/config"
	"github.com/kubepulse/kubepulse/internal/features"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func Doctor(ctx context.Context, cfg config.Config, clients *kcollect.Clients) model.DoctorReport {
	rep := model.DoctorReport{}
	add := func(name string, ok bool, detail string, warning bool) {
		rep.Findings = append(rep.Findings, model.DoctorFinding{Name: name, OK: ok, Detail: detail, Warning: warning})
	}

	add("runtime", true, fmt.Sprintf("%s/%s %s", runtime.GOOS, runtime.GOARCH, runtime.Version()), false)
	feat := features.Detect(cfg.CgroupRoot)
	if feat.CgroupV2 {
		add("cgroup v2", true, "controllers available at "+feat.CgroupRoot, false)
	} else {
		add("cgroup v2", runtime.GOOS != "linux", "not available on this host; Linux agent required for direct cgroup reads", runtime.GOOS != "linux")
	}
	if feat.PSI {
		add("psi", true, "pressure stall information is readable", false)
	} else {
		add("psi", runtime.GOOS != "linux", "PSI not available on this host", true)
	}
	featEBPF := ebpf.DetectFeatures()
	add("ebpf", true, feat.EBPFDetail+"; "+ebpf.Status()+"; "+featEBPF.Detail, !featEBPF.Supported && featEBPF.Linux)

	if cfg.Demo {
		add("demo", true, "demo mode uses labeled synthetic fixtures", false)
		return rep
	}
	if clients == nil {
		add("kubernetes", false, "unable to build Kubernetes client", false)
		return rep
	}
	add("context", true, clients.Context, false)
	if _, err := clients.Core.Discovery().ServerVersion(); err != nil {
		add("kubernetes api", false, err.Error(), false)
		return rep
	}
	ver, _ := clients.Core.Discovery().ServerVersion()
	add("kubernetes api", true, "server "+ver.GitVersion, false)

	if _, err := clients.Core.CoreV1().Nodes().List(ctx, metav1.ListOptions{Limit: 1}); err != nil {
		add("list nodes", false, err.Error(), false)
	} else {
		add("list nodes", true, "read access confirmed", false)
	}
	if _, err := clients.Core.CoreV1().Pods("").List(ctx, metav1.ListOptions{Limit: 1}); err != nil {
		add("list pods", false, err.Error(), false)
	} else {
		add("list pods", true, "read access confirmed", false)
	}

	if err := kcollect.ProbeMetricsAPI(ctx, clients); err != nil {
		add("metrics.k8s.io", false, err.Error(), true)
	} else {
		add("metrics.k8s.io", true, "available", false)
	}

	add("telemetry mode", true, string(cfg.TelemetryMode), false)
	if ns := cfg.TelemetryNamespace; ns != "" {
		if _, err := clients.Core.CoreV1().ConfigMaps(ns).List(ctx, metav1.ListOptions{LabelSelector: "app.kubernetes.io/name=kubepulse,kubepulse.io/kind=telemetry"}); err != nil {
			add("cluster telemetry", false, err.Error(), true)
		} else {
			add("cluster telemetry", true, "readable ConfigMaps in namespace "+ns, false)
		}
	}
	add("kubelet proxy", true, "disabled by default; nodes/proxy GET is treated as privileged", false)
	if cfg.TelemetryMode == model.TelemetryKubeletDirect {
		nodes, err := clients.Core.CoreV1().Nodes().List(ctx, metav1.ListOptions{Limit: 1})
		if err == nil && len(nodes.Items) > 0 {
			n := nodes.Items[0]
			ip := ""
			for _, addr := range n.Status.Addresses {
				if addr.Type == "InternalIP" {
					ip = addr.Address
				}
			}
			if _, err := kcollect.FetchNodeSummaryDirect(ctx, clients, n.Name, ip); err != nil {
				add("kubelet direct", false, err.Error(), true)
			} else {
				add("kubelet direct", true, "TLS-verified kubelet stats reachable", false)
			}
		}
	} else {
		add("kubelet direct", true, "not enabled; use --telemetry kubelet-direct with documented TLS requirements", false)
	}

	add("secrets", true, "KubePulse never lists or reads Secret values", false)
	return rep
}
