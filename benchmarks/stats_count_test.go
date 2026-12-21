package benchmarks

import (
	"testing"

	"github.com/kubepulse/kubepulse/internal/optimization"
)

func TestPrintReferenceStats(t *testing.T) {
	for _, sz := range [][2]int{{100, 1000}, {1000, 10000}} {
		ref := CountReferenceStats(sz[0], sz[1])
		opt := optimization.OptimizedStats(synthCluster(sz[0], sz[1]))
		t.Logf("%dx%d reference %s", sz[0], sz[1], FormatStats(ref))
		t.Logf("%dx%d optimized  %s", sz[0], sz[1], FormatStats(opt))
	}
}
