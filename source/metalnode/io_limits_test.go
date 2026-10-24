package main

import (
	"encoding/json"
	"testing"
)

func ioTestConfig() map[string]any {
	return map[string]any{
		"drives":             []any{map[string]any{"drive_id": "rootfs"}, map[string]any{"drive_id": "upper"}},
		"network-interfaces": []any{map[string]any{"iface_id": "eth0"}},
	}
}

func TestIOLimitsDefaults(t *testing.T) {
	for _, key := range []string{"NAOKI_VM_DISK_MBPS", "NAOKI_VM_DISK_IOPS", "NAOKI_VM_NET_MBITPS"} {
		t.Setenv(key, "")
	}
	cfg := ioTestConfig()
	applyIOLimits(cfg)
	raw, _ := json.Marshal(cfg)
	var got struct {
		Drives []struct {
			RateLimiter struct {
				Bandwidth struct{ Size, OneTimeBurst, RefillTime int } `json:"bandwidth"`
				Ops       struct{ Size int }                           `json:"ops"`
			} `json:"rate_limiter"`
		} `json:"drives"`
		Ifaces []struct {
			RX struct {
				Bandwidth struct{ Size int } `json:"bandwidth"`
			} `json:"rx_rate_limiter"`
			TX struct {
				Bandwidth struct{ Size int } `json:"bandwidth"`
			} `json:"tx_rate_limiter"`
		} `json:"network-interfaces"`
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	for _, d := range got.Drives {
		if d.RateLimiter.Bandwidth.Size != 1_000_000_000 || d.RateLimiter.Ops.Size != 50000 {
			t.Fatalf("drive limiter %s", raw)
		}
	}
	if got.Ifaces[0].RX.Bandwidth.Size != 62_500_000 || got.Ifaces[0].TX.Bandwidth.Size != 62_500_000 {
		t.Fatalf("net limiter %s", raw)
	}
}

func TestIOLimitsCanBeDisabled(t *testing.T) {
	t.Setenv("NAOKI_VM_DISK_MBPS", "0")
	t.Setenv("NAOKI_VM_DISK_IOPS", "0")
	t.Setenv("NAOKI_VM_NET_MBITPS", "0")
	cfg := ioTestConfig()
	applyIOLimits(cfg)
	for _, item := range cfg["drives"].([]any) {
		if _, ok := item.(map[string]any)["rate_limiter"]; ok {
			t.Fatal("disk limiter applied while disabled")
		}
	}
	if _, ok := cfg["network-interfaces"].([]any)[0].(map[string]any)["rx_rate_limiter"]; ok {
		t.Fatal("net limiter applied while disabled")
	}
}
