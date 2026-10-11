package appvars

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ModelCapabilities is the open JSON policy on apv_llm_models.capabilities.
// Empty {} means no extra policy (adapter defaults). Unknown top-level keys
// are ignored at runtime; schema evolves via migration + seed.
type ModelCapabilities struct {
	Reasoning *ReasoningCaps `json:"reasoning,omitempty"`
	Sampling  *SamplingCaps  `json:"sampling,omitempty"`
}

// ReasoningCaps is the canonical dial (adapters map to vendor wire).
type ReasoningCaps struct {
	Levels  []string `json:"levels"`
	Default string   `json:"default"`
}

// SamplingCaps holds knobs the model still honors. Omit unsupported keys.
type SamplingCaps struct {
	Temperature *SamplingRange `json:"temperature,omitempty"`
	TopP        *SamplingRange `json:"top_p,omitempty"`
	TopK        *SamplingRange `json:"top_k,omitempty"`
}

// SamplingRange is a clampable continuous knob. Decimals is UI/clamp step (0|1|2).
type SamplingRange struct {
	Min      float64 `json:"min"`
	Max      float64 `json:"max"`
	Default  float64 `json:"default"`
	Decimals int     `json:"decimals"`
}

// ParseCapabilities fail-soft: bad or empty JSON → zero value ({}).
func ParseCapabilities(raw []byte) ModelCapabilities {
	raw = trimJSONSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return ModelCapabilities{}
	}
	var caps ModelCapabilities
	if err := json.Unmarshal(raw, &caps); err != nil {
		return ModelCapabilities{}
	}
	return caps
}

// ValidateCapabilities is strict (seed/tests). Runtime load uses ParseCapabilities.
func ValidateCapabilities(caps ModelCapabilities) error {
	if caps.Reasoning != nil {
		if len(caps.Reasoning.Levels) == 0 {
			return fmt.Errorf("reasoning.levels must be non-empty")
		}
		def := strings.TrimSpace(caps.Reasoning.Default)
		if def == "" {
			return fmt.Errorf("reasoning.default is required when reasoning is set")
		}
		ok := false
		for _, level := range caps.Reasoning.Levels {
			if strings.EqualFold(strings.TrimSpace(level), def) {
				ok = true
				break
			}
		}
		if !ok {
			return fmt.Errorf("reasoning.default %q not in levels", caps.Reasoning.Default)
		}
	}
	if caps.Sampling == nil {
		return nil
	}
	for name, r := range map[string]*SamplingRange{
		"temperature": caps.Sampling.Temperature,
		"top_p":       caps.Sampling.TopP,
		"top_k":       caps.Sampling.TopK,
	} {
		if r == nil {
			continue
		}
		if err := validateSamplingRange(name, r); err != nil {
			return err
		}
	}
	return nil
}

func validateSamplingRange(name string, r *SamplingRange) error {
	if r.Min > r.Max {
		return fmt.Errorf("sampling.%s: min > max", name)
	}
	if r.Default < r.Min || r.Default > r.Max {
		return fmt.Errorf("sampling.%s: default out of range", name)
	}
	if r.Decimals < 0 || r.Decimals > 2 {
		return fmt.Errorf("sampling.%s: decimals must be 0, 1, or 2", name)
	}
	return nil
}

// ReasoningDefault returns the catalog default dial, or "" when absent.
// ReasoningLevels are the levels the model admits, as declared by the
// catalogue. Empty means the catalogue says nothing, which callers read as
// "unknown", not as "none".
func (c ModelCapabilities) ReasoningLevels() []string {
	if c.Reasoning == nil {
		return nil
	}
	return c.Reasoning.Levels
}

func (c ModelCapabilities) ReasoningDefault() string {
	if c.Reasoning == nil {
		return ""
	}
	return strings.TrimSpace(c.Reasoning.Default)
}

func trimJSONSpace(raw []byte) []byte {
	i, j := 0, len(raw)
	for i < j && (raw[i] == ' ' || raw[i] == '\n' || raw[i] == '\t' || raw[i] == '\r') {
		i++
	}
	for j > i && (raw[j-1] == ' ' || raw[j-1] == '\n' || raw[j-1] == '\t' || raw[j-1] == '\r') {
		j--
	}
	return raw[i:j]
}
