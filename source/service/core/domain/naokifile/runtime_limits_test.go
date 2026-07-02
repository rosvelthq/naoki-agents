package naokifile

import (
	"testing"
	"time"
)

func TestEnvironment_WithDefaults(t *testing.T) {
	e := Environment{}.WithDefaults()
	if e.CPU != DefaultRuntimeCPU || e.Memory != DefaultRuntimeMemory || e.Timeout != DefaultRuntimeTimeout {
		t.Fatalf("got %+v", e)
	}
}

func TestEnvironment_ResolvedLimits_emptyUsesDefaults(t *testing.T) {
	lim := Environment{}.ResolvedLimits()
	if lim.CPUCores != 1 {
		t.Fatalf("cpu: %v", lim.CPUCores)
	}
	if lim.MemoryBytes != 1024<<20 {
		t.Fatalf("mem: %v", lim.MemoryBytes)
	}
}

func TestEnvironment_ResolvedTimeout_emptyUses30m(t *testing.T) {
	got := (Environment{}).ResolvedTimeout()
	if got != 30*time.Minute {
		t.Fatalf("got %v", got)
	}
}

func TestParseCPUCores_and_Memory(t *testing.T) {
	if c, ok := ParseCPUCores("500m"); !ok || c != 0.5 {
		t.Fatalf("millicpu: %v %v", c, ok)
	}
	if m, ok := ParseMemoryBytes("512Mi"); !ok || m != 512<<20 {
		t.Fatalf("mebi: %v %v", m, ok)
	}
}
