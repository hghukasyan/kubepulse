package cadvisor

import (
	"os"
	"testing"
)

func TestRecordedFixture(t *testing.T) {
	b, err := os.ReadFile("../../../testdata/cadvisor/throttled.prom")
	if err != nil {
		t.Fatal(err)
	}
	got := Parse(string(b))
	s := got["prod/api-1/app"]
	if s.CFSThrottled == nil || *s.CFSThrottled != 18 {
		t.Fatalf("%+v", s)
	}
}
