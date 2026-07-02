package naokifile

import (
	"strconv"
	"strings"
	"time"
)

// ResolvedLimits are numeric caps derived from a merged WORKFLOWS ENVIRONMENT
// after [Environment.WithDefaults].
type ResolvedLimits struct {
	CPUCores    float64
	MemoryBytes uint64
}

// ResolvedLimits parses CPU and MEMORY from e (defaults applied first).
func (e Environment) ResolvedLimits() ResolvedLimits {
	e = e.WithDefaults()
	out := ResolvedLimits{CPUCores: 1, MemoryBytes: 1024 << 20}
	if cpu, ok := ParseCPUCores(e.CPU); ok {
		out.CPUCores = cpu
	}
	if mem, ok := ParseMemoryBytes(e.Memory); ok {
		out.MemoryBytes = mem
	}
	return out
}

// ResolvedTimeout parses TIMEOUT from e (defaults applied first).
func (e Environment) ResolvedTimeout() time.Duration {
	e = e.WithDefaults()
	d, err := time.ParseDuration(strings.TrimSpace(e.Timeout))
	if err != nil || d <= 0 {
		return 30 * time.Minute
	}
	return d
}

// ParseCPUCores accepts "1", "1.5", or millicpu like "500m".
func ParseCPUCores(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	if strings.HasSuffix(s, "m") {
		n, err := strconv.ParseFloat(strings.TrimSuffix(s, "m"), 64)
		if err != nil || n <= 0 {
			return 0, false
		}
		return n / 1000, true
	}
	n, err := strconv.ParseFloat(s, 64)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// ParseMemoryBytes accepts plain bytes ("1024") or unit-suffixed strings
// like "512Mi", "1Gi", "256M".
func ParseMemoryBytes(s string) (uint64, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	multipliers := []struct {
		suffix string
		mult   uint64
	}{
		{"Ki", 1 << 10}, {"Mi", 1 << 20}, {"Gi", 1 << 30}, {"Ti", 1 << 40},
		{"K", 1_000}, {"M", 1_000_000}, {"G", 1_000_000_000}, {"T", 1_000_000_000_000},
	}
	for _, m := range multipliers {
		if strings.HasSuffix(s, m.suffix) {
			n, err := strconv.ParseUint(strings.TrimSuffix(s, m.suffix), 10, 64)
			if err != nil || n == 0 {
				return 0, false
			}
			return n * m.mult, true
		}
	}
	n, err := strconv.ParseUint(s, 10, 64)
	if err != nil || n == 0 {
		return 0, false
	}
	return n, true
}
