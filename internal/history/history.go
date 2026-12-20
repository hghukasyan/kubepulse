package history

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/kubepulse/kubepulse/internal/storage"
	"github.com/kubepulse/kubepulse/pkg/model"
)

const seriesSchema = 2

type Window string

const (
	Window15m Window = "15m"
	Window1h  Window = "1h"
	Window24h Window = "24h"
	Window7d  Window = "7d"
)

func ParseWindow(s string) (time.Duration, error) {
	switch Window(s) {
	case Window15m, "":
		return 15 * time.Minute, nil
	case Window1h:
		return time.Hour, nil
	case Window24h:
		return 24 * time.Hour, nil
	case Window7d:
		return 7 * 24 * time.Hour, nil
	default:
		d, err := time.ParseDuration(s)
		if err != nil {
			return 0, fmt.Errorf("unsupported observation window %q", s)
		}
		return d, nil
	}
}

type Config struct {
	Dir          string
	MaxBytes     int64
	RawRetention time.Duration
	HighResEvery time.Duration
}

func DefaultConfig(dir string) Config {
	return Config{
		Dir:          dir,
		MaxBytes:     256 << 20,
		RawRetention: 15 * time.Minute,
		HighResEvery: 15 * time.Second,
	}
}

// Compact retains counters and peak memory needed to rebuild a window
// without keeping high-resolution raw samples indefinitely.
type Compact struct {
	Timestamp          time.Time            `json:"timestamp"`
	UsageUsec          *uint64              `json:"usageUsec,omitempty"`
	WorkingSet         *uint64              `json:"workingSet,omitempty"`
	MaxWorkingSet      *uint64              `json:"maxWorkingSet,omitempty"`
	NrPeriods          *uint64              `json:"nrPeriods,omitempty"`
	NrThrottled        *uint64              `json:"nrThrottled,omitempty"`
	ThrottledUsec      *uint64              `json:"throttledUsec,omitempty"`
	OOMKillEvents      *uint64              `json:"oomKillEvents,omitempty"`
	RestartCount       int32                `json:"restartCount"`
	RestartID          string               `json:"restartID,omitempty"`
	Namespace          string               `json:"namespace"`
	Pod                string               `json:"pod"`
	Container          string               `json:"container"`
	PodUID             string               `json:"podUID,omitempty"`
	ContainerID        string               `json:"containerID,omitempty"`
	ClusterID          string               `json:"clusterID,omitempty"`
	CPUHist            [8]uint32            `json:"cpuHist,omitempty"`
	MemHist            [8]uint32            `json:"memHist,omitempty"`
	PeakCPUMillicores  *float64             `json:"peakCPUMillicores,omitempty"`
	MaxCPUPSIAvg60     *float64             `json:"maxCPUPSIAvg60,omitempty"`
	MaxMemoryPSIAvg60  *float64             `json:"maxMemoryPSIAvg60,omitempty"`
	MaxIOPSIAvg60      *float64             `json:"maxIOPSIAvg60,omitempty"`
	SchedulerHist      []uint32             `json:"schedulerHist,omitempty"`
	SchedulerEvents    *uint64              `json:"schedulerEvents,omitempty"`
	SchedulerTotalNs   *uint64              `json:"schedulerTotalNs,omitempty"`
	SchedulerMaxNs     *uint64              `json:"schedulerMaxNs,omitempty"`
	SchedulerUnmatched *uint64              `json:"schedulerUnmatched,omitempty"`
	SchedulerDropped   *uint64              `json:"schedulerDropped,omitempty"`
	Sources            []model.MetricSource `json:"sources,omitempty"`
	ResetBoundary      bool                 `json:"resetBoundary,omitempty"`
	PercentileKind     string               `json:"percentileKind,omitempty"`
}

// WindowSummary is a compact, peak-preserving view of one observation window.
type WindowSummary struct {
	Window   Window                  `json:"window"`
	Samples  []model.ContainerSample `json:"samples"`
	Coverage []model.Coverage        `json:"coverage"`
}

