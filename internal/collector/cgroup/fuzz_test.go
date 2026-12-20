package cgroup

import "testing"

func FuzzParseCPUStat(f *testing.F) {
	f.Add("usage_usec 1\nnr_periods 2\nnr_throttled 0\nthrottled_usec 0\n")
	f.Add("bad")
	f.Fuzz(func(t *testing.T, in string) {
		_, _ = ParseCPUStat(in)
	})
}
