package main

import (
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	kcollect "github.com/kubepulse/kubepulse/internal/collector/kubernetes"
	"github.com/kubepulse/kubepulse/internal/config"
	"github.com/kubepulse/kubepulse/internal/optimization"
	"github.com/kubepulse/kubepulse/internal/output"
	"github.com/kubepulse/kubepulse/internal/quantity"
	"github.com/kubepulse/kubepulse/internal/scan"
	"github.com/kubepulse/kubepulse/internal/storage"
	"github.com/kubepulse/kubepulse/pkg/model"
)

func storageSave(path string, snap *model.Snapshot) error {
	return storage.Save(path, snap)
}

var (
	version = "0.1.0-dev"
	commit  = "unknown"
	date    = "unknown"
)

func main() {
	if err := newRoot().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newRoot() *cobra.Command {
	cfg := config.Default()
	var logLevel string
	root := &cobra.Command{
		Use:           "kubepulse",
		Short:         "Kernel-aware Kubernetes resource optimization",
		Long:          "KubePulse collects Kubernetes and Linux telemetry and produces explainable rightsizing recommendations.\nLess waste. More performance.",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().StringVar(&cfg.Kubeconfig, "kubeconfig", "", "path to kubeconfig")
	root.PersistentFlags().StringVar(&cfg.Context, "context", "", "Kubernetes context")
	root.PersistentFlags().StringVarP(&cfg.Namespace, "namespace", "n", "", "namespace")
	root.PersistentFlags().StringVarP(&cfg.LabelSelector, "selector", "l", "", "label selector")
	root.PersistentFlags().StringVarP(&cfg.Output, "output", "o", "table", "output format: table|json")
	root.PersistentFlags().BoolVar(&cfg.NoColor, "no-color", cfg.NoColor, "disable color")
	root.PersistentFlags().BoolVar(&cfg.Demo, "demo", false, "use labeled synthetic fixtures")
	root.PersistentFlags().DurationVar(&cfg.Duration, "duration", cfg.Duration, "observation window")
	root.PersistentFlags().DurationVar(&cfg.Interval, "interval", cfg.Interval, "sample interval")
	root.PersistentFlags().StringVar(&cfg.PricingFile, "pricing", "", "optional user-provided pricing JSON")
	root.PersistentFlags().StringVar(&cfg.SnapshotFile, "from-snapshot", "", "analyze a recorded snapshot")
	root.PersistentFlags().BoolVar(&cfg.IncludeSystem, "include-system", false, "include system namespaces")
	root.PersistentFlags().StringVar((*string)(&cfg.TelemetryMode), "telemetry", string(cfg.TelemetryMode), "telemetry mode: auto|inventory|metrics|agent|kubelet-direct")
	root.PersistentFlags().StringVar(&cfg.TelemetryNamespace, "telemetry-namespace", cfg.TelemetryNamespace, "namespace containing agent telemetry ConfigMaps")
	root.PersistentFlags().BoolVar(&cfg.DisableClusterTelemetry, "disable-cluster-telemetry", false, "do not read agent telemetry ConfigMaps")
	root.PersistentFlags().StringArrayVar(&cfg.AgentSnapshots, "from-agent-snapshot", nil, "agent snapshot file or directory")
	root.PersistentFlags().StringVar(&cfg.HistoryDir, "history-dir", "", "bounded history directory")
	root.PersistentFlags().StringVar(&cfg.ObservationWin, "window", cfg.ObservationWin, "observation window: 15m|1h|24h|7d")
	root.PersistentFlags().StringVar(&cfg.ClusterID, "cluster-id", "", "expected cluster identity")
	root.PersistentFlags().BoolVar(&cfg.AllowStaleAgent, "allow-stale-agent", false, "allow stale agent snapshots")
	root.PersistentFlags().StringVar(&cfg.WriteSnapshot, "write-snapshot", "", "write the collected inventory snapshot")
	root.PersistentFlags().StringVar(&logLevel, "log-level", "warn", "slog level")

	root.PersistentPreRun = func(cmd *cobra.Command, args []string) {
		setupLog(logLevel)
	}

	root.AddCommand(cmdVersion())
	root.AddCommand(cmdDoctor(&cfg))
	root.AddCommand(cmdScan(&cfg))
	root.AddCommand(cmdTop(&cfg))
	root.AddCommand(cmdInspect(&cfg))
	root.AddCommand(cmdRecommend(&cfg))
	root.AddCommand(cmdWaste(&cfg))
	root.AddCommand(cmdReport(&cfg))
	return root
}

func setupLog(level string) {
	var lv slog.Level
	switch strings.ToLower(level) {
	case "debug":
		lv = slog.LevelDebug
	case "info":
		lv = slog.LevelInfo
	case "error":
		lv = slog.LevelError
	default:
		lv = slog.LevelWarn
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: lv})))
}