// Export is the compact history payload published for CLI retrieval.
// Local Export() may include Series. ConfigMap publication uses Summaries only.
type Export struct {
	SchemaVersion      int                   `json:"schemaVersion"`
	Kind               string                `json:"kind"`
	Cluster            model.ClusterIdentity `json:"cluster"`
	Node               model.NodeIdentity    `json:"node"`
	CollectedAt        time.Time             `json:"collectedAt"`
	Interval           time.Duration         `json:"interval"`
	Series             []SeriesFile          `json:"series,omitempty"`
	Summaries          []WindowSummary       `json:"summaries,omitempty"`
	Truncated          bool                  `json:"truncated,omitempty"`
	IncompleteCoverage bool                  `json:"incompleteCoverage,omitempty"`
	IncompleteReason   string                `json:"incompleteReason,omitempty"`
}

type SeriesFile struct {
	SchemaVersion int                     `json:"schemaVersion"`
	Key           string                  `json:"key"`
	Raw           []model.ContainerSample `json:"raw"`
	Mid           []Compact               `json:"mid"`
	Low           []Compact               `json:"low"`
	UpdatedAt     time.Time               `json:"updatedAt"`
}

type envelope struct {
	Checksum string          `json:"checksum"`
	Payload  json.RawMessage `json:"payload"`
}

type Store struct {
	cfg Config
}

func Open(cfg Config) (*Store, error) {
	if cfg.Dir == "" {
		return nil, fmt.Errorf("history directory is required")
	}
	if cfg.RawRetention == 0 {
		cfg.RawRetention = 15 * time.Minute
	}
	if cfg.HighResEvery == 0 {
		cfg.HighResEvery = 15 * time.Second
	}
	if err := os.MkdirAll(cfg.Dir, 0o755); err != nil {
		return nil, err
	}
	return &Store{cfg: cfg}, nil
}

func (s *Store) Append(sample model.ContainerSample) error {
	key := sample.Namespace + "_" + sample.PodUID + "_" + sample.Container
	if sample.PodUID == "" {
		key = sample.Namespace + "_" + sample.Pod + "_" + sample.Container
	}
	path := filepath.Join(s.cfg.Dir, sanitize(key)+".json")
	sf, err := s.load(path)
	if err != nil {
		return err
	}
	sf.SchemaVersion = seriesSchema
	sf.Key = key
	if n := len(sf.Raw); n > 0 && !sample.Timestamp.After(sf.Raw[n-1].Timestamp) {
		return nil
	}
	if n := len(sf.Raw); n > 0 {
		prev := sf.Raw[n-1]
		if sample.ClusterID != "" && prev.ClusterID != "" && sample.ClusterID != prev.ClusterID {
			return fmt.Errorf("refusing history append across clusters %q and %q", prev.ClusterID, sample.ClusterID)
		}
		if sample.PodUID != "" && prev.PodUID != "" && sample.PodUID != prev.PodUID {
			sf.Raw = nil
			sf.Mid = nil
			sf.Low = nil
		}
		if sample.RestartID != "" && prev.RestartID != "" && sample.RestartID != prev.RestartID {
			sample.Quality.Reset = true
		}
	}
	sf.Raw = append(sf.Raw, sample)
	sf.Raw = trimRaw(sf.Raw, sample.Timestamp.Add(-s.cfg.RawRetention))
	c := compactOf(sample)
	if n := len(sf.Raw); n >= 2 {
		if peak, ok := cpuRate(sf.Raw[n-2], sample); ok {
			c.PeakCPUMillicores = &peak
			c.CPUHist = [8]uint32{}
			c.CPUHist[rateBucket(peak)]++
		}
	}
	if sample.Quality.Reset {
		c.ResetBoundary = true
	}
	sf.Mid = appendCompact(sf.Mid, c, time.Minute, sample.Timestamp.Add(-24*time.Hour))
	sf.Low = appendCompact(sf.Low, c, 5*time.Minute, sample.Timestamp.Add(-7*24*time.Hour))
	sf.UpdatedAt = sample.Timestamp
	if err := s.save(path, sf); err != nil {
		return err
	}
	return s.enforceLimit()
}

