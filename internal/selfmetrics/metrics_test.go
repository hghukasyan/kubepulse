package selfmetrics

import (
	"strings"
	"testing"
	"time"
)

func TestPrometheusContainsOverheadFields(t *testing.T) {
	c := &Collector{}
	s := c.Observe(12*time.Millisecond, 3, t.TempDir())
	text := s.Prometheus()
	for _, want := range []string{
		"kubepulse_agent_scrapes_total 1",
		"kubepulse_agent_containers 3",
		"kubepulse_agent_heap_bytes",
		"kubepulse_agent_scrape_duration_seconds",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %s", want, text)
		}
	}
}