func cmdVersion() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version information",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("kubepulse %s commit=%s date=%s %s/%s\n", version, commit, date, runtime.GOOS, runtime.GOARCH)
			fmt.Printf("%s\n", runtime.Version())
		},
	}
}

func cmdDoctor(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Check cluster, telemetry, and local feature availability",
		RunE: func(cmd *cobra.Command, args []string) error {
			clients, _ := maybeClients(cfg)
			rep := scan.Doctor(cmd.Context(), *cfg, clients)
			p := printer(cfg)
			return p.Doctor(rep)
		},
	}
}

func cmdScan(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:   "scan",
		Short: "Discover workloads and collect a telemetry window",
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := runSession(cmd, cfg)
			if err != nil {
				return err
			}
			p := printer(cfg)
			p.Demo = res.Demo
			if cfg.Output == "json" {
				return p.JSON(res.Snapshot)
			}
			_, _ = fmt.Fprintf(p.W, "context=%s pods=%d nodes=%d samples=%d window=%s\n",
				res.Snapshot.Context, len(res.Snapshot.Pods), len(res.Snapshot.Nodes), len(res.Snapshot.Samples), res.Snapshot.Window)
			for _, n := range res.Snapshot.Notes {
				_, _ = fmt.Fprintln(p.W, "note:", n)
			}
			return nil
		},
	}
}

func cmdTop(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:   "top",
		Short: "Show current usage against requests",
		RunE: func(cmd *cobra.Command, args []string) error {
			c := *cfg
			if c.Duration == config.Default().Duration {
				c.Duration = 0
			}
			res, err := runSession(cmd, &c)
			if err != nil {
				return err
			}
			return printTop(&c, res)
		},
	}
}

func cmdInspect(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:   "inspect <kind/name>",
		Short: "Inspect a pod or workload",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			kind, name, err := splitRef(args[0])
			if err != nil {
				return err
			}
			res, err := runSession(cmd, cfg)
			if err != nil {
				return err
			}
			filtered := scan.FilterInspect(res, kind, name, cfg.Namespace)
			p := printer(cfg)
			p.Demo = res.Demo
			if cfg.Output == "json" {
				return p.JSON(filtered)
			}
			_, _ = fmt.Fprintf(p.W, "%s/%s\n", kind, name)
			printInspectScheduler(p, filtered)
			return p.Recommendations(filtered.Recommendations)
		},
	}
}

func cmdRecommend(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:   "recommend",
		Short: "Generate explainable CPU and memory recommendations",
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := runSession(cmd, cfg)
			if err != nil {
				return err
			}
			p := printer(cfg)
			p.Demo = res.Demo
			return p.Recommendations(res.Recommendations)
		},
	}
}

