package cadvisor

import (
	"bufio"
	"strconv"
	"strings"
)

type Sample struct {
	Namespace     string
	Pod           string
	Container     string
	CPUUsageSec   *float64
	CFSPeriods    *uint64
	CFSThrottled  *uint64
	CFSThrottledS *float64
	WorkingSet    *uint64
	MemoryUsage   *uint64
	OOMEvents     *uint64
}

type key struct {
	ns, pod, container string
}

func Parse(text string) map[string]Sample {
	out := map[key]*Sample{}
	sc := bufio.NewScanner(strings.NewReader(text))
	// cAdvisor lines can be long.
	buf := make([]byte, 0, 64*1024)
	sc.Buffer(buf, 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, labels, value, ok := parseLine(line)
		if !ok {
			continue
		}
		container := labels["container"]
		pod := labels["pod"]
		ns := labels["namespace"]
		if container == "" || pod == "" || ns == "" {
			continue
		}
		k := key{ns, pod, container}
		s := out[k]
		if s == nil {
			s = &Sample{Namespace: ns, Pod: pod, Container: container}
			out[k] = s
		}
		switch name {
		case "container_cpu_usage_seconds_total":
			if v, err := strconv.ParseFloat(value, 64); err == nil {
				s.CPUUsageSec = &v
			}
		case "container_cpu_cfs_periods_total":
			if v, err := strconv.ParseUint(trimFloat(value), 10, 64); err == nil {
				s.CFSPeriods = &v
			}
		case "container_cpu_cfs_throttled_periods_total":
			if v, err := strconv.ParseUint(trimFloat(value), 10, 64); err == nil {
				s.CFSThrottled = &v
			}
		case "container_cpu_cfs_throttled_seconds_total":
			if v, err := strconv.ParseFloat(value, 64); err == nil {
				s.CFSThrottledS = &v
			}
		case "container_memory_working_set_bytes":
			if v, err := parseUintish(value); err == nil {
				s.WorkingSet = &v
			}
		case "container_memory_usage_bytes":
			if v, err := parseUintish(value); err == nil {
				s.MemoryUsage = &v
			}
		case "container_oom_events_total":
			if v, err := strconv.ParseUint(trimFloat(value), 10, 64); err == nil {
				s.OOMEvents = &v
			}
		}
	}
	flat := make(map[string]Sample, len(out))
	for k, s := range out {
		flat[k.ns+"/"+k.pod+"/"+k.container] = *s
	}
	return flat
}

func parseLine(line string) (name string, labels map[string]string, value string, ok bool) {
	labels = map[string]string{}
	brace := strings.IndexByte(line, '{')
	if brace < 0 {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return "", nil, "", false
		}
		return fields[0], labels, fields[1], true
	}
	name = line[:brace]
	end := strings.LastIndexByte(line, '}')
	if end < 0 || end+1 >= len(line) {
		return "", nil, "", false
	}
	labelText := line[brace+1 : end]
	rest := strings.Fields(strings.TrimSpace(line[end+1:]))
	if len(rest) == 0 {
		return "", nil, "", false
	}
	value = rest[0]
	for _, part := range splitLabels(labelText) {
		k, v, found := strings.Cut(part, "=")
		if !found {
			continue
		}
		labels[k] = strings.Trim(v, `"`)
	}
	return name, labels, value, true
}

func splitLabels(s string) []string {
	var parts []string
	var cur strings.Builder
	inQuote := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '"':
			inQuote = !inQuote
			cur.WriteByte(c)
		case ',':
			if inQuote {
				cur.WriteByte(c)
			} else {
				parts = append(parts, cur.String())
				cur.Reset()
			}
		default:
			cur.WriteByte(c)
		}
	}
	if cur.Len() > 0 {
		parts = append(parts, cur.String())
	}
	return parts
}

func parseUintish(v string) (uint64, error) {
	if strings.ContainsAny(v, ".eE") {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil {
			return 0, err
		}
		return uint64(f), nil
	}
	return strconv.ParseUint(v, 10, 64)
}

func trimFloat(v string) string {
	if i := strings.IndexByte(v, '.'); i >= 0 {
		return v[:i]
	}
	return v
}
