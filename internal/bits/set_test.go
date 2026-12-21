package bits

import "testing"

func TestSetOpsAndIteration(t *testing.T) {
	a := New(70)
	b := New(70)
	a.Fill(70)
	b.SetBit(1)
	b.SetBit(65)
	a.And(b)
	if a.Count() != 2 || a.Next(0) != 1 || a.Next(2) != 65 {
		t.Fatalf("and/next failed: count=%d next=%d", a.Count(), a.Next(0))
	}
	c := a.Clone()
	c.Or(b)
	c.AndNot(b)
	if c.Count() != 0 {
		t.Fatal("andnot failed")
	}
}
