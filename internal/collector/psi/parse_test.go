package psi

import "testing"

func TestParse(t *testing.T) {
	p, err := Parse("some avg10=1.23 avg60=0.50 avg300=0.10 total=99\nfull avg10=0.00 avg60=0.01 avg300=0.00 total=3\n")
	if err != nil {
		t.Fatal(err)
	}
	if p.SomeAvg10 != 1.23 || p.FullTotal != 3 {
		t.Fatalf("%+v", p)
	}
}

func TestParseInvalid(t *testing.T) {
	if _, err := Parse("nope"); err == nil {
		t.Fatal("expected error")
	}
}
