package cadvisor

import "testing"

func TestParse(t *testing.T) {
	text := `
# HELP container_cpu_cfs_throttled_periods_total
container_cpu_cfs_periods_total{container="app",namespace="prod",pod="api-1"} 100 1
container_cpu_cfs_throttled_periods_total{container="app",namespace="prod",pod="api-1"} 7 1
container_cpu_cfs_throttled_seconds_total{container="app",namespace="prod",pod="api-1"} 0.25 1
container_memory_working_set_bytes{container="app",namespace="prod",pod="api-1"} 1.048576e+06 1
container_cpu_cfs_periods_total{container="",namespace="prod",pod="api-1"} 100 1
`
	got := Parse(text)
	s, ok := got["prod/api-1/app"]
	if !ok {
		t.Fatalf("missing sample: %#v", got)
	}
	if s.CFSThrottled == nil || *s.CFSThrottled != 7 {
		t.Fatalf("%+v", s)
	}
	if s.WorkingSet == nil || *s.WorkingSet != 1048576 {
		t.Fatalf("ws=%v", s.WorkingSet)
	}
}
