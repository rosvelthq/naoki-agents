// Package buildmeta serves GET /healthz?meta=signature from package-level
// defaults, optionally overridden by a generated init (zz_meta_signature_gen.go).
//
// Committed defaults:
//
//	metaSignature       = ""
//	metaSignatureStatus = 404
//
// build-docker writes zz_meta_signature_gen.go (gitignored) whose init sets
// metaSignature to the pre-sealed blob and metaSignatureStatus to 200.
//
// Wire contract stays ?meta=signature + JSON field "signature".
package buildmeta

import (
	"encoding/base64"
)

// Default / override targets. Generated init overwrites these.
var (
	metaSignature       = ""
	metaSignatureStatus = 404
)

// ObfuscationKey is public on purpose (deterrence only). build-docker and
// healthz-meta must use the same value when sealing/opening.
const ObfuscationKey = "naoki-healthz-meta-v1"

// MetaSignature is the plaintext build meta sealed at image build time.
type MetaSignature struct {
	BuiltAt       string `json:"built-at"`
	CommitHead    string `json:"commit-head"`
	BranchHead    string `json:"branch-head"`
	Author        string `json:"author"`
	Origin        string `json:"origin"`
	DirtyWorktree bool   `json:"dirty-worktree"`
}

// MetaSignatureStatus is 200 (ok) or 404 (missing). Gen init is the only override path.
func MetaSignatureStatus() int {
	return metaSignatureStatus
}

// MetaSignatureSealed returns the pre-sealed blob (empty unless status is 200).
func MetaSignatureSealed() string {
	return metaSignature
}

// MetaSignatureField is the JSON value for healthz ?meta=signature:
// sealed string when status is 200 with non-empty content, otherwise 404.
func MetaSignatureField() any {
	if metaSignatureStatus == 200 && metaSignature != "" {
		return metaSignature
	}
	return 404
}

// Seal XOR-obfuscates payload then base64-encodes it.
func Seal(payload []byte) string {
	out := make([]byte, len(payload))
	key := []byte(ObfuscationKey)
	for i, b := range payload {
		out[i] = b ^ key[i%len(key)]
	}
	return base64.StdEncoding.EncodeToString(out)
}

// Open reverses Seal.
func Open(sealed string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(sealed)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(raw))
	key := []byte(ObfuscationKey)
	for i, b := range raw {
		out[i] = b ^ key[i%len(key)]
	}
	return out, nil
}