func (s *Store) LoadWindow(window time.Duration, now time.Time) ([]model.ContainerSample, []model.Coverage, error) {
	entries, err := os.ReadDir(s.cfg.Dir)
	if err != nil {
		return nil, nil, err
	}
	cutoff := now.Add(-window)
	var samples []model.ContainerSample
	var coverage []model.Coverage
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		sf, err := s.load(filepath.Join(s.cfg.Dir, e.Name()))
		if err != nil {
			return nil, nil, err
		}
		kept := selectSamples(sf, cutoff, window)
		samples = append(samples, kept...)
		if len(kept) == 0 {
			continue
		}
		obs := kept[len(kept)-1].Timestamp.Sub(kept[0].Timestamp)
		step := s.cfg.HighResEvery
		if window > time.Hour {
			step = time.Minute
		}
		if window > 24*time.Hour {
			step = 5 * time.Minute
		}
		expected := int(window/step) + 1
		comp := 0.0
		if expected > 0 {
			comp = float64(len(kept)) / float64(expected)
			if comp > 1 {
				comp = 1
			}
		}
		coverage = append(coverage, model.Coverage{
			Namespace:       kept[0].Namespace,
			Workload:        kept[0].Pod,
			Container:       kept[0].Container,
			RequestedWindow: window,
			ObservedWindow:  obs,
			ExpectedSamples: expected,
			ActualSamples:   len(kept),
			Completeness:    comp,
			Stale:           now.Sub(kept[len(kept)-1].Timestamp) > 2*step,
		})
	}
	return samples, coverage, nil
}

func selectSamples(sf *SeriesFile, cutoff time.Time, window time.Duration) []model.ContainerSample {
	if window <= 15*time.Minute {
		return filterRaw(sf.Raw, cutoff)
	}
	src := sf.Mid
	if window > 24*time.Hour {
		src = sf.Low
	}
	var out []model.ContainerSample
	for _, c := range src {
		if c.Timestamp.Before(cutoff) {
			continue
		}
		out = append(out, c.sample())
	}
	return out
}

func filterRaw(in []model.ContainerSample, cutoff time.Time) []model.ContainerSample {
	var out []model.ContainerSample
	for _, s := range in {
		if !s.Timestamp.Before(cutoff) {
			out = append(out, s)
		}
	}
	return out
}

func compactOf(s model.ContainerSample) Compact {
	c := Compact{
		Timestamp:     s.Timestamp,
		UsageUsec:     s.CPU.UsageUsec,
		WorkingSet:    s.Memory.WorkingSetBytes,
		MaxWorkingSet: s.Memory.WorkingSetBytes,
		NrPeriods:     s.CPU.NrPeriods,
		NrThrottled:   s.CPU.NrThrottled,
		ThrottledUsec: s.CPU.ThrottledUsec,
		OOMKillEvents: s.Memory.OOMKillEvents,
		RestartCount:  s.RestartCount,
		RestartID:     s.RestartID,
		Namespace:     s.Namespace,
		Pod:           s.Pod,
		Container:     s.Container,
		PodUID:        s.PodUID,
		ContainerID:   s.ContainerID,
		ClusterID:     s.ClusterID,
	}
	if s.Memory.WorkingSetBytes != nil {
		c.MemHist[histBucket(*s.Memory.WorkingSetBytes)]++
	}
	if s.CPUPSI != nil {
		v := s.CPUPSI.SomeAvg60
		c.MaxCPUPSIAvg60 = &v
	}
	if s.MemoryPSI != nil {
		v := s.MemoryPSI.SomeAvg60
		c.MaxMemoryPSIAvg60 = &v
	}
	if s.IOPSI != nil {
		v := s.IOPSI.SomeAvg60
		c.MaxIOPSIAvg60 = &v
	}
	c.Sources = append([]model.MetricSource{}, s.Sources...)
	c.PercentileKind = "exact-sampled"
	if s.Scheduler != nil && s.Scheduler.Available() {
		c.SchedulerEvents = s.Scheduler.WaitEvents
		c.SchedulerTotalNs = s.Scheduler.WaitTotalNs
		c.SchedulerMaxNs = s.Scheduler.WaitMaxNs
		c.SchedulerUnmatched = s.Scheduler.UnmatchedEvents
		c.SchedulerDropped = s.Scheduler.DroppedEvents
		if len(s.Scheduler.WaitHistogram) > 0 {
			c.SchedulerHist = make([]uint32, len(s.Scheduler.WaitHistogram))
			for i, v := range s.Scheduler.WaitHistogram {
				if v > math.MaxUint32 {
					c.SchedulerHist[i] = math.MaxUint32
				} else {
					c.SchedulerHist[i] = uint32(v)
				}
			}
		}
	}
	return c
}

