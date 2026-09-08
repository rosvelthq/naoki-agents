// Package buildmeta holds imprint fields baked into the binary at build time
// (via -ldflags -X) plus process-start time. GET /healthz?meta=signature
// returns them as an obfuscated blob — enough to deter casual peeking, not a
// real secret channel.
package buildmeta

import (
	"encoding/base64"
	"encoding/json"
	"time"
)

// Set at link time, e.g.:
//
//	-X naokiagents/service/adapters/httpapi/platform/internal/buildmeta.CommitHead=…
var (
	BuiltAt       = ""
	CommitHead    = ""
	BranchHead    = ""
	Author        = "" // link-time: base64 of "Name <email>" (spaces safe for -X)
	Origin        = "" // "GHA", build hostname, or other build host label
	DirtyWorktree = "" // "true" | "false" | ""
)

// obfuscationKey is intentionally public in the binary. XOR + base64 only
// keeps /healthz from dumping plaintext to every browser that hits it.
const obfuscationKey = "naoki-healthz-meta-v1"

// Meta is the stable JSON shape sealed into signature (kebab-case keys).
type Meta struct {
	ProcessStartedAt string `json:"process-started-at"`
	BuiltAt          string `json:"built-at"`
	CommitHead       string `json:"commit-head"`
	BranchHead       string `json:"branch-head"`
	Author           string `json:"author"`
	Origin           string `json:"origin"`
	DirtyWorktree    bool   `json:"dirty-worktree"`
}

var (
	processStartedAt string
)

func init() {
	processStartedAt = time.Now().UTC().Format(time.RFC3339)
}

// Snapshot returns the current meta. Origin is link-time only; when unset it
// stays "unknown" (never the runtime hostname — that would look like a build host).
func Snapshot() Meta {
	origin := Origin
	if origin == "" {
		origin = "unknown"
	}
	return Meta{
		ProcessStartedAt: processStartedAt,
		BuiltAt:          BuiltAt,
		CommitHead:       CommitHead,
		BranchHead:       BranchHead,
		Author:           decodeAuthor(Author),
		Origin:           origin,
		DirtyWorktree:    DirtyWorktree == "true",
	}
}

// decodeAuthor turns the link-time Author value into display text.
// New builds store base64("Name <email>") so -X never sees spaces.
// Older Name/email imprints decode as plain text when base64 fails.
func decodeAuthor(encoded string) string {
	if encoded == "" {
		return ""
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return encoded
	}
	return string(raw)
}

// Signature returns base64(XOR(json(Snapshot()))). The payload shape is fixed
// (no field selection); within a process process-started-at is process-start time.
func Signature() string {
	raw, err := json.Marshal(Snapshot())
	if err != nil {
		return ""
	}
	return Seal(raw)
}

// Seal XOR-obfuscates payload then base64-encodes it.
func Seal(payload []byte) string {
	out := make([]byte, len(payload))
	key := []byte(obfuscationKey)
	for i, b := range payload {
		out[i] = b ^ key[i%len(key)]
	}
	return base64.StdEncoding.EncodeToString(out)
}

// Open reverses Seal. Exported for operators and tests.
func Open(signature string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(signature)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(raw))
	key := []byte(obfuscationKey)
	for i, b := range raw {
		out[i] = b ^ key[i%len(key)]
	}
	return out, nil
}
