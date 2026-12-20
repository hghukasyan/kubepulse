package timeseries

import "testing"

func TestPercentileAndRate(t *testing.T) {
	vals := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	s := Summarize(vals)
	if s.P50 != 5 {
		t.Fatalf("p50=%v", s.P50)
	}
	if s.Max != 10 || s.Min != 1 {
		t.Fatalf("min/max = %v/%v", s.Min, s.Max)
	}
	rate, reset := Rate(10, 20, 2)
	if reset || rate != 5 {
		t.Fatalf("rate=%v reset=%v", rate, reset)
	}
	_, reset = Rate(20, 5, 2)
	if !reset {
		t.Fatal("expected counter reset")
	}
}

func TestRingOverwrite(t *testing.T) {
	r := NewRing[int](3)
	for i := 1; i <= 5; i++ {
		r.Push(i)
	}
	got := r.Slice()
	if len(got) != 3 || got[0] != 3 || got[2] != 5 {
		t.Fatalf("got %v", got)
	}
}