func cpuRate(prev, cur model.ContainerSample) (float64, bool) {
	if prev.CPU.UsageUsec == nil || cur.CPU.UsageUsec == nil {
		return 0, false
	}
	dt := cur.Timestamp.Sub(prev.Timestamp).Seconds()
	if dt <= 0 || *cur.CPU.UsageUsec < *prev.CPU.UsageUsec {
		return 0, false
	}
	return (float64(*cur.CPU.UsageUsec-*prev.CPU.UsageUsec) / dt) * 1000.0 / 1_000_000.0, true
}

func rateBucket(millicores float64) int {
	switch {
	case millicores < 10:
		return 0
	case millicores < 50:
		return 1
	case millicores < 100:
		return 2
	case millicores < 250:
		return 3
	case millicores < 500:
		return 4
	case millicores < 1000:
		return 5
	case millicores < 2000:
		return 6
	default:
		return 7
	}
}

func histBucket(v uint64) int {
	switch {
	case v < 1<<20:
		return 0
	case v < 16<<20:
		return 1
	case v < 64<<20:
		return 2
	case v < 256<<20:
		return 3
	case v < 1<<30:
		return 4
	case v < 4<<30:
		return 5
	case v < 16<<30:
		return 6
	default:
		return 7
	}
}

func (c Compact) sample() model.ContainerSample {
	ws := c.WorkingSet
	if c.MaxWorkingSet != nil {
		ws = c.MaxWorkingSet
	}
	s := model.ContainerSample{
		Timestamp:    c.Timestamp,
		Namespace:    c.Namespace,
		Pod:          c.Pod,
		PodUID:       c.PodUID,
		Container:    c.Container,
		ContainerID:  c.ContainerID,
		ClusterID:    c.ClusterID,
		RestartCount: c.RestartCount,
		RestartID:    c.RestartID,
		CPU: model.CPUStats{
			UsageUsec:      c.UsageUsec,
			NrPeriods:      c.NrPeriods,
			NrThrottled:    c.NrThrottled,
			ThrottledUsec:  c.ThrottledUsec,
			PeakMillicores: c.PeakCPUMillicores,
		},
		Memory:  model.MemoryStats{WorkingSetBytes: ws, OOMKillEvents: c.OOMKillEvents},
		Sources: append([]model.MetricSource{}, c.Sources...),
		Quality: model.Quality{
			Downsampled:        true,
			HistogramEstimate:  c.PercentileKind != "exact-sampled",
			Reset:              c.ResetBoundary,
			CollectionInterval: "compact-bucket",
		},
	}
	if len(s.Sources) == 0 {
		s.Sources = []model.MetricSource{model.SourceCgroup}
	}
	if c.MaxCPUPSIAvg60 != nil {
		s.CPUPSI = &model.PSISample{SomeAvg60: *c.MaxCPUPSIAvg60}
	}
	if c.MaxMemoryPSIAvg60 != nil {
		s.MemoryPSI = &model.PSISample{SomeAvg60: *c.MaxMemoryPSIAvg60}
	}
	if c.MaxIOPSIAvg60 != nil {
		s.IOPSI = &model.PSISample{SomeAvg60: *c.MaxIOPSIAvg60}
	}
	if c.SchedulerEvents != nil {
		hist := make([]uint64, len(c.SchedulerHist))
		for i, v := range c.SchedulerHist {
			hist[i] = uint64(v)
		}
		st := model.SchedulerStats{
			WaitEvents:      c.SchedulerEvents,
			WaitTotalNs:     c.SchedulerTotalNs,
			WaitMaxNs:       c.SchedulerMaxNs,
			WaitHistogram:   hist,
			UnmatchedEvents: c.SchedulerUnmatched,
			DroppedEvents:   c.SchedulerDropped,
		}
		model.ApplySchedulerPercentiles(&st)
		s.Scheduler = &st
		s.Quality.HistogramEstimate = true
	}
	return s
}

