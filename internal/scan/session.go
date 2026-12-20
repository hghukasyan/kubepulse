package scan

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/kubepulse/kubepulse/internal/analysis"
	kcollect "github.com/kubepulse/kubepulse/internal/collector/kubernetes"
	"github.com/kubepulse/kubepulse/internal/config"
	"github.com/kubepulse/kubepulse/internal/demo"
	"github.com/kubepulse/kubepulse/internal/history"
	"github.com/kubepulse/kubepulse/internal/merge"
	"github.com/kubepulse/kubepulse/internal/pricing"
	"github.com/kubepulse/kubepulse/internal/recommendation"
	"github.com/kubepulse/kubepulse/internal/storage"
	"github.com/kubepulse/kubepulse/internal/telemetry"
	"github.com/kubepulse/kubepulse/internal/timeseries"
	"github.com/kubepulse/kubepulse/internal/workload"
	"github.com/kubepulse/kubepulse/pkg/model"
)

type Result struct {
	Snapshot        model.Snapshot
	Recommendations []model.Recommendation
	Waste           model.WasteReport
	Analyses        []analysis.Result
	Demo            bool
}

type Session struct {
	Cfg     config.Config
	Clients *kcollect.Clients
	Log     *slog.Logger
}

func (s *Session) Run(ctx context.Context) (*Result, error) {
	if s.Log == nil {
		s.Log = slog.Default()
	}
	snap, err := s.collect(ctx)
	if err != nil {
		return nil, err
	}
	return AnalyzeSnapshot(snap, s.Cfg)
}