func cmdWaste(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:   "waste",
		Short: "Report requested-resource waste separately from estimated savings",
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := runSession(cmd, cfg)
			if err != nil {
				return err
			}
			p := printer(cfg)
			p.Demo = res.Demo
			if cfg.Output == "json" {
				return p.JSON(res.Waste)
			}
			w := res.Waste
			_, _ = fmt.Fprintf(p.W, "requested CPU:     %s\n", quantity.FormatCPU(w.RequestedCPUMillis))
			_, _ = fmt.Fprintf(p.W, "recommended CPU:   %s\n", quantity.FormatCPU(w.RecommendedCPUMillis))
			_, _ = fmt.Fprintf(p.W, "reclaimable CPU:   %s\n", quantity.FormatCPU(w.ReclaimableCPUMillis))
			_, _ = fmt.Fprintf(p.W, "requested memory:  %s\n", quantity.FormatMemory(w.RequestedMemoryBytes))
			_, _ = fmt.Fprintf(p.W, "recommended mem:   %s\n", quantity.FormatMemory(w.RecommendedMemoryBytes))
			_, _ = fmt.Fprintf(p.W, "reclaimable mem:   %s\n", quantity.FormatMemory(w.ReclaimableMemoryBytes))
			if w.EstimatedHourlyUSD != nil {
				_, _ = fmt.Fprintf(p.W, "estimated hourly:  $%.4f (user-provided rates; not realized savings)\n", *w.EstimatedHourlyUSD)
			}
			for _, n := range w.Notes {
				_, _ = fmt.Fprintln(p.W, "note:", n)
			}
			frag := optimization.NoopPlanner{}.Fragmentation(res.Snapshot.Nodes, res.Snapshot.Pods)
			for _, f := range frag {
				_, _ = fmt.Fprintf(p.W, "node %s requested CPU %s / allocatable %s (fragmentation %.0f%%)\n",
					f.Node, quantity.FormatCPU(f.RequestedCPUMillis), quantity.FormatCPU(f.AllocatableCPUMillis), f.CPUFragmentation*100)
			}
			return nil
		},
	}
}

func cmdReport(cfg *config.Config) *cobra.Command {
	return &cobra.Command{
		Use:   "report",
		Short: "Write a machine-readable recommendation report",
		RunE: func(cmd *cobra.Command, args []string) error {
			res, err := runSession(cmd, cfg)
			if err != nil {
				return err
			}
			cfg.Output = "json"
			p := printer(cfg)
			p.Demo = res.Demo
			return p.JSON(map[string]any{
				"schemaVersion":    model.SchemaVersion,
				"demo":             res.Demo,
				"generatedAt":      time.Now().UTC(),
				"recommendations":  res.Recommendations,
				"waste":            res.Waste,
				"observationNotes": res.Snapshot.Notes,
			})
		},
	}
}

