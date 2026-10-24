package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNestedVirtCPUConfig(t *testing.T) {
	for _, arch := range []string{"amd64", "arm64"} {
		for _, expose := range []string{"", "0", "true", "1"} {
			cfg := map[string]any{}
			applyNestedVirtPolicy(cfg, arch, expose)
			raw, err := json.Marshal(cfg)
			if err != nil {
				t.Fatal(err)
			}
			want := arch == "amd64" && expose != "1"
			if !want {
				if string(raw) != "{}" {
					t.Fatal(string(raw))
				}
				continue
			}
			for _, leaf := range []struct {
				leaf string
				bit  int
			}{{"0x80000001", 2}, {"0x1", 5}} {
				bitmap := "0b" + strings.Repeat("x", 31-leaf.bit) + "0" + strings.Repeat("x", leaf.bit)
				if !strings.Contains(string(raw), `"leaf":"`+leaf.leaf+`"`) || !strings.Contains(string(raw), `"bitmap":"`+bitmap+`"`) {
					t.Fatal(string(raw))
				}
			}
			if !strings.Contains(string(raw), `"cpu-config":{"cpuid_modifiers":`) || !strings.Contains(string(raw), `"register":"ecx"`) {
				t.Fatal(string(raw))
			}
		}
	}
}