func mergeUint32Hist(a, b []uint32) []uint32 {
	n := len(a)
	if len(b) > n {
		n = len(b)
	}
	if n == 0 {
		return nil
	}
	out := make([]uint32, n)
	for i := 0; i < n; i++ {
		var av, bv uint32
		if i < len(a) {
			av = a[i]
		}
		if i < len(b) {
			bv = b[i]
		}
		sum := uint64(av) + uint64(bv)
		if sum > math.MaxUint32 {
			out[i] = math.MaxUint32
		} else {
			out[i] = uint32(sum)
		}
	}
	return out
}

func addUint64(a, b *uint64) *uint64 {
	if a == nil && b == nil {
		return nil
	}
	var v uint64
	if a != nil {
		v += *a
	}
	if b != nil {
		v += *b
	}
	return &v
}

func lastUint64(prev, cur *uint64) *uint64 {
	if cur != nil {
		return cur
	}
	return prev
}

func appendCompact(in []Compact, c Compact, every time.Duration, cutoff time.Time) []Compact {
	if n := len(in); n > 0 && c.Timestamp.Sub(in[n-1].Timestamp) < every {
		prev := in[n-1]
		if c.ResetBoundary {
			in = append(in, c)
		} else {
			if prev.MaxWorkingSet != nil && (c.MaxWorkingSet == nil || *prev.MaxWorkingSet > *c.MaxWorkingSet) {
				c.MaxWorkingSet = prev.MaxWorkingSet
			}
			if prev.PeakCPUMillicores != nil && (c.PeakCPUMillicores == nil || *prev.PeakCPUMillicores > *c.PeakCPUMillicores) {
				c.PeakCPUMillicores = prev.PeakCPUMillicores
			}
			c.MaxCPUPSIAvg60 = maxFloat(prev.MaxCPUPSIAvg60, c.MaxCPUPSIAvg60)
			c.MaxMemoryPSIAvg60 = maxFloat(prev.MaxMemoryPSIAvg60, c.MaxMemoryPSIAvg60)
			c.MaxIOPSIAvg60 = maxFloat(prev.MaxIOPSIAvg60, c.MaxIOPSIAvg60)
			for i := range c.MemHist {
				c.MemHist[i] += prev.MemHist[i]
				c.CPUHist[i] += prev.CPUHist[i]
			}
			c.SchedulerHist = mergeUint32Hist(prev.SchedulerHist, c.SchedulerHist)
			c.SchedulerEvents = addUint64(prev.SchedulerEvents, c.SchedulerEvents)
			c.SchedulerTotalNs = addUint64(prev.SchedulerTotalNs, c.SchedulerTotalNs)
			c.SchedulerUnmatched = lastUint64(prev.SchedulerUnmatched, c.SchedulerUnmatched)
			c.SchedulerDropped = lastUint64(prev.SchedulerDropped, c.SchedulerDropped)
			if prev.SchedulerMaxNs != nil && (c.SchedulerMaxNs == nil || *prev.SchedulerMaxNs > *c.SchedulerMaxNs) {
				c.SchedulerMaxNs = prev.SchedulerMaxNs
			}
			c.PercentileKind = "approximate-histogram"
			in[n-1] = c
		}
	} else {
		in = append(in, c)
	}
	i := 0
	for i < len(in) && in[i].Timestamp.Before(cutoff) {
		i++
	}
	return append([]Compact{}, in[i:]...)
}

