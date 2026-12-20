package psi

import (
	"bufio"
	"fmt"
	"strconv"
	"strings"

	"github.com/kubepulse/kubepulse/pkg/model"
)

func Parse(text string) (model.PSISample, error) {
	var out model.PSISample
	var sawSome, sawFull bool
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return model.PSISample{}, fmt.Errorf("invalid psi line %q", line)
		}
		kind := fields[0]
		vals := map[string]string{}
		for _, f := range fields[1:] {
			k, v, ok := strings.Cut(f, "=")
			if !ok {
				return model.PSISample{}, fmt.Errorf("invalid psi field %q", f)
			}
			vals[k] = v
		}
		avg10, err := parseFloat(vals["avg10"])
		if err != nil {
			return model.PSISample{}, err
		}
		avg60, err := parseFloat(vals["avg60"])
		if err != nil {
			return model.PSISample{}, err
		}
		avg300, err := parseFloat(vals["avg300"])
		if err != nil {
			return model.PSISample{}, err
		}
		total, err := strconv.ParseUint(vals["total"], 10, 64)
		if err != nil {
			return model.PSISample{}, fmt.Errorf("invalid psi total: %w", err)
		}
		switch kind {
		case "some":
			out.SomeAvg10, out.SomeAvg60, out.SomeAvg300, out.SomeTotal = avg10, avg60, avg300, total
			sawSome = true
		case "full":
			out.FullAvg10, out.FullAvg60, out.FullAvg300, out.FullTotal = avg10, avg60, avg300, total
			sawFull = true
		default:
			return model.PSISample{}, fmt.Errorf("unknown psi kind %q", kind)
		}
	}
	if err := sc.Err(); err != nil {
		return model.PSISample{}, err
	}
	if !sawSome {
		return model.PSISample{}, fmt.Errorf("psi missing some line")
	}
	_ = sawFull
	return out, nil
}

func parseFloat(s string) (float64, error) {
	if s == "" {
		return 0, fmt.Errorf("missing psi average")
	}
	return strconv.ParseFloat(s, 64)
}
