package pricing

import "testing"

func TestParseMoneyAndRounding(t *testing.T) {
	m, err := ParseMoney("1.23456789")
	if err != nil {
		t.Fatal(err)
	}
	if m != 1_234_567 {
		t.Fatalf("got %d", m)
	}
	if m.RoundToCents() != 1_230_000 {
		t.Fatalf("cents=%d", m.RoundToCents())
	}
	if got := MoneyFromFloat(0.1).Add(MoneyFromFloat(0.2)); got != MoneyFromFloat(0.3) {
		t.Fatalf("fixed-point add failed: %d", got)
	}
	if MoneyFromFloat(1.005).RoundToCents().Format("USD") != "$1.01" {
		t.Fatalf("format=%s", MoneyFromFloat(1.005).RoundToCents().Format("USD"))
	}
}

func TestCurrencyConversionRequired(t *testing.T) {
	_, err := (Conversion{}).Apply(MicrosPerUnit)
	if err == nil {
		t.Fatal("expected conversion error")
	}
	c := Conversion{From: "EUR", To: "USD", RateMicros: MoneyFromFloat(1.1)}
	out, err := c.Apply(MoneyFromFloat(10))
	if err != nil {
		t.Fatal(err)
	}
	if out != MoneyFromFloat(11) {
		t.Fatalf("got %v", out.Float())
	}
}

func TestSameCurrency(t *testing.T) {
	if !SameCurrency("usd", "USD") {
		t.Fatal("expected match")
	}
	if SameCurrency("USD", "EUR") {
		t.Fatal("expected mismatch")
	}
}
