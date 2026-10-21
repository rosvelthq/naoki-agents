package limits

import (
	"testing"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/services/ecosystem"
)

func TestForDriver(t *testing.T) {
	for _, tc := range []struct {
		name       string
		cpuMillis  int
		fractional bool
		wantMillis int
	}{
		{"half CPU rounds up", 500, false, 1000},
		{"one and a half CPUs round up", 1500, false, 2000},
		{"whole CPUs stay whole", 2000, false, 2000},
		{"zero stays the driver default", 0, false, 0},
		{"fractional driver keeps fractions", 1500, true, 1500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			decl := ecosystem.Declaration{Driver: "test"}
			if tc.fractional {
				decl.Capabilities = []ecosystem.Capability{ecosystem.CapFractionalCPU}
			}
			input := ecosystem.Limits{CPUMillis: tc.cpuMillis, MemoryMiB: 512, DiskMiB: 2048}
			want := input
			want.CPUMillis = tc.wantMillis
			if got := ForDriver(input, decl); got != want {
				t.Errorf("ForDriver(%+v) = %+v, want %+v", input, got, want)
			}
		})
	}
}

// TestLimitsFromNaokifile pins the conversion, and the row that matters most is
// the sub-MiB one: it must not become zero, because zero is how every driver
// spells "use your default" and an explicit request must never turn into one.
func TestFromNaokifile(t *testing.T) {
	for _, tc := range []struct {
		name       string
		env        naokifile.Environment
		wantMillis int
		wantMiB    int
	}{
		{"empty uses the NAOKIFILE defaults", naokifile.Environment{}, 1000, 1024},
		{"whole cores", naokifile.Environment{CPU: "2"}, 2000, 1024},
		{"fractional cores", naokifile.Environment{CPU: "1.5"}, 1500, 1024},
		{"millicpu", naokifile.Environment{CPU: "500m"}, 500, 1024},
		{"millicpu that float noise could shave", naokifile.Environment{CPU: "1234m"}, 1234, 1024},
		{"mebibytes", naokifile.Environment{Memory: "512Mi"}, 1000, 512},
		{"gibibytes", naokifile.Environment{Memory: "1Gi"}, 1000, 1024},
		// 1024 bytes. Truncating gives 0 and the driver silently substitutes its
		// default; rounding up gives 1 MiB, which docker still refuses for being
		// under its 6 MiB floor, so the caller is told — as it was before the
		// contract existed.
		{"a plain number is bytes, and must not round to zero", naokifile.Environment{Memory: "1024"}, 1000, 1},
		// Decimal M is 1_000_000 bytes, which is 95.37 MiB. Up, never down.
		{"decimal megabytes round up", naokifile.Environment{Memory: "100M"}, 1000, 96},
		{"junk falls back to the defaults", naokifile.Environment{CPU: "fast", Memory: "lots"}, 1000, 1024},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := FromNaokifile(tc.env)
			if got.CPUMillis != tc.wantMillis {
				t.Errorf("CPU: got %dm want %dm", got.CPUMillis, tc.wantMillis)
			}
			if got.MemoryMiB != tc.wantMiB {
				t.Errorf("memory: got %d MiB want %d MiB", got.MemoryMiB, tc.wantMiB)
			}
		})
	}
}

// TestMibCeilNeverZerosARequest is the invariant on its own, because it is the
// one that was broken once already.
func TestMibCeilNeverZerosARequest(t *testing.T) {
	for _, bytes := range []uint64{1, 512, 1024, 1<<20 - 1} {
		if got := mibCeil(bytes); got < 1 {
			t.Errorf("mibCeil(%d) = %d; a non-zero request must never become zero", bytes, got)
		}
	}
	if got := mibCeil(0); got != 0 {
		t.Errorf("mibCeil(0) = %d, want 0 — no request means the driver's default", got)
	}
}
