package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// applyUpdates writes updates into path, preserving format, comments, and
// untouched keys. Values are stored as strings (origin style); multiline uses
// double-quoted escapes for DOTENV/SHEXPORT and literal block/scalars for YAML.
func applyUpdates(path string, updates map[string]string) error {
	if len(updates) == 0 {
		return nil
	}
	norm := make(map[string]string, len(updates))
	for k, v := range updates {
		nk := normalizeLookupKey(k)
		if nk == "" {
			return fmt.Errorf("empty key in updates")
		}
		norm[nk] = v
	}

	data, err := readFile(path)
	if err != nil {
		return err
	}
	raw := string(data)
	if len(data) == 0 {
		// New file: DOTENV without header (retrocompat).
		body := renderEnvAssignments("", norm, false)
		return writeFileAtomic(path, []byte(body))
	}

	format, body, err := splitFormatHeader(raw)
	if err != nil {
		return err
	}
	hadHeader := firstLineIsFormatDirective(raw)

	var outBody string
	switch format {
	case formatYAML:
		outBody, err = applyYAMLUpdates(body, norm)
	case formatSHEXPORT:
		outBody, err = applyEnvUpdates(body, norm, true)
	case formatDOTENV:
		outBody, err = applyEnvUpdates(body, norm, false)
	default:
		return fmt.Errorf("unknown FORMAT %q", format)
	}
	if err != nil {
		return err
	}

	var buf bytes.Buffer
	if hadHeader {
		fmt.Fprintf(&buf, "# FORMAT: %s\n", format)
	} else if format == formatYAML || format == formatSHEXPORT {
		// Body was parsed as this format without a directive (shouldn't happen for
		// YAML/SHEXPORT via splitFormatHeader defaults); keep explicit header.
		fmt.Fprintf(&buf, "# FORMAT: %s\n", format)
	}
	buf.WriteString(outBody)
	if outBody != "" && !strings.HasSuffix(outBody, "\n") {
		buf.WriteByte('\n')
	}
	return writeFileAtomic(path, buf.Bytes())
}

func firstLineIsFormatDirective(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	first, _, _ := strings.Cut(trimmed, "\n")
	_, found, err := parseFormatDirective(strings.TrimSpace(first))
	return err == nil && found
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".dotenv-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func applyEnvUpdates(body string, updates map[string]string, forceExport bool) (string, error) {
	pending := make(map[string]string, len(updates))
	for k, v := range updates {
		pending[k] = v
	}

	lines := splitLinesPreserve(body)
	out := make([]string, 0, len(lines)+len(updates))
	for _, line := range lines {
		key, exportPref, trail, ok := parseEnvAssignmentLine(line)
		if !ok {
			out = append(out, line)
			continue
		}
		nk := normalizeLookupKey(key)
		if newVal, hit := pending[nk]; hit {
			useExport := forceExport || exportPref
			out = append(out, formatEnvAssignment(nk, newVal, useExport, trail))
			delete(pending, nk)
			continue
		}
		out = append(out, line)
	}

	if len(pending) > 0 {
		if len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" {
			out = append(out, "")
		}
		keys := sortedKeys(pending)
		for _, k := range keys {
			out = append(out, formatEnvAssignment(k, pending[k], forceExport, ""))
		}
	}
	return joinLinesPreserve(out), nil
}

func renderEnvAssignments(body string, updates map[string]string, forceExport bool) string {
	out, _ := applyEnvUpdates(body, updates, forceExport)
	return out
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func splitLinesPreserve(s string) []string {
	if s == "" {
		return nil
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	parts := strings.Split(s, "\n")
	// Drop synthetic empty last element only when file ended with newline —
	// join will restore trailing newline via joinLinesPreserve.
	if len(parts) > 0 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return parts
}

func joinLinesPreserve(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

// parseEnvAssignmentLine extracts KEY from a single physical line assignment.
// Multiline quoted values that span lines are not supported for in-place edit;
// set rewrites such keys as a single escaped double-quoted line.
func parseEnvAssignmentLine(line string) (key string, exportPref bool, trailingComment string, ok bool) {
	trim := strings.TrimSpace(line)
	if trim == "" || strings.HasPrefix(trim, "#") {
		return "", false, "", false
	}
	work := trim
	if strings.HasPrefix(work, "export ") {
		exportPref = true
		work = strings.TrimSpace(strings.TrimPrefix(work, "export "))
	}
	k, vpart, cutOK := strings.Cut(work, "=")
	if !cutOK {
		return "", false, "", false
	}
	k = strings.TrimSpace(k)
	if k == "" || strings.ContainsAny(k, " \t") {
		return "", false, "", false
	}
	trailingComment = extractTrailingComment(vpart)
	return k, exportPref, trailingComment, true
}

func extractTrailingComment(vpart string) string {
	s := strings.TrimSpace(vpart)
	if s == "" {
		return ""
	}
	switch s[0] {
	case '"':
		_, end := parseDoubleQuoted(s)
		rest := strings.TrimSpace(s[end:])
		if strings.HasPrefix(rest, "#") {
			return rest
		}
		return ""
	case '\'':
		_, end := parseSingleQuoted(s)
		rest := strings.TrimSpace(s[end:])
		if strings.HasPrefix(rest, "#") {
			return rest
		}
		return ""
	default:
		if i := strings.Index(s, " #"); i >= 0 {
			return strings.TrimSpace(s[i:])
		}
		return ""
	}
}

func formatEnvAssignment(key, value string, exportPref bool, trailingComment string) string {
	rendered := renderEnvValue(value)
	var b strings.Builder
	if exportPref {
		b.WriteString("export ")
	}
	b.WriteString(key)
	b.WriteByte('=')
	b.WriteString(rendered)
	if trailingComment != "" {
		if !strings.HasPrefix(trailingComment, "#") {
			trailingComment = "# " + trailingComment
		}
		b.WriteByte(' ')
		b.WriteString(trailingComment)
	}
	return b.String()
}

func renderEnvValue(value string) string {
	if value == "" {
		return `""`
	}
	needsQuote := false
	if strings.ContainsAny(value, " \t\n\r\"'#\\") {
		needsQuote = true
	}
	for _, r := range value {
		if !unicode.IsPrint(r) && r != '\n' && r != '\t' {
			needsQuote = true
			break
		}
	}
	if !needsQuote {
		return value
	}
	return strconv.Quote(value)
}
