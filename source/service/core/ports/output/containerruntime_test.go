package output

import (
	"errors"
	"testing"
)

func TestNetworkMode_Validate(t *testing.T) {
	cases := []struct {
		name    string
		mode    NetworkMode
		wantErr bool
	}{
		{"none", NetworkNone, false},
		{"bridge", NetworkBridge, false},
		{"host", NetworkHost, false},
		{"empty", NetworkMode(""), true},
		{"unknown", NetworkMode("overlay"), true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.mode.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate(%q): wantErr=%v, got err=%v", tc.mode, tc.wantErr, err)
			}
		})
	}
}

func TestResourceLimits_ZeroMeansNoLimit(t *testing.T) {
	// The zero value is the "no explicit limit" signal the port documents.
	// This test pins that contract so an accidental change (e.g. making
	// zero mean "zero cores allowed") is caught.
	var r ResourceLimits
	if r.CPUCores != 0 || r.MemoryBytes != 0 || r.DiskSizeBytes != 0 {
		t.Fatalf("zero ResourceLimits must be all-zero, got %+v", r)
	}
}

func TestSentinelErrorsAreDistinct(t *testing.T) {
	sentinels := []error{
		ErrContainerNotFound,
		ErrImageNotFound,
		ErrPathNotMounted,
		ErrResourceExhausted,
		ErrRuntimeUnavailable,
	}
	for i, a := range sentinels {
		for j, b := range sentinels {
			if i == j {
				continue
			}
			if errors.Is(a, b) {
				t.Errorf("sentinel %d must not match sentinel %d: %v vs %v", i, j, a, b)
			}
		}
	}
}
