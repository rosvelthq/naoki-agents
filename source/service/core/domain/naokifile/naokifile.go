// Package naokifile defines the domain types and pure operations for the
// proprietary NAOKIFILE format: validation and fingerprinting. Parsing
// and normalization of the source-text format live behind the
// output.NaokifileParser port; this package is format-agnostic and free
// of YAML (or any other) decoder dependencies.
//
// Spec: .context/.naoki/NAOKIFILE.rules.md
package naokifile

// Naokifile is the parsed, normalized representation of a NAOKIFILE.
//
// The four top-level concerns are: COMPILER (parser version pin),
// TAG (human alias, excluded from the image hash), IMAGE (immutable OCI
// image definition), and WORKFLOWS (per-job execution surface, excluded
// from the image hash).
type Naokifile struct {
	// Compiler is the required SemVer-style parser/compiler version pin.
	// Implementations must reject NAOKIFILEs whose Compiler value is not
	// in their supported set. Compiler is part of the image hash.
	Compiler string `json:"compiler"`

	// Tag is a human-facing alias for the resulting image. Excluded from
	// the image hash; the OCI digest is the canonical identity.
	Tag string `json:"tag"`

	// Image is the immutable OCI image definition.
	Image Image `json:"image"`

	// Workflows is the per-job execution surface (RUNTIME contract +
	// named SCRIPTS). Not part of the image hash.
	Workflows Workflows `json:"workflows"`
}

// Image is the immutable, hashable, OCI-publishable definition. The
// allowed keys are exactly those listed in the spec (NAME, BASE,
// WORKDIR, CMD, ARGS, ENVS, BUILD, VERIFY); any additional keys are a
// parse error.
type Image struct {
	Name    string   `json:"name"`
	Base    string   `json:"base"`
	Workdir string   `json:"workdir"`
	Cmd     []string `json:"cmd,omitempty"`
	// Args are build-time variables. Visible only to BUILD/VERIFY
	// interpolation. Hash-included.
	Args map[string]string `json:"args,omitempty"`
	// Envs are environment variables baked into the OCI image's
	// metadata. Visible to BUILD/VERIFY and (at runtime) to SCRIPTS.
	// Hash-included.
	Envs   map[string]string `json:"envs,omitempty"`
	Build  Build             `json:"build"`
	Verify Verify            `json:"verify,omitempty"`
}

type Build struct {
	Steps []Step `json:"steps"`
}

type Verify struct {
	Steps []Step `json:"steps"`
}

// Workflows is the per-job execution surface. NOT part of the image hash.
type Workflows struct {
	// Runtime is the job-launch contract — applies only to SCRIPTS,
	// never to IMAGE.BUILD / IMAGE.VERIFY.
	Runtime Runtime `json:"runtime,omitempty"`
	// Scripts is a map of named script bodies. The script name "SETUP"
	// is required by the validator; any other name is user-defined and
	// optional. Script names are case-insensitive: parsers normalize them
	// to canonical UPPERCASE before storing here.
	Scripts map[string]Script `json:"scripts,omitempty"`
}

// Runtime configures how Naoki launches ephemeral jobs that execute
// SCRIPTS. CPU/Memory/Timeout are advisory hints to the runtime adapter;
// Envs/Secrets are populated into the job process at start.
type Runtime struct {
	// CPU is an opaque scheduler hint (e.g. "1", "500m").
	CPU string `json:"cpu,omitempty"`
	// Memory is an opaque scheduler hint with unit suffix (e.g. "1024Mi").
	Memory string `json:"memory,omitempty"`
	// Timeout is a Go-style duration string (e.g. "30m"). Empty means the
	// platform default ([DefaultRuntimeTimeout], currently 30m) via
	// [Runtime.WithDefaults].
	Timeout string `json:"timeout,omitempty"`
	// Envs are environment variables injected into the job process.
	// Values may contain ${VAR} / ${VAR:-default} substrings; resolution
	// is deferred to the runtime resolver, not the parser.
	Envs map[string]string `json:"envs,omitempty"`
	// Secrets are references (e.g. "secret://naoki/<name>") resolved at
	// job start. Values must be non-empty strings; the parser does not
	// enforce the reference scheme.
	Secrets map[string]string `json:"secrets,omitempty"`
}

// Script is one named command sequence under WORKFLOWS.SCRIPTS.
type Script struct {
	Steps []Step `json:"steps"`
}

// SetupScriptName is the canonical name of the required bootstrap script
// under WORKFLOWS.SCRIPTS. Always canonical UPPERCASE; adapters and
// validators reference this constant rather than hardcoding the literal.
const SetupScriptName = "SETUP"

// Step is a single command in a build / verify / script sequence.
// v1 supports only the RUN form; future forms get added as additional
// fields here rather than as a discriminated union.
type Step struct {
	Run string `json:"run"`
}

// ParseResult bundles the struct view and the canonical byte view returned
// by a [naokiagents/service/core/ports/output.NaokifileParser]. Callers
// needing semantic access use Naokifile; callers needing a stable
// on-the-wire representation use NormalizedBytes.
type ParseResult struct {
	Naokifile       Naokifile
	NormalizedBytes []byte
}
