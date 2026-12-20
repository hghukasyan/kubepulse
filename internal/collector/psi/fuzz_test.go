package psi

import "testing"

func FuzzParse(f *testing.F) {
	f.Add("some avg10=0.00 avg60=0.00 avg300=0.00 total=0\nfull avg10=0.00 avg60=0.00 avg300=0.00 total=0\n")
	f.Add("garbage")
	f.Fuzz(func(t *testing.T, in string) {
		_, _ = Parse(in)
	})
}
