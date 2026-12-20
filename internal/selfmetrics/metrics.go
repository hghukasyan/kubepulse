package selfmetrics

import (
	"fmt"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

type Snapshot struct {
	ScrapesTotal        uint64
	ScrapeDuration      time.Duration
	Containers          int
	HeapBytes           uint64
	RSSBytes            uint64
	GCPauseTotalNs      uint64
	HistoryBytes        int64
	LastScrapeUnix      int64
	PublishAttempts     uint64
	PublishSuccesses    uint64
	PublishErrors       uint64
	PublishBackpressure uint64
	LastPublishBytes    int
	LastPublishMs       float64
}

type Collector struct {
	scrapes atomic.Uint64
}

func (c *Collector) Observe(duration time.Duration, containers int, historyDir string) Snapshot {
	c.scrapes.Add(1)
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	s := Snapshot{
		ScrapesTotal:   c.scrapes.Load(),
		ScrapeDuration: duration,
		Containers:     containers,
		HeapBytes:      ms.HeapAlloc,
		GCPauseTotalNs: ms.PauseTotalNs,
		LastScrapeUnix: time.Now().Unix(),
		RSSBytes:       rssBytes(),
	}
	if historyDir != "" {
		s.HistoryBytes = dirSize(historyDir)
	}
	return s
}

func (s Snapshot) Prometheus() string {
	var b strings.Builder
	fmt.Fprintf(&b, "kubepulse_agent_scrapes_total %d\n", s.ScrapesTotal)
	fmt.Fprintf(&b, "kubepulse_agent_scrape_duration_seconds %.6f\n", s.ScrapeDuration.Seconds())
	fmt.Fprintf(&b, "kubepulse_agent_containers %d\n", s.Containers)
	fmt.Fprintf(&b, "kubepulse_agent_heap_bytes %d\n", s.HeapBytes)
	fmt.Fprintf(&b, "kubepulse_agent_rss_bytes %d\n", s.RSSBytes)
	fmt.Fprintf(&b, "kubepulse_agent_gc_pause_seconds_total %.6f\n", float64(s.GCPauseTotalNs)/1e9)
	fmt.Fprintf(&b, "kubepulse_agent_history_bytes %d\n", s.HistoryBytes)
	fmt.Fprintf(&b, "kubepulse_agent_last_scrape_unix %d\n", s.LastScrapeUnix)
	fmt.Fprintf(&b, "kubepulse_agent_publish_attempts_total %d\n", s.PublishAttempts)
	fmt.Fprintf(&b, "kubepulse_agent_publish_successes_total %d\n", s.PublishSuccesses)
	fmt.Fprintf(&b, "kubepulse_agent_publish_errors_total %d\n", s.PublishErrors)
	fmt.Fprintf(&b, "kubepulse_agent_publish_backpressure_total %d\n", s.PublishBackpressure)
	fmt.Fprintf(&b, "kubepulse_agent_last_publish_bytes %d\n", s.LastPublishBytes)
	fmt.Fprintf(&b, "kubepulse_agent_last_publish_duration_seconds %.6f\n", s.LastPublishMs/1000)
	return b.String()
}

func (s Snapshot) WithPublish(attempts, successes, errors, backpressure uint64, lastBytes int, lastLatency time.Duration) Snapshot {
	s.PublishAttempts = attempts
	s.PublishSuccesses = successes
	s.PublishErrors = errors
	s.PublishBackpressure = backpressure
	s.LastPublishBytes = lastBytes
	s.LastPublishMs = float64(lastLatency.Milliseconds())
	return s
}

func rssBytes() uint64 {
	b, err := os.ReadFile("/proc/self/statm")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(b))
	if len(fields) < 2 {
		return 0
	}
	pages, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		return 0
	}
	return pages * uint64(os.Getpagesize())
}

func dirSize(dir string) int64 {
	var total int64
	_ = filepathWalk(dir, func(size int64) { total += size })
	return total
}

func filepathWalk(dir string, fn func(int64)) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		p := dir + "/" + e.Name()
		if e.IsDir() {
			_ = filepathWalk(p, fn)
			continue
		}
		info, err := e.Info()
		if err == nil {
			fn(info.Size())
		}
	}
	return nil
}