func AnalyzeSnapshot(snap *model.Snapshot, cfg config.Config) (*Result, error) {
	sortSamples(snap.Samples)
	store := timeseries.NewStoreSize(capacity(cfg), len(snap.Pods))
	for _, sample := range snap.Samples {
		store.Add(sample)
	}
	opts := analysis.DefaultOptions()
	if len(snap.Coverage) > 0 {
		if d, err := history.ParseWindow(cfg.ObservationWin); err == nil {
			opts.RequestedWindow = d
			opts.MinCoverage = 0.6
		}
	}
	if snap.Demo {
		opts.MinWindow = 20 * time.Second
		opts.MinSamples = 3
		opts.MinCoverage = 0
		opts.RequestedWindow = 0
		opts.MaxSampleAge = 365 * 24 * time.Hour
		if !snap.CollectedAt.IsZero() {
			opts.Now = snap.CollectedAt.Add(time.Second)
		}
	} else if cfg.Duration > 0 {
		opts.MinWindow = cfg.Duration - cfg.Interval
		if opts.MinWindow < cfg.Interval {
			opts.MinWindow = cfg.Interval
		}
		if cfg.Duration < 45*time.Second {
			opts.MinSamples = 3
		}
	}

	podByName := map[string]model.PodInventory{}
	for _, p := range snap.Pods {
		podByName[p.Ref.Namespace+"/"+p.Ref.Name] = p
	}

	groups := workload.GroupPods(snap.Pods)
	var recs []model.Recommendation
	var analyses []analysis.Result
	for key, pods := range groups {
		if !cfg.IncludeSystem && workload.SystemNamespace(key.Namespace) {
			continue
		}
		if cfg.Namespace != "" && key.Namespace != cfg.Namespace {
			continue
		}
		// Use the hottest replica: highest CPU p95 / max memory, most severe flags.
		var chosen analysis.Result
		var spec model.ContainerSpec
		var status model.ContainerStatus
		var wl model.ObjectRef
		found := false
		for _, p := range pods {
			ser, ok := store.Series(timeseries.Key{Namespace: p.Ref.Namespace, Pod: p.Ref.Name, Container: key.Container})
			if !ok {
				continue
			}
			cs, ok := workload.ContainerSpec(p, key.Container)
			if !ok {
				continue
			}
			st := workload.ContainerStatus(p, key.Container)
			seriesOpts := opts
			if cov, ok := coverageFor(snap.Coverage, p.Ref.Namespace, p.Ref.Name, key.Container); ok {
				seriesOpts.Coverage = cov.Completeness
				seriesOpts.CoverageStale = cov.Stale
				if cov.Completeness < 0.6 {
					seriesOpts.MinCoverage = 0.6
				}
			}
			res := analysis.Analyze(ser, cs, st, seriesOpts)
			analyses = append(analyses, res)
			if !found || hotter(res, chosen) {
				chosen, spec, status, wl, found = res, cs, st, p.Workload, true
			}
			_ = status
		}
		if !found {
			specGuess := model.ContainerSpec{Name: key.Container}
			if len(pods) > 0 {
				if cs, ok := workload.ContainerSpec(pods[0], key.Container); ok {
					specGuess = cs
				}
				wl = pods[0].Workload
			}
			recs = append(recs, model.Recommendation{
				Workload:        wl,
				Container:       key.Container,
				Withheld:        true,
				WithheldReasons: []string{"no telemetry samples for this container"},
				Confidence:      model.ConfidenceNone,
				Classifications: []model.Classification{model.ClassInsufficientData},
				CPU:             model.ResourceRecommendation{CurrentRequest: specGuess.Resources.Requests.CPUMillis, CurrentLimit: specGuess.Resources.Limits.CPUMillis, Unit: "millicores"},
				Memory:          model.ResourceRecommendation{CurrentRequest: specGuess.Resources.Requests.MemoryBytes, CurrentLimit: specGuess.Resources.Limits.MemoryBytes, Unit: "bytes"},
			})
			continue
		}
		rec := recommendation.Recommend(recommendation.Input{
			Workload: wl,
			Spec:     spec,
			Analysis: chosen,
		}, recommendation.DefaultOptions())
		if hpa := snap.Autoscalers[wl.Namespace+"/"+wl.Kind+"/"+wl.Name]; hpa != "" {
			rec.RiskFactors = append(rec.RiskFactors, "HPA "+hpa+" manages this workload; request changes can interact with autoscaling")
			rec.Observations = append(rec.Observations, model.Observation{Code: "hpa", Message: "horizontal pod autoscaler is present; recommendation is advisory"})
		}
		if vpa := snap.Autoscalers["vpa/"+wl.Namespace+"/"+wl.Kind+"/"+wl.Name]; vpa != "" {
			rec.RiskFactors = append(rec.RiskFactors, "VPA "+vpa+" manages this workload; request changes can interact with vertical autoscaling")
			rec.Observations = append(rec.Observations, model.Observation{Code: "vpa", Message: "vertical pod autoscaler is present; recommendation is advisory"})
		}
		rec.SavingsNotes = []string{"estimated request reduction is not realized infrastructure savings"}
		recs = append(recs, rec)
	}

	waste := computeWaste(recs, snap, cfg)
	return &Result{Snapshot: *snap, Recommendations: recs, Waste: waste, Analyses: analyses, Demo: snap.Demo}, nil
}

func hotter(a, b analysis.Result) bool {
	if a.OOM != b.OOM {
		return a.OOM
	}
	if a.Throttled != b.Throttled {
		return a.Throttled
	}
	if a.CPU.P95 != b.CPU.P95 {
		return a.CPU.P95 > b.CPU.P95
	}
	return a.Memory.P99 > b.Memory.P99
}