func (s *Store) load(path string) (*SeriesFile, error) {
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return &SeriesFile{SchemaVersion: seriesSchema}, nil
	}
	if err != nil {
		return nil, err
	}
	payload := b
	var env envelope
	if err := json.Unmarshal(b, &env); err == nil && env.Checksum != "" && len(env.Payload) > 0 {
		sum := sha256.Sum256(env.Payload)
		if hex.EncodeToString(sum[:]) != env.Checksum {
			return nil, fmt.Errorf("corrupt history file %s: checksum mismatch", path)
		}
		payload = env.Payload
	}
	var sf SeriesFile
	if err := json.Unmarshal(payload, &sf); err != nil {
		return nil, fmt.Errorf("corrupt history file %s: %w", path, err)
	}
	if sf.SchemaVersion != 0 && sf.SchemaVersion != 1 && sf.SchemaVersion != seriesSchema {
		return nil, fmt.Errorf("unsupported history schema %d in %s", sf.SchemaVersion, path)
	}
	return &sf, nil
}

func (s *Store) save(path string, sf *SeriesFile) error {
	sf.SchemaVersion = seriesSchema
	payload, err := json.Marshal(sf)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(payload)
	b, err := json.Marshal(envelope{Checksum: hex.EncodeToString(sum[:]), Payload: payload})
	if err != nil {
		return err
	}
	return storage.WriteAtomic(path, append(b, '\n'))
}

func (s *Store) enforceLimit() error {
	var total int64
	type aged struct {
		path string
		mod  time.Time
		size int64
	}
	var list []aged
	err := filepath.Walk(s.cfg.Dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		total += info.Size()
		list = append(list, aged{path, info.ModTime(), info.Size()})
		return nil
	})
	if err != nil {
		return err
	}
	for total > s.cfg.MaxBytes && s.cfg.MaxBytes > 0 && len(list) > 0 {
		oldest := 0
		for j := 1; j < len(list); j++ {
			if list[j].mod.Before(list[oldest].mod) {
				oldest = j
			}
		}
		_ = os.Remove(list[oldest].path)
		total -= list[oldest].size
		list = append(list[:oldest], list[oldest+1:]...)
	}
	return nil
}

func trimRaw(in []model.ContainerSample, cutoff time.Time) []model.ContainerSample {
	i := 0
	for i < len(in) && in[i].Timestamp.Before(cutoff) {
		i++
	}
	return append([]model.ContainerSample{}, in[i:]...)
}

func maxFloat(a, b *float64) *float64 {
	switch {
	case a == nil:
		return b
	case b == nil:
		return a
	case *a >= *b:
		return a
	default:
		return b
	}
}

func (s *Store) loadAll() ([]SeriesFile, error) {
	entries, err := os.ReadDir(s.cfg.Dir)
	if err != nil {
		return nil, err
	}
	var out []SeriesFile
	for _, e := range entries {
		if e.IsDir() || filepath.Ext(e.Name()) != ".json" {
			continue
		}
		sf, err := s.load(filepath.Join(s.cfg.Dir, e.Name()))
		if err != nil {
			return nil, err
		}
		out = append(out, *sf)
	}
	return out, nil
}

func (s *Store) Export(cluster model.ClusterIdentity, node model.NodeIdentity, interval time.Duration) (*Export, error) {
	series, err := s.loadAll()
	if err != nil {
		return nil, err
	}
	return &Export{
		SchemaVersion: seriesSchema,
		Kind:          "kubepulse.history",
		Cluster:       cluster,
		Node:          node,
		CollectedAt:   time.Now().UTC(),
		Interval:      interval,
		Series:        series,
	}, nil
}

