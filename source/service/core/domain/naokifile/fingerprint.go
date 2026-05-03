package naokifile

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash"
	"sort"
)

// builderContract is bumped whenever the platform changes the contents
// of the image it builds on top of the user's NAOKIFILE (e.g. adjusting
// the baseline tools the Naokifile Evaluation Worker injects, like
// git). Mixing it into [Fingerprint] guarantees that cached images
// built under an older platform contract are rebuilt rather than
// silently reused.
const builderContract = "v2-baseline-git"

// Fingerprint returns a deterministic content hash over COMPILER + IMAGE
// plus the current platform builder contract.
//
// Format: "sha256:" + lowercase hex of the sha256 digest (full 64 chars).
// The "sha256:" prefix mirrors OCI digest convention so future migration
// to other algorithms is explicit.
//
// The hash changes with COMPILER, IMAGE.NAME, IMAGE.BASE, IMAGE.WORKDIR,
// IMAGE.CMD, IMAGE.ARGS, IMAGE.ENVS, the order/content of IMAGE.BUILD
// and IMAGE.VERIFY, and [builderContract].
//
// The hash is invariant to TAG, WORKFLOWS (RUNTIME and every script under
// SCRIPTS), comments, and any formatting outside command bodies.
func Fingerprint(n Naokifile) string {
	h := sha256.New()
	writeField(h, "BUILDER_CONTRACT", builderContract)
	writeField(h, "COMPILER", n.Compiler)
	writeField(h, "NAME", n.Image.Name)
	writeField(h, "BASE", n.Image.Base)
	writeField(h, "WORKDIR", n.Image.Workdir)
	writeStringList(h, "CMD", n.Image.Cmd)
	writeStringMap(h, "ARGS", n.Image.Args)
	writeStringMap(h, "ENVS", n.Image.Envs)
	writeSteps(h, "BUILD", n.Image.Build.Steps)
	writeSteps(h, "VERIFY", n.Image.Verify.Steps)
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

func writeField(h hash.Hash, tag, value string) {
	writeTag(h, tag)
	writeBytes(h, []byte(value))
}

func writeStringList(h hash.Hash, tag string, xs []string) {
	writeTag(h, tag)
	writeUint64(h, uint64(len(xs)))
	for _, s := range xs {
		writeBytes(h, []byte(s))
	}
}

// writeStringMap hashes a string-to-string map deterministically by
// sorting keys before writing. Used for IMAGE.ARGS and IMAGE.ENVS where
// declaration order is not semantically meaningful.
func writeStringMap(h hash.Hash, tag string, m map[string]string) {
	writeTag(h, tag)
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	writeUint64(h, uint64(len(keys)))
	for _, k := range keys {
		writeBytes(h, []byte(k))
		writeBytes(h, []byte(m[k]))
	}
}

func writeSteps(h hash.Hash, tag string, steps []Step) {
	writeTag(h, tag)
	writeUint64(h, uint64(len(steps)))
	for _, s := range steps {
		writeBytes(h, []byte(s.Run))
	}
}

func writeTag(h hash.Hash, tag string) {
	h.Write([]byte(tag))
	h.Write([]byte{0x00})
}

func writeBytes(h hash.Hash, b []byte) {
	writeUint64(h, uint64(len(b)))
	h.Write(b)
}

func writeUint64(h hash.Hash, n uint64) {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], n)
	h.Write(buf[:])
}