func runSession(cmd *cobra.Command, cfg *config.Config) (*scan.Result, error) {
	ctx, stop := signal.NotifyContext(cmd.Context(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	clients, err := maybeClients(cfg)
	if err != nil && !cfg.Demo && cfg.SnapshotFile == "" {
		return nil, err
	}
	s := &scan.Session{Cfg: *cfg, Clients: clients, Log: slog.Default()}
	res, err := s.Run(ctx)
	if err != nil {
		return nil, err
	}
	if cfg.WriteSnapshot != "" {
		if err := storageSave(cfg.WriteSnapshot, &res.Snapshot); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func maybeClients(cfg *config.Config) (*kcollect.Clients, error) {
	if cfg.Demo || cfg.SnapshotFile != "" {
		return nil, nil
	}
	return kcollect.New(kcollect.Options{Kubeconfig: cfg.Kubeconfig, Context: cfg.Context})
}

func printer(cfg *config.Config) *output.Printer {
	return output.New(cfg.Output, !cfg.NoColor)
}

func splitRef(s string) (string, string, error) {
	kind, name, ok := strings.Cut(s, "/")
	if !ok || kind == "" || name == "" {
		return "", "", fmt.Errorf("expected kind/name, got %q", s)
	}
	return kind, name, nil
}

func printTop(cfg *config.Config, res *scan.Result) error {
	p := printer(cfg)
	p.Demo = res.Demo
	if cfg.Output == "json" {
		return p.JSON(res.Analyses)
	}
	if res.Demo {
		_, _ = fmt.Fprintln(p.W, "DEMO MODE: synthetic fixtures, not live cluster measurements")
	}
	_, _ = fmt.Fprintf(p.W, "%-20s %-12s %8s %10s %10s %s\n", "WORKLOAD", "CONTAINER", "CPU REQ", "RUNQ P99", "THROTTLED", "STATUS")
	storeLatest := latestUsage(res)
	for _, row := range storeLatest {
		_, _ = fmt.Fprintf(p.W, "%-20s %-12s %8s %10s %10s %s\n", row.pod, row.container, row.cpuReq, row.runq, row.throttled, row.status)
	}
	return nil
}

type topRow struct {
	pod, container, cpuReq, runq, throttled, status string
}

func latestUsage(res *scan.Result) []topRow {
	latest := map[string]model.ContainerSample{}
	for _, s := range res.Snapshot.Samples {
		key := s.Namespace + "/" + s.Pod + "/" + s.Container
		if prev, ok := latest[key]; !ok || s.Timestamp.After(prev.Timestamp) {
			latest[key] = s
		}
	}
	req := map[string]model.ContainerSpec{}
	for _, p := range res.Snapshot.Pods {
		for _, c := range p.Containers {
			req[p.Ref.Namespace+"/"+p.Ref.Name+"/"+c.Name] = c
		}
	}
	var rows []topRow
	for key, s := range latest {
		spec := req[key]
		cpuReq := "-"
		if spec.Resources.Requests.CPUMillis != nil {
			cpuReq = quantity.FormatCPU(*spec.Resources.Requests.CPUMillis)
		}
		runq := "-"
		status := "UNKNOWN"
		if s.Scheduler != nil && s.Scheduler.WaitP99 != nil {
			runq = formatRunq(*s.Scheduler.WaitP99)
			switch {
			case *s.Scheduler.WaitP99 >= 5_000_000:
				status = "CPU PRESSURE"
			case *s.Scheduler.WaitP99 < 1_000_000:
				status = "HEALTHY"
			default:
				status = "WATCH"
			}
		} else if s.Quality.Unavailable != nil {
			status = "NO RUNQ"
		}
		throttled := "-"
		if s.CPU.NrPeriods != nil && s.CPU.NrThrottled != nil && *s.CPU.NrPeriods > 0 {
			throttled = fmt.Sprintf("%.0f%%", 100*float64(*s.CPU.NrThrottled)/float64(*s.CPU.NrPeriods))
		}
		rows = append(rows, topRow{pod: s.Pod, container: s.Container, cpuReq: cpuReq, runq: runq, throttled: throttled, status: status})
	}
	return rows
}

func formatRunq(ns uint64) string {
	if ns >= 1_000_000 {
		return fmt.Sprintf("%.1fms", float64(ns)/1e6)
	}
	if ns >= 1_000 {
		return fmt.Sprintf("%.1fus", float64(ns)/1e3)
	}
	return fmt.Sprintf("%dns", ns)
}

func printInspectScheduler(p *output.Printer, res *scan.Result) {
	if res == nil {
		return
	}
	latest := map[string]model.ContainerSample{}
	for _, s := range res.Snapshot.Samples {
		key := s.Namespace + "/" + s.Pod + "/" + s.Container
		if prev, ok := latest[key]; !ok || s.Timestamp.After(prev.Timestamp) {
			latest[key] = s
		}
	}
	for _, s := range latest {
		if s.Scheduler == nil || s.Scheduler.WaitEvents == nil {
			_, _ = fmt.Fprintf(p.W, "scheduler %s/%s: unavailable\n", s.Pod, s.Container)
			continue
		}
		p99 := "-"
		if s.Scheduler.WaitP99 != nil {
			p99 = formatRunq(*s.Scheduler.WaitP99)
		}
		_, _ = fmt.Fprintf(p.W, "scheduler %s/%s: events=%d p99=%s unmatched=%v dropped=%v coverage=%v\n",
			s.Pod, s.Container, *s.Scheduler.WaitEvents, p99, ptrU64(s.Scheduler.UnmatchedEvents), ptrU64(s.Scheduler.DroppedEvents), ptrF64(s.Scheduler.ObservationCoverage))
	}
}

func ptrU64(v *uint64) any {
	if v == nil {
		return "-"
	}
	return *v
}

func ptrF64(v *float64) any {
	if v == nil {
		return "-"
	}
	return fmt.Sprintf("%.2f", *v)
}
