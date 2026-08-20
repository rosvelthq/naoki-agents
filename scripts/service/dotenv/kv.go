package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// kvEntry is one get/def/spy value. value is the raw string from the file when
// defined and mode is get (no type coercion); null when defined is false.
type kvEntry struct {
	Value   any  `json:"value"`
	Defined bool `json:"defined"`
}

type revealMode int

const (
	revealGet revealMode = iota // raw value
	revealDef                   // no hint: "***" when non-empty
	revealSpy                   // peek: tips for long values only
)

// shortValueMax is the max length that may be fully hidden under spy.
// Shorter secrets must not leak prefix/suffix.
const shortValueMax = 16

func lookupMap(m map[string]string, keys []string, mode revealMode) map[string]kvEntry {
	out := make(map[string]kvEntry, len(keys))
	for _, raw := range keys {
		k := normalizeLookupKey(raw)
		if k == "" {
			continue
		}
		entry := kvEntry{Value: nil, Defined: false}
		if v, ok := m[k]; ok {
			entry.Defined = true
			switch mode {
			case revealDef:
				entry.Value = redactFully(v)
			case revealSpy:
				entry.Value = peekValue(v)
			default:
				entry.Value = v
			}
		}
		out[k] = entry
	}
	return out
}

func writeKVJSON(entries map[string]kvEntry) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(entries)
}

func redactFully(value string) string {
	if value == "" {
		return ""
	}
	return "***"
}

// peekValue shows a small tip for long values; short values stay fully redacted.
// Same rule for every value (including multiline): trim, then first4***last4.
func peekValue(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if len(value) <= shortValueMax {
		return "***"
	}
	return value[:4] + "***" + value[len(value)-4:]
}

func requireKeys(keys []string) error {
	if len(keys) == 0 {
		return fmt.Errorf("expected one or more keys")
	}
	for _, k := range keys {
		if normalizeLookupKey(k) == "" {
			return fmt.Errorf("empty key")
		}
	}
	return nil
}