func (s *Session) collect(ctx context.Context) (*model.Snapshot, error) {
	if s.Cfg.Demo {
		return demoSnapshot()
	}
	if s.Cfg.SnapshotFile != "" {
		snap, err := storage.Load(s.Cfg.SnapshotFile)
		if err != nil {
			return nil, err
		}
		if len(s.Cfg.AgentSnapshots) > 0 {
			merged, err := s.mergeAgent(kcollect.Inventory{Pods: snap.Pods, Cluster: snap.Cluster}, snap.Cluster.ID)
			if err != nil {
				return nil, err
			}
			snap.Notes = append(snap.Notes, merged.Notes...)
			snap.Samples = merge.PreferAgent(snap.Samples, merged.Samples)
		}
		if s.Cfg.HistoryDir != "" {
			if err := persistAndLoadHistory(s.Cfg, snap); err != nil {
				return nil, err
			}
		}
		return snap, nil
	}
	if s.Clients == nil {
		return nil, fmt.Errorf("kubernetes clients are not configured")
	}
	inv, err := kcollect.Discover(ctx, s.Clients, kcollect.InventoryOptions{
		Namespace:     s.Cfg.Namespace,
		LabelSelector: s.Cfg.LabelSelector,
	})
	if err != nil {
		return nil, err
	}
	mode := s.Cfg.TelemetryMode
	if mode == "" {
		mode = model.TelemetryMetrics
	}
	if s.Cfg.ClusterID != "" && inv.Cluster.ID != "" && s.Cfg.ClusterID != inv.Cluster.ID && s.Cfg.ClusterID != inv.Cluster.Context {
		return nil, fmt.Errorf("cluster identity mismatch: inventory %q, requested %q", inv.Cluster.ID, s.Cfg.ClusterID)
	}
	snap := &model.Snapshot{
		SchemaVersion: model.SchemaVersion,
		CollectedAt:   time.Now().UTC(),
		Window:        s.Cfg.Duration,
		Interval:      s.Cfg.Interval,
		Context:       s.Clients.Context,
		Cluster:       inv.Cluster,
		TelemetryMode: mode,
		Nodes:         inv.Nodes,
		Pods:          inv.Pods,
		Workloads:     inv.Workloads,
		Autoscalers:   inv.HPAs,
	}

	restarts := restartIndex(inv.Pods)
	interval := s.Cfg.Interval
	if interval <= 0 {
		interval = 10 * time.Second
	}

	if mode == model.TelemetryAgent && len(s.Cfg.AgentSnapshots) == 0 && s.Cfg.HistoryDir == "" && s.Cfg.DisableClusterTelemetry {
		return nil, fmt.Errorf("telemetry mode agent requires --from-agent-snapshot, --history-dir, or cluster telemetry ConfigMaps")
	}

	rounds := 1
	if s.Cfg.Duration > 0 && mode != model.TelemetryAgent && mode != model.TelemetryInventory {
		rounds = int(s.Cfg.Duration/interval) + 1
		if rounds < 2 {
			rounds = 2
		}
	}
	for i := 0; i < rounds; i++ {
		now := time.Now().UTC()
		samples, srcNotes, err := s.sampleOnce(ctx, inv, restarts, now, mode)
		if err != nil {
			return nil, err
		}
		snap.Notes = append(snap.Notes, srcNotes...)
		snap.Samples = append(snap.Samples, filterCluster(samples, inv.Cluster.ID)...)
		if i == rounds-1 {
			break
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		case <-timer.C:
		}
	}

	if len(s.Cfg.AgentSnapshots) > 0 {
		merged, err := s.mergeAgent(inv, snap.Cluster.ID)
		if err != nil {
			return nil, err
		}
		snap.Notes = append(snap.Notes, merged.Notes...)
		snap.Samples = merge.PreferAgent(snap.Samples, merged.Samples)
	}
	if !s.Cfg.DisableClusterTelemetry && (mode == model.TelemetryAuto || mode == model.TelemetryAgent || mode == model.TelemetryMetrics) {
		if err := s.applyClusterTelemetry(ctx, inv, snap); err != nil {
			snap.Notes = append(snap.Notes, "cluster telemetry unavailable: "+err.Error())
			if mode == model.TelemetryAgent && len(snap.Samples) == 0 {
				return nil, err
			}
		}
	}
	if s.Cfg.HistoryDir != "" {
		if err := persistAndLoadHistory(s.Cfg, snap); err != nil {
			return nil, err
		}
	}
	snap.CollectedAt = time.Now().UTC()
	return snap, nil
}

