package benchmarks

import (
	"fmt"

	"github.com/kubepulse/kubepulse/internal/optimization"
	"github.com/kubepulse/kubepulse/internal/schedule"
)

// CountReferenceStats runs the reference consolidation path and returns predicate counters.
func CountReferenceStats(nodes, pods int) schedule.Stats {
	return optimization.ReferenceStats(synthCluster(nodes, pods))
}

func FormatStats(s schedule.Stats) string {
	return fmt.Sprintf("feasible=%d rejected=%d comparisons=%d maps=%d affinity=%d topology=%d resources=%d",
		s.FeasibleCalls, s.Rejected, s.NodeComparisons, s.MapLookups, s.AffinityChecks, s.TopologyChecks, s.ResourceChecks)
}
