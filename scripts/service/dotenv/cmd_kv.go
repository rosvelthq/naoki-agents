package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

func runGet(path string, keys []string, mode revealMode) error {
	if err := requireKeys(keys); err != nil {
		return err
	}
	m, err := parseConfigFile(path)
	if err != nil {
		return err
	}
	entries := lookupMap(m, keys, mode)
	return writeKVJSON(entries)
}

// runRead prints one key's raw value to stdout (exact bytes, no JSON, no extra
// newline). Missing key is an error.
func runRead(path string, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("read: expected exactly one KEY")
	}
	key := normalizeLookupKey(args[0])
	if key == "" {
		return fmt.Errorf("read: empty key")
	}
	m, err := parseConfigFile(path)
	if err != nil {
		return err
	}
	v, ok := m[key]
	if !ok {
		return fmt.Errorf("read: %s not defined", key)
	}
	_, err = os.Stdout.WriteString(v)
	return err
}

// runKeys prints a sorted JSON array of canonical key names (no values).
func runKeys(path string, args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("keys: unexpected arguments %v", args)
	}
	m, err := parseConfigFile(path)
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(keys)
}

func runSet(path string, args []string) error {
	updates, err := parseSetArgs(args)
	if err != nil {
		return err
	}
	return applyUpdates(path, updates)
}

func parseSetArgs(args []string) (map[string]string, error) {
	if len(args) == 0 {
		return nil, fmt.Errorf("set: expected KEY VALUE or --json")
	}
	if args[0] == "--json" {
		if len(args) != 2 {
			return nil, fmt.Errorf("set --json: expected a JSON object or '-' for stdin")
		}
		return parseSetJSON(args[1])
	}
	if len(args) < 2 {
		return nil, fmt.Errorf("set: expected KEY VALUE")
	}
	key := args[0]
	value := strings.Join(args[1:], " ")
	return map[string]string{key: value}, nil
}

func parseSetJSON(src string) (map[string]string, error) {
	var raw []byte
	var err error
	if src == "-" {
		raw, err = io.ReadAll(os.Stdin)
		if err != nil {
			return nil, err
		}
	} else {
		raw = []byte(src)
	}
	var obj map[string]any
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, fmt.Errorf("set --json: %w", err)
	}
	if len(obj) == 0 {
		return nil, fmt.Errorf("set --json: empty object")
	}
	out := make(map[string]string, len(obj))
	for k, v := range obj {
		s, err := jsonValueToStoredString(v)
		if err != nil {
			return nil, fmt.Errorf("set --json key %q: %w", k, err)
		}
		out[k] = s
	}
	return out, nil
}

// jsonValueToStoredString keeps a string representation without inventing types
// on disk beyond what JSON provided (numbers/bools become their literal text).
func jsonValueToStoredString(v any) (string, error) {
	switch t := v.(type) {
	case nil:
		return "", nil
	case string:
		return t, nil
	case bool:
		return strconv.FormatBool(t), nil
	case float64:
		if t == float64(int64(t)) {
			return strconv.FormatInt(int64(t), 10), nil
		}
		return strconv.FormatFloat(t, 'f', -1, 64), nil
	case json.Number:
		return t.String(), nil
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
}