func (s *Session) sampleOnce(ctx context.Context, inv kcollect.Inventory, restarts map[string]int32, now time.Time, mode model.TelemetryMode) ([]model.ContainerSample, []string, error) {
	switch mode {
	case model.TelemetryInventory, model.TelemetryAgent:
		return nil, []string{"telemetry mode " + string(mode) + " does not scrape kubelet or metrics.k8s.io"}, nil
	case model.TelemetryAuto:
		samples, err := kcollect.FetchPodMetrics(ctx, s.Clients, s.Cfg.Namespace)
		if err != nil {
			return nil, []string{"metrics.k8s.io unavailable: " + err.Error()}, nil
		}
		for i := range samples {
			samples[i].RestartCount = restarts[samples[i].Namespace+"/"+samples[i].Pod+"/"+samples[i].Container]
			samples[i].ClusterID = inv.Cluster.ID
		}
		return samples, nil, nil
	case model.TelemetryKubeletProxy:
		return nil, nil, fmt.Errorf("kubelet-proxy is disabled: nodes/proxy GET is not a read-only permission; use agent snapshots or kubelet-direct")
	case model.TelemetryKubeletDirect:
		samples, err := kcollect.FetchDirectAll(ctx, s.Clients, inv.Nodes, restarts, now, 4)
		return samples, nil, err
	default:
		samples, err := kcollect.FetchPodMetrics(ctx, s.Clients, s.Cfg.Namespace)
		if err != nil {
			return nil, []string{"metrics.k8s.io unavailable: " + err.Error()}, nil
		}
		for i := range samples {
			samples[i].RestartCount = restarts[samples[i].Namespace+"/"+samples[i].Pod+"/"+samples[i].Container]
			samples[i].ClusterID = inv.Cluster.ID
		}
		return samples, nil, nil
	}
}

func (s *Session) mergeAgent(inv kcollect.Inventory, clusterID string) (merge.Result, error) {
	var snaps []*model.AgentSnapshot
	for _, path := range s.Cfg.AgentSnapshots {
		paths, err := expandSnapshotPath(path)
		if err != nil {
			return merge.Result{}, err
		}
		for _, p := range paths {
			as, err := storage.LoadAgent(p)
			if err != nil {
				return merge.Result{}, err
			}
			snaps = append(snaps, as)
		}
	}
	return merge.AgentSnapshots(inv.Pods, snaps, merge.Options{
		ClusterID:  clusterID,
		AllowStale: s.Cfg.AllowStaleAgent,
	})
}

func restartIndex(pods []model.PodInventory) map[string]int32 {
	out := map[string]int32{}
	for _, p := range pods {
		for _, st := range p.Statuses {
			out[p.Ref.Namespace+"/"+p.Ref.Name+"/"+st.Name] = st.RestartCount
		}
	}
	return out
}

func capacity(cfg config.Config) int {
	if cfg.Interval <= 0 {
		return 64
	}
	n := int(cfg.Duration/cfg.Interval) + 4
	if n < 8 {
		return 8
	}
	return n
}

func computeWaste(recs []model.Recommendation, snap *model.Snapshot, cfg config.Config) model.WasteReport {
	w := model.WasteReport{
		Notes: []string{
			"requested resource reduction is not the same as realized infrastructure savings",
			"nodes can be removed only after fragmentation and disruption constraints are evaluated",
		},
	}
	for _, r := range recs {
		if r.CPU.CurrentRequest != nil {
			w.RequestedCPUMillis += *r.CPU.CurrentRequest
		}
		if r.Memory.CurrentRequest != nil {
			w.RequestedMemoryBytes += *r.Memory.CurrentRequest
		}
		cpuRec := r.CPU.CurrentRequest
		if r.CPU.RecommendedRequest != nil {
			cpuRec = r.CPU.RecommendedRequest
		}
		memRec := r.Memory.CurrentRequest
		if r.Memory.RecommendedRequest != nil {
			memRec = r.Memory.RecommendedRequest
		}
		if cpuRec != nil {
			w.RecommendedCPUMillis += *cpuRec
		}
		if memRec != nil {
			w.RecommendedMemoryBytes += *memRec
		}
		w.ReclaimableCPUMillis += r.EstimatedCPUSave
		w.ReclaimableMemoryBytes += r.EstimatedMemSave
	}
	pf, err := pricing.Load(cfg.PricingFile)
	if err != nil {
		w.Notes = append(w.Notes, "pricing file could not be loaded: "+err.Error())
		return w
	}
	if pf == nil {
		w.Notes = append(w.Notes, "no pricing file provided; estimated infrastructure savings are omitted")
		return w
	}
	w.PricingProvided = true
	rate := pricing.Rate{}
	if pf.Default != nil {
		rate = *pf.Default
	}
	hourly := pricing.Hourly(rate, w.ReclaimableCPUMillis, w.ReclaimableMemoryBytes)
	w.EstimatedHourlyUSD = &hourly
	w.Notes = append(w.Notes, "estimated savings assume the reclaimed requests allow equivalent capacity reduction at the user-provided rate; this is not a bill forecast")
	_ = snap
	return w
}

