package quantity

import "testing"

func TestFormatCPUAlwaysUsesMillicores(t *testing.T) {
	if got := FormatCPU(1000); got != "1000m" {
		t.Fatalf("got %s", got)
	}
	if got := FormatCPU(450); got != "450m" {
		t.Fatalf("got %s", got)
	}
}
