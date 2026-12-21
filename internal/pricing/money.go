package pricing

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Money is a fixed-point amount in micros of the currency unit
// (1 unit = 1_000_000 micros). Never mix currencies without Conversion.
type Money int64

const MicrosPerUnit Money = 1_000_000

// HoursPerMonth is the conventional cloud billing month length.
const HoursPerMonth = 730

func MoneyFromFloat(v float64) Money {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return Money(math.Round(v * float64(MicrosPerUnit)))
}

func ParseMoney(s string) (Money, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty money string")
	}
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}
	parts := strings.SplitN(s, ".", 2)
	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse money %q: %w", s, err)
	}
	var frac int64
	if len(parts) == 2 {
		fracStr := parts[1]
		if len(fracStr) > 6 {
			fracStr = fracStr[:6]
		}
		for len(fracStr) < 6 {
			fracStr += "0"
		}
		frac, err = strconv.ParseInt(fracStr, 10, 64)
		if err != nil {
			return 0, fmt.Errorf("parse money fraction %q: %w", s, err)
		}
	}
	m := Money(whole)*MicrosPerUnit + Money(frac)
	if neg {
		m = -m
	}
	return m, nil
}

func (m Money) Float() float64 {
	return float64(m) / float64(MicrosPerUnit)
}

func (m Money) Add(o Money) Money { return m + o }
func (m Money) Sub(o Money) Money { return m - o }

func (m Money) MulInt(n int64) Money { return m * Money(n) }

func (m Money) DivInt(n int64) Money {
	if n == 0 {
		return 0
	}
	return m / Money(n)
}

// RoundToCents rounds to two decimal places of the currency unit.
func (m Money) RoundToCents() Money {
	const cent = MicrosPerUnit / 100
	if m >= 0 {
		return ((m + cent/2) / cent) * cent
	}
	return ((m - cent/2) / cent) * cent
}

func (m Money) Format(currency string) string {
	sign := ""
	v := m
	if v < 0 {
		sign = "-"
		v = -v
	}
	whole := v / MicrosPerUnit
	frac := v % MicrosPerUnit
	cents := (frac + 5000) / 10000 // round to 2 decimals from micros
	if cents >= 100 {
		whole++
		cents -= 100
	}
	sym := currencySymbol(currency)
	return fmt.Sprintf("%s%s%d.%02d", sign, sym, whole, cents)
}

func currencySymbol(currency string) string {
	switch strings.ToUpper(currency) {
	case "", "USD":
		return "$"
	case "EUR":
		return "€"
	case "GBP":
		return "£"
	default:
		return strings.ToUpper(currency) + " "
	}
}

// Conversion converts between currencies. Absent rates refuse mixing.
type Conversion struct {
	From string
	To   string
	// RateMicros is how many micros of To equal 1 unit of From.
	RateMicros Money
}

func (c Conversion) Apply(m Money) (Money, error) {
	if c.From == "" || c.To == "" || c.RateMicros <= 0 {
		return 0, fmt.Errorf("currency conversion requires from, to, and a positive rate")
	}
	if strings.EqualFold(c.From, c.To) {
		return m, nil
	}
	return m * c.RateMicros / MicrosPerUnit, nil
}

func SameCurrency(a, b string) bool {
	return strings.EqualFold(strings.TrimSpace(a), strings.TrimSpace(b))
}