func demoSnapshot() (*model.Snapshot, error) {
	s, err := demo.Snapshot()
	if err != nil {
		return nil, err
	}
	s.Samples = synthesizeDemoSamples()
	return s, nil
}

func synthesizeDemoSamples() []model.ContainerSample {
	start := time.Date(2026, 12, 20, 18, 0, 0, 0, time.UTC)
	type profile struct {
		ns, pod, ctr       string
		cpuBase, cpuPeak   uint64
		ws                 uint64
		periods, throttled uint64
		throttleBurst      bool
	}
	profiles := []profile{
		{"production", "backend-api-1", "app", 180_000, 40_000, 520 * 1024 * 1024, 100, 0, false},
		{"production", "payments-1", "app", 420_000, 90_000, 900 * 1024 * 1024, 100, 12, true},
		{"production", "worker-1", "app", 350_000, 80_000, 1400 * 1024 * 1024, 100, 0, false},
	}
	var out []model.ContainerSample
	for i := 0; i < 7; i++ {
		ts := start.Add(time.Duration(i) * 10 * time.Second)
		for _, p := range profiles {
			usage := p.cpuBase*uint64(i+1) + p.cpuPeak
			periods := p.periods * uint64(i+1)
			throttled := uint64(0)
			if p.throttleBurst {
				throttled = p.throttled * uint64(i+1)
			}
			ws := p.ws + uint64(i)*1024*1024
			usec := usage
			sample := model.ContainerSample{
				Timestamp: ts,
				Namespace: p.ns,
				Pod:       p.pod,
				Container: p.ctr,
				Node:      "demo-node",
				CPU: model.CPUStats{
					UsageUsec:     &usec,
					NrPeriods:     ptrU(periods),
					NrThrottled:   ptrU(throttled),
					ThrottledUsec: ptrU(throttled * 8000),
				},
				Memory: model.MemoryStats{
					WorkingSetBytes: ptrU(ws),
					CurrentBytes:    ptrU(ws + 20*1024*1024),
				},
				Scheduler: demoScheduler(p.pod, i),
				Sources:   []model.MetricSource{model.SourceDemo},
			}
			out = append(out, sample)
		}
	}
	return out
}

func ptrU(v uint64) *uint64 { return &v }

func demoScheduler(pod string, i int) *model.SchedulerStats {
	// Synthetic values used only by labeled demo mode.
	var p99 uint64
	events := uint64(80 + i*10)
	switch pod {
	case "backend-api-1":
		p99 = 400_000
	case "payments-1":
		p99 = 12_400_000
	default:
		p99 = 800_000
	}
	hist := make([]uint64, model.SchedulerHistSlots)
	slot := model.SchedulerSlot(p99)
	hist[slot] = events
	st := model.SchedulerStats{
		WaitEvents:          model.Uint64Ptr(events),
		WaitTotalNs:         model.Uint64Ptr(events * p99 / 2),
		WaitMaxNs:           model.Uint64Ptr(p99),
		WaitHistogram:       hist,
		UnmatchedEvents:     model.Uint64Ptr(0),
		DroppedEvents:       model.Uint64Ptr(0),
		MapCapacity:         model.Uint64Ptr(32768),
		ObservationCoverage: model.Float64Ptr(1),
	}
	model.ApplySchedulerPercentiles(&st)
	return &st
}

func FilterInspect(res *Result, kind, name, namespace string) *Result {
	kind = strings.ToLower(kind)
	cp := *res
	var recs []model.Recommendation
	for _, r := range res.Recommendations {
		if namespace != "" && r.Workload.Namespace != namespace {
			continue
		}
		if strings.EqualFold(r.Workload.Kind, kind) && r.Workload.Name == name {
			recs = append(recs, r)
			continue
		}
		if kind == "pod" {
			for _, p := range res.Snapshot.Pods {
				if p.Ref.Name == name && (namespace == "" || p.Ref.Namespace == namespace) && p.Workload.Name == r.Workload.Name && p.Workload.Kind == r.Workload.Kind {
					recs = append(recs, r)
				}
			}
		}
	}
	cp.Recommendations = recs
	return &cp
}

