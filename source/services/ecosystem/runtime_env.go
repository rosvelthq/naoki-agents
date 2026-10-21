package ecosystem

import (
	"errors"
	"fmt"
	"strings"
)

// ValidEnvName accepts portable shell assignment names.
func ValidEnvName(name string) bool {
	if name == "" {
		return false
	}
	for i, c := range name {
		if c != '_' && !(c >= 'A' && c <= 'Z') && !(c >= 'a' && c <= 'z') && !(i > 0 && c >= '0' && c <= '9') {
			return false
		}
	}
	return true
}

// RuntimeEnvContents uses the node's single-quote format: no value is shell code.
func RuntimeEnvContents(keys []string, env map[string]string) ([]byte, error) {
	var b strings.Builder
	for _, key := range keys {
		if !ValidEnvName(key) || strings.ContainsRune(env[key], 0) {
			return nil, errors.New("invalid runtime environment variable")
		}
		quoted := "'" + strings.ReplaceAll(env[key], "'", `'\''`) + "'"
		fmt.Fprintf(&b, "%s=%s\n", key, quoted)
	}
	return []byte(b.String()), nil
}

// ParseRuntimeEnv reads only RuntimeEnvContents' assignment format, without
// invoking a shell. Embedded newlines and escaped single quotes remain literal.
func ParseRuntimeEnv(contents []byte) (map[string]string, error) {
	env := make(map[string]string)
	rest := string(contents)
	invalid := errors.New("invalid runtime environment file")
	for rest != "" {
		key, tail, ok := strings.Cut(rest, "=")
		if !ok || !ValidEnvName(key) || !strings.HasPrefix(tail, "'") {
			return nil, invalid
		}
		rest = tail[1:]
		var value strings.Builder
		for {
			part, tail, ok := strings.Cut(rest, "'")
			if !ok || strings.ContainsRune(part, 0) {
				return nil, invalid
			}
			value.WriteString(part)
			if strings.HasPrefix(tail, `\''`) {
				value.WriteByte('\'')
				rest = tail[3:]
				continue
			}
			if !strings.HasPrefix(tail, "\n") {
				return nil, invalid
			}
			rest = tail[1:]
			break
		}
		env[key] = value.String()
	}
	return env, nil
}
