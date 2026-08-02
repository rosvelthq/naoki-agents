// Package naokifile defines the domain types and pure operations for the
// proprietary NAOKIFILE format: validation and fingerprinting. Parsing
// and normalization of the source-text format live behind the
// output.NaokifileParser port; this package is format-agnostic and free
// of YAML (or any other) decoder dependencies.
//
// Spec: .context/.specs/.naoki/NAOKIFILE.ts (v2)
package naokifile

// Naokifile is the parsed, normalized representation of a NAOKIFILE.
type Naokifile struct {
	Compiler    string      `json:"compiler"`
	Tag         string      `json:"tag"`
	Environment Environment `json:"environment,omitempty"`
	Image       Image       `json:"image"`
	Workflows   Workflows   `json:"workflows"`
}

// Image is the immutable, hashable, OCI-publishable definition.
type Image struct {
	Name        string      `json:"name"`
	Base        string      `json:"base"`
	Workdir     string      `json:"workdir"`
	Cmd         []string    `json:"cmd,omitempty"`
	Ports       []string    `json:"ports,omitempty"`
	Environment Environment `json:"environment,omitempty"`
	Build       Script      `json:"build"`
	Verify      Script      `json:"verify,omitempty"`
}

// Workflows is the per-job execution surface. NOT part of the image hash.
type Workflows struct {
	Environment Environment       `json:"environment,omitempty"`
	Scripts     map[string]Script `json:"scripts,omitempty"`
}

// SetupScriptName is the canonical name of the required bootstrap script.
const SetupScriptName = "SETUP"

// RunScriptName is the canonical name of the required run script.
const RunScriptName = "RUN"

// BuildScriptName is optional; used with START when run_mode=build_start (Q10µ).
const BuildScriptName = "BUILD"

// StartScriptName is the long-running script for run_mode=build_start.
// Soft fallback to RUN when missing (warn at boot).
const StartScriptName = "START"

// ParseResult bundles the struct view and the canonical byte view returned
// by a NaokifileParser.
type ParseResult struct {
	Naokifile       Naokifile
	NormalizedBytes []byte
}
