package project

import (
	"runtime"
	"strings"
	"testing"
)

func TestEnvironmentInfo_ReturnsOSAndArch(t *testing.T) {
	res := environmentInfo(nil)
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}
	if !strings.Contains(res.Output, runtime.GOOS) {
		t.Errorf("expected OS %q in output: %q", runtime.GOOS, res.Output)
	}
	if !strings.Contains(res.Output, runtime.GOARCH) {
		t.Errorf("expected Arch %q in output: %q", runtime.GOARCH, res.Output)
	}
}

func TestEnvironmentInfo_DetectsGo(t *testing.T) {
	res := environmentInfo(nil)
	if !res.Success {
		t.Fatalf("expected success: %s", res.Output)
	}
	if !strings.Contains(res.Output, "Go:") {
		t.Errorf("expected Go runtime detected (we're running Go tests): %q", res.Output)
	}
}
