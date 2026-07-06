// Command service-dotenv reads the presentation service config file (.env or YAML)
// and prints flat env vars for the shell or as JSON.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

func main() {
	jsonMode, yamlMode, flagArgs := peelOutput(os.Args[1:])
	fs := flag.NewFlagSet("service-dotenv", flag.ExitOnError)
	dotenvFile := fs.String("file", "", "path to .env (default: presentation service .env under git top-level)")
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: service-dotenv [-file path] [json|yaml]")
		fmt.Fprintln(os.Stderr, "  default: print export KEY=value lines (dotenv contents only; eval in your shell)")
		fmt.Fprintln(os.Stderr, "  Supported file formats (first line): # FORMAT: DOTENV|SHEXPORT|YAML")
		fmt.Fprintln(os.Stderr, "  json:    print JSON object of those keys only")
		fmt.Fprintln(os.Stderr, "  yaml:    print nested YAML (PRESENTATION / INTERNAL / EXTERNALS)")
		fs.PrintDefaults()
	}
	if err := fs.Parse(flagArgs); err != nil {
		os.Exit(2)
	}
	if fs.NArg() != 0 {
		fs.Usage()
		os.Exit(2)
	}

	root, err := gitTopLevel()
	if err != nil {
		fmt.Fprintf(os.Stderr, "service-dotenv: %v\n", err)
		os.Exit(1)
	}
	path := *dotenvFile
	if path == "" {
		path = presentationDotenvPath(root)
	}
	path = filepath.Clean(path)
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}

	m, err := parseConfigFile(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "service-dotenv: %v\n", err)
		os.Exit(1)
	}

	if jsonMode {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(m); err != nil {
			fmt.Fprintf(os.Stderr, "service-dotenv: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if yamlMode {
		body, err := flatEnvToYAML(m)
		if err != nil {
			fmt.Fprintf(os.Stderr, "service-dotenv: %v\n", err)
			os.Exit(1)
		}
		fmt.Print(body)
		return
	}

	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Printf("export %s=%s\n", k, strconv.Quote(m[k]))
	}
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

func peelJSON(args []string) (jsonMode bool, rest []string) {
	jsonMode, _, rest = peelOutput(args)
	return jsonMode, rest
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
	var b strings.Builder
	i := 1
	for i < len(s) {
		switch s[i] {
		case '\\':
			if i+1 >= len(s) {
				i++
				continue
			}
			switch s[i+1] {
			case '"', '\\':
				b.WriteByte(s[i+1])
				i += 2
			default:
				b.WriteByte(s[i])
				i++
			}
		case '"':
			return b.String(), i + 1
		default:
			b.WriteByte(s[i])
			i++
		}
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