// ExportSummaries publishes compact window evidence and leaves raw history on disk.
func (s *Store) ExportSummaries(cluster model.ClusterIdentity, node model.NodeIdentity, interval time.Duration, now time.Time) (*Export, error) {
	series, err := s.loadAll()
	if err != nil {
		return nil, err
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	out := &Export{
		SchemaVersion: seriesSchema,
		Kind:          "kubepulse.history",
		Cluster:       cluster,
		Node:          node,
		CollectedAt:   now,
		Interval:      interval,
	}
	for _, window := range []Window{Window15m, Window1h, Window24h, Window7d} {
		dur, err := ParseWindow(string(window))
		if err != nil {
			return nil, err
		}
		sum := WindowSummary{Window: window}
		capN := publishedSampleCap(window)
		for i := range series {
			kept := publishedSamples(&series[i], now.Add(-dur), dur)
			if cov, ok := coverageFromSamples(kept, dur, now); ok {
				sum.Coverage = append(sum.Coverage, cov)
			}
			sum.Samples = append(sum.Samples, downsamplePublished(kept, capN)...)
		}
		out.Summaries = append(out.Summaries, sum)
	}
	return out, nil
}

func publishedSamples(sf *SeriesFile, cutoff time.Time, window time.Duration) []model.ContainerSample {
	src := sf.Mid
	if window > 24*time.Hour {
		src = sf.Low
	}
	if len(src) == 0 {
		return filterRaw(sf.Raw, cutoff)
	}
	var out []model.ContainerSample
	for _, c := range src {
		if c.Timestamp.Before(cutoff) {
			continue
		}
		out = append(out, c.sample())
	}
	return out
}

func publishedSampleCap(window Window) int {
	switch window {
	case Window15m:
		return 6
	case Window1h:
		return 4
	default:
		return 3
	}
}

func downsamplePublished(in []model.ContainerSample, capN int) []model.ContainerSample {
	if capN < 3 {
		capN = 3
	}
	if len(in) <= capN {
		return in
	}
	out := make([]model.ContainerSample, 0, capN)
	for i := 0; i < capN; i++ {
		start := i * len(in) / capN
		end := (i + 1) * len(in) / capN
		if end <= start {
			end = start + 1
		}
		if end > len(in) {
			end = len(in)
		}
		out = append(out, mergePublishedBucket(in[start:end]))
	}
	return out
}

func mergePublishedBucket(bucket []model.ContainerSample) model.ContainerSample {
	merged := bucket[len(bucket)-1]
	merged.Quality.Downsampled = true
	if merged.Quality.CollectionInterval == "" {
		merged.Quality.CollectionInterval = "published-summary"
	}
	var peak *float64
	var ws *uint64
	var cpuPSI, memPSI, ioPSI *float64
	for _, s := range bucket {
		if s.CPU.PeakMillicores != nil && (peak == nil || *s.CPU.PeakMillicores > *peak) {
			v := *s.CPU.PeakMillicores
			peak = &v
		}
		if s.Memory.WorkingSetBytes != nil && (ws == nil || *s.Memory.WorkingSetBytes > *ws) {
			v := *s.Memory.WorkingSetBytes
			ws = &v
		}
		if s.Memory.PeakBytes != nil && (ws == nil || *s.Memory.PeakBytes > *ws) {
			v := *s.Memory.PeakBytes
			ws = &v
		}
		if s.CPUPSI != nil && (cpuPSI == nil || s.CPUPSI.SomeAvg60 > *cpuPSI) {
			v := s.CPUPSI.SomeAvg60
			cpuPSI = &v
		}
		if s.MemoryPSI != nil && (memPSI == nil || s.MemoryPSI.SomeAvg60 > *memPSI) {
			v := s.MemoryPSI.SomeAvg60
			memPSI = &v
		}
		if s.IOPSI != nil && (ioPSI == nil || s.IOPSI.SomeAvg60 > *ioPSI) {
			v := s.IOPSI.SomeAvg60
			ioPSI = &v
		}
		if s.Quality.Reset {
			merged.Quality.Reset = true
		}
	}
	if peak != nil {
		merged.CPU.PeakMillicores = peak
	}
	if ws != nil {
		merged.Memory.WorkingSetBytes = ws
	}
	if cpuPSI != nil {
		merged.CPUPSI = &model.PSISample{SomeAvg60: *cpuPSI}
	}
	if memPSI != nil {
		merged.MemoryPSI = &model.PSISample{SomeAvg60: *memPSI}
	}
	if ioPSI != nil {
		merged.IOPSI = &model.PSISample{SomeAvg60: *ioPSI}
	}
	return merged
}

func coverageFromSamples(kept []model.ContainerSample, window time.Duration, now time.Time) (model.Coverage, bool) {
	if len(kept) == 0 {
		return model.Coverage{}, false
	}
	step := 15 * time.Second
	if window > 15*time.Minute {
		step = time.Minute
	}
	if window > 24*time.Hour {
		step = 5 * time.Minute
	}
	obs := kept[len(kept)-1].Timestamp.Sub(kept[0].Timestamp)
	expected := int(window/step) + 1
	comp := float64(len(kept)) / float64(expected)
	if comp > 1 {
		comp = 1
	}
	return model.Coverage{
		Namespace:       kept[0].Namespace,
		Workload:        kept[0].Pod,
		Container:       kept[0].Container,
		RequestedWindow: window,
		ObservedWindow:  obs,
		ExpectedSamples: expected,
		ActualSamples:   len(kept),
		Completeness:    comp,
		Stale:           now.Sub(kept[len(kept)-1].Timestamp) > 2*step,
	}, true
}

func SamplesFromExport(exp *Export, window time.Duration, now time.Time) ([]model.ContainerSample, []model.Coverage, error) {
	if exp == nil {
		return nil, nil, nil
	}
	if exp.SchemaVersion != 0 && exp.SchemaVersion != 1 && exp.SchemaVersion != seriesSchema {
		return nil, nil, fmt.Errorf("unsupported history export schema %d", exp.SchemaVersion)
	}
	if len(exp.Summaries) > 0 {
		samples, coverage := samplesFromSummaries(exp, window)
		if exp.IncompleteCoverage {
			for i := range coverage {
				coverage[i].Completeness = 0
			}
		}
		return samples, coverage, nil
	}
	cutoff := now.Add(-window)
	var samples []model.ContainerSample
	var coverage []model.Coverage
	for i := range exp.Series {
		kept := selectSamples(&exp.Series[i], cutoff, window)
		samples = append(samples, kept...)
		if cov, ok := coverageFromSamples(kept, window, now); ok {
			if exp.IncompleteCoverage {
				cov.Completeness = 0
			}
			coverage = append(coverage, cov)
		}
	}
	return samples, coverage, nil
}

func samplesFromSummaries(exp *Export, window time.Duration) ([]model.ContainerSample, []model.Coverage) {
	want := Window15m
	switch {
	case window > 24*time.Hour:
		want = Window7d
	case window > time.Hour:
		want = Window24h
	case window > 15*time.Minute:
		want = Window1h
	}
	var chosen *WindowSummary
	for i := range exp.Summaries {
		if exp.Summaries[i].Window == want {
			chosen = &exp.Summaries[i]
			break
		}
	}
	if chosen == nil && len(exp.Summaries) > 0 {
		chosen = &exp.Summaries[len(exp.Summaries)-1]
	}
	if chosen == nil {
		return nil, nil
	}
	return append([]model.ContainerSample{}, chosen.Samples...), append([]model.Coverage{}, chosen.Coverage...)
}

func sanitize(s string) string {
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '/' || c == '\\' || c == ':' {
			b = append(b, '_')
			continue
		}
		b = append(b, c)
	}
	return string(b)
}
