package quantity

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

func FormatCPU(millis int64) string {
	return fmt.Sprintf("%dm", millis)
}

func FormatMemory(bytes int64) string {
	const (
		ki = 1024
		mi = 1024 * ki
		gi = 1024 * mi
	)
	switch {
	case bytes >= gi && bytes%gi == 0:
		return fmt.Sprintf("%dGi", bytes/gi)
	case bytes >= mi && bytes%mi == 0:
		return fmt.Sprintf("%dMi", bytes/mi)
	case bytes >= ki && bytes%ki == 0:
		return fmt.Sprintf("%dKi", bytes/ki)
	case bytes >= mi:
		return fmt.Sprintf("%.1fMi", float64(bytes)/float64(mi))
	default:
		return fmt.Sprintf("%d", bytes)
	}
}

func CeilDiv(n, d int64) int64 {
	if d == 0 {
		return 0
	}
	if n >= 0 {
		return (n + d - 1) / d
	}
	return n / d
}

func RoundUpMemory(bytes, quantum int64) int64 {
	if quantum <= 0 {
		return bytes
	}
	if bytes <= 0 {
		return quantum
	}
	return CeilDiv(bytes, quantum) * quantum
}

func Clamp(v, lo, hi int64) int64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func Ptr[T any](v T) *T { return &v }

func Deref(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}

func ParseCPU(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("empty cpu quantity")
	}
	if strings.HasSuffix(s, "m") {
		v, err := strconv.ParseInt(strings.TrimSuffix(s, "m"), 10, 64)
		if err != nil {
			return 0, err
		}
		return v, nil
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, err
	}
	return int64(math.Round(f * 1000)), nil
}
