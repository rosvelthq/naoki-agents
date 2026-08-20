// Command service-dotenv reads/writes the presentation service config file
// (.env or YAML) in a format-agnostic way.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "service-dotenv: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fileFlag, rest, err := parseGlobalFlags(args)
	if err != nil {
		return err
	}
	if len(rest) > 0 && (rest[0] == "help" || rest[0] == "-h" || rest[0] == "--help") {
		usage()
		return nil
	}

	root, err := gitTopLevel()
	if err != nil {
		return err
	}
	path := fileFlag
	if path == "" {
		path = presentationDotenvPath(root)
	}
	path = filepath.Clean(path)
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}

	if len(rest) > 0 {
		switch rest[0] {
		case "get":
			return runGet(path, rest[1:], revealGet)
		case "def":
			return runGet(path, rest[1:], revealDef)
		case "spy":
			return runGet(path, rest[1:], revealSpy)
		case "read":
			return runRead(path, rest[1:])
		case "keys":
			return runKeys(path, rest[1:])
		case "set":
			return runSet(path, rest[1:])
		case "json", "yaml":
			// legacy dump modes handled below
		default:
			usage()
			return fmt.Errorf("unknown command %q", rest[0])
		}
	}

	jsonMode, yamlMode, dumpArgs := peelOutput(rest)
	if len(dumpArgs) != 0 {
		usage()
		return fmt.Errorf("unexpected arguments %v", dumpArgs)
	}
	return runDump(path, jsonMode, yamlMode)
}

// parseGlobalFlags consumes -f/--file before the command keyword (nkfile-style
// context). Later command tokens are not scanned for -f.
func parseGlobalFlags(args []string) (file string, rest []string, err error) {
	for len(args) > 0 {
		a := args[0]
		switch {
		case a == "-h" || a == "--help":
			return "", []string{"help"}, nil
		case a == "-f" || a == "--file":
			if len(args) < 2 {
				return "", nil, fmt.Errorf("%s needs a path", a)
			}
			file = strings.TrimSpace(args[1])
			if file == "" {
				return "", nil, fmt.Errorf("%s needs a path", a)
			}
			args = args[2:]
		case strings.HasPrefix(a, "--file="):
			file = strings.TrimSpace(strings.TrimPrefix(a, "--file="))
			if file == "" {
				return "", nil, fmt.Errorf("--file= needs a path")
			}
			args = args[1:]
		case strings.HasPrefix(a, "-f=") && len(a) > 3:
			file = strings.TrimSpace(a[3:])
			if file == "" {
				return "", nil, fmt.Errorf("-f= needs a path")
			}
			args = args[1:]
		default:
			return file, args, nil
		}
	}
	return file, args, nil
}

func usage() {
	fmt.Fprintln(os.Stderr, `usage: service-dotenv [-f path | --file path] <command>

Context (before the keyword), same idea as nkfile -p/-t:
  -f, --file <path>   config file (default: presentation service .env)

commands:
  get KEY [KEY...]     JSON object { KEY: {value,defined} } (raw string values)
  def KEY [KEY...]     like get; value is "***" when set (no tip)
  spy KEY [KEY...]     like get; long values show tips (short → "***")
  read KEY             plain value only (one key; exact bytes, no JSON)
  keys                 JSON array of defined key names (sorted, no values)
  set KEY VALUE        set one key (VALUE may contain spaces)
  set --json '{...}'   set many keys from a JSON object
  set --json -         set many keys from JSON on stdin

  (no command)         dump file as export KEY=value lines
  json | yaml          dump as JSON object or nested YAML

keys accept ':' as '__' (INTERNAL:SESSIONS:FOO ≡ INTERNAL__SESSIONS__FOO).
formats: # FORMAT: DOTENV|SHEXPORT|YAML (default DOTENV). set preserves comments.`)
}

func runDump(path string, jsonMode, yamlMode bool) error {
	m, err := parseConfigFile(path)
	if err != nil {
		return err
	}
	if jsonMode {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(m)
	}
	if yamlMode {
		body, err := flatEnvToYAML(m)
		if err != nil {
			return err
		}
		fmt.Print(body)
		return nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("export %s=%s\n", k, strconv.Quote(m[k]))
	}
	return nil
}

func peelOutput(args []string) (jsonMode, yamlMode bool, rest []string) {
	if len(args) > 0 {
		switch args[0] {
		case "json":
			return true, false, args[1:]
		case "yaml":
			return false, true, args[1:]
		}
	}
	if len(args) > 0 {
		switch args[len(args)-1] {
		case "json":
			return true, false, args[:len(args)-1]
		case "yaml":
			return false, true, args[:len(args)-1]
		}
	}
	return false, false, args
}

func gitTopLevel() (string, error) {
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", err
	}
	return filepath.Clean(strings.TrimSpace(string(out))), nil
}

func presentationDotenvPath(repoRoot string) string {
	return filepath.Join(repoRoot, "source", "service", "presentation", "service", ".env")
}

// parseDotenvFile is deprecated; use parseConfigFile. Kept for tests calling DOTENV bodies directly.
func parseDotenvFile(path string) (map[string]string, error) {
	return parseConfigFile(path)
}

func parseEnvLines(raw string) map[string]string {
	m := make(map[string]string)
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		line = strings.TrimSpace(line)
		k, vpart, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(k)
		if k == "" {
			continue
		}
		m[normalizeEnvKey(k)] = parseValue(vpart)
	}
	return m
}

func parseValue(vpart string) string {
	s := strings.TrimSpace(vpart)
	if s == "" {
		return ""
	}
	switch s[0] {
	case '"':
		val, _ := parseDoubleQuoted(s)
		return val
	case '\'':
		val, _ := parseSingleQuoted(s)
		return val
	default:
		if i := strings.Index(s, " #"); i >= 0 {
			s = strings.TrimSpace(s[:i])
		}
		return s
	}
}

func parseDoubleQuoted(s string) (value string, end int) {
	if len(s) == 0 || s[0] != '"' {
		return "", 0
	}
	// Use strconv.UnquoteChar so values written with strconv.Quote (\n, \xHH, \u…)
	// round-trip cleanly after set.
	var b strings.Builder
	rest := s[1:]
	for len(rest) > 0 {
		if rest[0] == '"' {
			return b.String(), len(s) - len(rest) + 1
		}
		r, _, tail, err := strconv.UnquoteChar(rest, '"')
		if err != nil {
			b.WriteString(rest)
			return b.String(), len(s)
		}
		b.WriteRune(r)
		rest = tail
	}
	return b.String(), len(s)
}

func parseSingleQuoted(s string) (value string, end int) {
	i := 1
	for i < len(s) {
		if s[i] == '\'' {
			return s[1:i], i + 1
		}
		i++
	}
	return s[1:], len(s)
}
