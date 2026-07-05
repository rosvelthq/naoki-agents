package naokifile

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"hash"
	"sort"
)

// builderContract is bumped when the platform changes image build semantics.
const builderContract = "v3-nscript-ast"

// Fingerprint returns a deterministic content hash over COMPILER + IMAGE
// plus the current platform builder contract.
func Fingerprint(n Naokifile) string {
	h := sha256.New()
	writeField(h, "BUILDER_CONTRACT", builderContract)
	writeField(h, "COMPILER", n.Compiler)
	writeField(h, "NAME", n.Image.Name)
	writeField(h, "BASE", n.Image.Base)
	writeField(h, "WORKDIR", n.Image.Workdir)
	writeStringList(h, "CMD", n.Image.Cmd)
	if len(n.Image.Ports) > 0 {
		writeStringList(h, "PORTS", n.Image.Ports)
	}
	writeEnvironment(h, "IMAGE_ENVIRONMENT", n.MergedImageEnvironment())
	writeScript(h, "BUILD", n.Image.Build)
	writeScript(h, "VERIFY", n.Image.Verify)
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

func writeEnvironment(h hash.Hash, tag string, e Environment) {
	writeTag(h, tag)
	writeStringMap(h, "ARGUMENTS", e.Arguments)
	writeStringMap(h, "VARIABLES", e.Variables)
}

func writeScript(h hash.Hash, tag string, script Script) {
	writeTag(h, tag)
	writeUint64(h, uint64(len(script)))
	writeActions(h, script)
}

func writeActions(h hash.Hash, actions []Action) {
	for _, a := range actions {
		writeField(h, "KIND", string(a.Kind))
		switch a.Kind {
		case ActionRun:
			writeField(h, "RUN", a.Run)
		case ActionSet:
			writeField(h, "SET", a.Set)
		case ActionStep, ActionParallel:
			writeField(h, "LABEL", a.Label)
			writeUint64(h, uint64(len(a.Actions)))
			writeActions(h, a.Actions)
		}
	}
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