func sortSamples(samples []model.ContainerSample) {
	sort.SliceStable(samples, func(i, j int) bool {
		return samples[i].Timestamp.Before(samples[j].Timestamp)
	})
}

func expandSnapshotPath(path string) ([]string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return []string{path}, nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		out = append(out, filepath.Join(path, e.Name()))
	}
	return out, nil
}

func filterCluster(samples []model.ContainerSample, clusterID string) []model.ContainerSample {
	if clusterID == "" {
		return samples
	}
	out := samples[:0]
	for _, s := range samples {
		if s.ClusterID != "" && s.ClusterID != clusterID {
			continue
		}
		out = append(out, s)
	}
	return out
}

func coverageFor(items []model.Coverage, ns, pod, container string) (model.Coverage, bool) {
	for _, c := range items {
		if c.Container != container {
			continue
		}
		if c.Workload == pod && (c.Namespace == "" || c.Namespace == ns) {
			return c, true
		}
	}
	return model.Coverage{}, false
}

func (s *Session) applyClusterTelemetry(ctx context.Context, inv kcollect.Inventory, snap *model.Snapshot) error {
	if s.Clients == nil {
		return fmt.Errorf("kubernetes clients are not configured")
	}
	bundle, err := telemetry.Fetch(ctx, s.Clients.Core, s.Cfg.TelemetryNamespace)
	if err != nil {
		return err
	}
	snap.Notes = append(snap.Notes, bundle.Notes...)
	if len(bundle.Snapshots) > 0 {
		merged, err := merge.AgentSnapshots(inv.Pods, bundle.Snapshots, merge.Options{
			ClusterID:  snap.Cluster.ID,
			AllowStale: s.Cfg.AllowStaleAgent,
		})
		if err != nil {
			return err
		}
		snap.Notes = append(snap.Notes, merged.Notes...)
		snap.Samples = merge.PreferAgent(snap.Samples, merged.Samples)
	}
	window, err := history.ParseWindow(s.Cfg.ObservationWin)
	if err != nil {
		return err
	}
	var histSamples []model.ContainerSample
	var coverage []model.Coverage
	now := time.Now().UTC()
	for _, exp := range bundle.Exports {
		if snap.Cluster.ID != "" && exp.Cluster.ID != "" && exp.Cluster.ID != snap.Cluster.ID {
			return fmt.Errorf("refusing history export from cluster %q", exp.Cluster.ID)
		}
		samples, cov, err := history.SamplesFromExport(exp, window, now)
		if err != nil {
			return err
		}
		if exp.IncompleteCoverage {
			snap.Notes = append(snap.Notes, "incomplete published history from node "+exp.Node.Name+": "+exp.IncompleteReason)
		}
		mapped := merge.IdentifiedSamples(inv.Pods, samples, snap.Cluster.ID)
		histSamples = append(histSamples, mapped.Samples...)
		coverage = append(coverage, cov...)
	}
	if len(histSamples) > 0 {
		snap.Samples = merge.PreferAgent(snap.Samples, histSamples)
		snap.Coverage = coverage
		snap.Window = window
		snap.Notes = append(snap.Notes, "loaded cluster history window "+s.Cfg.ObservationWin)
	}
	return nil
}

func persistAndLoadHistory(cfg config.Config, snap *model.Snapshot) error {
	st, err := history.Open(history.DefaultConfig(cfg.HistoryDir))
	if err != nil {
		return err
	}
	for _, sample := range snap.Samples {
		if err := st.Append(sample); err != nil {
			return err
		}
	}
	window, err := history.ParseWindow(cfg.ObservationWin)
	if err != nil {
		return err
	}
	samples, coverage, err := st.LoadWindow(window, time.Now().UTC())
	if err != nil {
		return err
	}
	if len(samples) > 0 {
		snap.Samples = samples
		snap.Coverage = coverage
		snap.Window = window
		snap.Notes = append(snap.Notes, "loaded bounded history window "+cfg.ObservationWin)
	}
	return nil
}
