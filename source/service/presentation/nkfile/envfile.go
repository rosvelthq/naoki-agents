package main

import (
	"bufio"
	"fmt"
	"os"
	"strings"
)

// loadDotEnvFile parses a simple KEY=VALUE env file (no export, # comments, blank lines).
func loadDotEnvFile(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("%s:%d: expected KEY=VALUE", path, lineNo)
		}
		k = strings.TrimSpace(k)
		v = strings.TrimSpace(v)
		if len(v) >= 2 {
			if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
				v = v[1 : len(v)-1]
			}
		}
		if k == "" {
			return nil, fmt.Errorf("%s:%d: empty key", path, lineNo)
		}
		out[k] = v
	}
	return out, sc.Err()
}

func parseEnvAssignment(raw string) (key, val string, err error) {
	raw = strings.TrimSpace(raw)
	k, v, ok := strings.Cut(raw, "=")
	if !ok || strings.TrimSpace(k) == "" {
		return "", "", fmt.Errorf("invalid --env %q (want KEY=VALUE)", raw)
	}
	return strings.TrimSpace(k), strings.TrimSpace(v), nil
}

func mergeEnvMaps(dst map[string]string, srcs ...map[string]string) map[string]string {
	if dst == nil {
		dst = map[string]string{}
	}
	for _, src := range srcs {
		for k, v := range src {
			dst[k] = v
		}
	}
	return dst
}

func loadEnvSources(files, assignments []string) (map[string]string, error) {
	out := map[string]string{}
	for _, f := range files {
		m, err := loadDotEnvFile(f)
		if err != nil {
			return nil, err
		}
		mergeEnvMaps(out, m)
	}
	for _, a := range assignments {
		k, v, err := parseEnvAssignment(a)
		if err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, nil
}

// parseVariableFlags pulls the shared --dotenv / --envvar overlay flags out of
// args, returning the merged values and whatever it did not consume. Later
// sources win, and --envvar beats --dotenv.
func parseVariableFlags(args []string) (map[string]string, []string, error) {
	var files, assignments, rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--dotenv" && i+1 < len(args):
			files = append(files, args[i+1])
			i++
		case strings.HasPrefix(a, "--dotenv="):
			files = append(files, strings.TrimPrefix(a, "--dotenv="))
		case a == "--envvar" && i+1 < len(args):
			assignments = append(assignments, args[i+1])
			i++
		case strings.HasPrefix(a, "--envvar="):
			assignments = append(assignments, strings.TrimPrefix(a, "--envvar="))
		default:
			rest = append(rest, a)
		}
	}
	values, err := loadEnvSources(files, assignments)
	if err != nil {
		return nil, nil, err
	}
	return values, rest, nil
}
