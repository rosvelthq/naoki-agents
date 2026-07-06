package main

import (
	"fmt"
	"os"
	"strings"
)

type configFormat string

const (
	formatDOTENV   configFormat = "DOTENV"
	formatSHEXPORT configFormat = "SHEXPORT"
	formatYAML     configFormat = "YAML"
)

var formatDirectivePrefix = "format:"

// parseConfigFile reads a presentation config file and returns flat env key/value pairs.
// Missing file yields an empty map. Without a FORMAT directive, DOTENV is assumed.
func parseConfigFile(path string) (map[string]string, error) {
	data, err := readFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 {
		return map[string]string{}, nil
	}
	format, body, err := splitFormatHeader(string(data))
	if err != nil {
		return nil, err
	}
	switch format {
	case formatYAML:
		m, err := parseYAMLBody(body)
		if err != nil {
			return nil, err
		}
		return migrateEnvMap(m), nil
	case formatDOTENV, formatSHEXPORT:
		return migrateEnvMap(parseEnvLines(body)), nil
	default:
		return nil, fmt.Errorf("%s: unknown FORMAT %q", path, format)
	}
}

func readFile(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return data, nil
}

func splitFormatHeader(raw string) (configFormat, string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return formatDOTENV, "", nil
	}
	firstLine, rest, ok := strings.Cut(trimmed, "\n")
	if !ok {
		firstLine = trimmed
		rest = ""
	}
	firstLine = strings.TrimSpace(firstLine)
	if !strings.HasPrefix(firstLine, "#") {
		return formatDOTENV, raw, nil
	}
	format, found, err := parseFormatDirective(firstLine)
	if err != nil {
		return "", "", err
	}
	if !found {
		return formatDOTENV, raw, nil
	}
	return format, rest, nil
}

func parseFormatDirective(commentLine string) (configFormat, bool, error) {
	line := strings.TrimSpace(commentLine)
	if !strings.HasPrefix(line, "#") {
		return "", false, nil
	}
	line = strings.TrimSpace(strings.TrimPrefix(line, "#"))
	if !strings.HasPrefix(strings.ToLower(line), formatDirectivePrefix) {
		return "", false, nil
	}
	rest := strings.TrimSpace(line[len(formatDirectivePrefix):])
	if rest == "" {
		return "", false, fmt.Errorf("FORMAT directive is empty")
	}
	name := strings.ToUpper(strings.TrimSpace(rest))
	switch configFormat(name) {
	case formatDOTENV, formatSHEXPORT, formatYAML:
		return configFormat(name), true, nil
	default:
		return "", false, fmt.Errorf("FORMAT must be YAML, DOTENV, or SHEXPORT (got %q)", rest)
	}
}
