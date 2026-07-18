package env

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const filePrefix = "file:"

// Bytes is opaque env-loaded bytes (PEM bodies, etc.).
type Bytes = []byte

// GetBytes loads opaque bytes from an env var.
//
//   - value starting with "file:" (after trim) → read that filesystem path
//   - otherwise → use the env value bytes as-is (e.g. PEM body from Secrets Manager)
func GetBytes(name string) Variable[Bytes] {
	resolved := ResolveKey(name)
	value, exists := lookupEnv(name)
	if !exists {
		return Variable[Bytes]{name: resolved}
	}
	b, err := bytesFromValue(value)
	if err != nil {
		return Variable[Bytes]{name: resolved, invalid: true, err: err}
	}
	loaded := Bytes(b)
	return Variable[Bytes]{name: resolved, value: &loaded}
}

// BytesDefault returns def when unset. When set, the value must load successfully.
func (v Variable[Bytes]) BytesDefault(def Bytes) (Bytes, error) {
	if v.invalid {
		var zero Bytes
		if v.err != nil {
			return zero, fmt.Errorf("environment variable %q: %w", v.name, v.err)
		}
		return zero, fmt.Errorf("environment variable %q is invalid", v.name)
	}
	if v.value == nil {
		return def, nil
	}
	return *v.value, nil
}

func bytesFromValue(value string) ([]byte, error) {
	trimmed := strings.TrimSpace(value)
	if !strings.HasPrefix(trimmed, filePrefix) {
		return []byte(value), nil
	}
	path := strings.TrimSpace(strings.TrimPrefix(trimmed, filePrefix))
	if path == "" {
		return nil, fmt.Errorf("%s prefix with empty path", filePrefix)
	}
	path, err := expandHome(path)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	return b, nil
}

func expandHome(path string) (string, error) {
	if !strings.HasPrefix(path, "~/") && path != "~" {
		return path, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("expand ~: %w", err)
	}
	if path == "~" {
		return home, nil
	}
	return filepath.Join(home, path[2:]), nil
}

// ReadFileBytes loads bytes from a filesystem path (same rules as a
// "file:…" env value). Used for legacy path-only config keys.
func ReadFileBytes(path string) ([]byte, error) {
	return bytesFromValue(filePrefix + path)
}
