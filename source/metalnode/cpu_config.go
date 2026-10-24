package main

import "strings"

// Firecracker v1.17 custom templates leave every other CPUID bit unchanged.
func applyNestedVirtPolicy(cfg map[string]any, arch, expose string) {
	if arch != "amd64" || expose == "1" {
		return
	}
	modifiers := make([]any, 0, 2)
	for _, bit := range []struct {
		leaf string
		bit  int
	}{{"0x80000001", 2}, {"0x1", 5}} {
		modifiers = append(modifiers, map[string]any{
			"leaf": bit.leaf, "subleaf": "0x0", "flags": 0,
			"modifiers": []any{map[string]any{"register": "ecx", "bitmap": "0b" + strings.Repeat("x", 31-bit.bit) + "0" + strings.Repeat("x", bit.bit)}},
		})
	}
	cfg["cpu-config"] = map[string]any{"cpuid_modifiers": modifiers}
}
