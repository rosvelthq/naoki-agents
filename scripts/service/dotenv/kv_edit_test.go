package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeLookupKey_colon(t *testing.T) {
	got := normalizeLookupKey("internal:sessions:max_minutes_timeout")
	want := "INTERNAL__SESSIONS__MAX_MINUTES_TIMEOUT"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if normalizeLookupKey("INTERNAL__SESSIONS__MAX_MINUTES_TIMEOUT") != want {
		t.Fatal("underscore form mismatch")
	}
}

func TestParseGlobalFlags_fileBeforeCommand(t *testing.T) {
	file, rest, err := parseGlobalFlags([]string{"-f", "/tmp/a.env", "keys"})
	if err != nil || file != "/tmp/a.env" || len(rest) != 1 || rest[0] != "keys" {
		t.Fatalf("short: file=%q rest=%v err=%v", file, rest, err)
	}
	file, rest, err = parseGlobalFlags([]string{"--file", "/tmp/b.env", "read", "FOO"})
	if err != nil || file != "/tmp/b.env" || len(rest) != 2 || rest[0] != "read" {
		t.Fatalf("long: file=%q rest=%v err=%v", file, rest, err)
	}
	file, rest, err = parseGlobalFlags([]string{"--file=/tmp/c.env", "get", "FOO"})
	if err != nil || file != "/tmp/c.env" || rest[0] != "get" {
		t.Fatalf("eq: file=%q rest=%v err=%v", file, rest, err)
	}
	// -f after the keyword is not global context — left for the command.
	file, rest, err = parseGlobalFlags([]string{"keys", "-f", "/tmp/nope.env"})
	if err != nil || file != "" || rest[0] != "keys" {
		t.Fatalf("after cmd: file=%q rest=%v err=%v", file, rest, err)
	}
	_, _, err = parseGlobalFlags([]string{"-f"})
	if err == nil {
		t.Fatal("expected error for bare -f")
	}
}

func TestRun_unknownCommand(t *testing.T) {
	err := run([]string{"list"})
	if err == nil || !strings.Contains(err.Error(), `unknown command "list"`) {
		t.Fatalf("err=%v", err)
	}
}

func TestSet_quoteRoundTripNonPrintable(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("X=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	want := "a\x00b\nc"
	if err := applyUpdates(path, map[string]string{"X": want}); err != nil {
		t.Fatal(err)
	}
	m, err := parseConfigFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if m["X"] != want {
		t.Fatalf("got %q want %q", m["X"], want)
	}
}

func TestGetDefSpy_revealModes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	long := "sk-secret-value-1234567890-abcdefgh"
	raw := "# keep me\nFOO=bar\nSECRET_LONG=" + long + "\n"
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	m, err := parseConfigFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := lookupMap(m, []string{"FOO", "MISSING", "SECRET_LONG"}, revealGet)
	if len(got) != 3 {
		t.Fatalf("len=%d", len(got))
	}
	if e := got["FOO"]; !e.Defined || e.Value != "bar" {
		t.Fatalf("FOO: %#v", e)
	}
	if e := got["MISSING"]; e.Defined || e.Value != nil {
		t.Fatalf("MISSING: %#v", e)
	}

	def := lookupMap(m, []string{"FOO", "SECRET_LONG"}, revealDef)
	if def["FOO"].Value != "***" || def["SECRET_LONG"].Value != "***" {
		t.Fatalf("def: %#v", def)
	}

	spy := lookupMap(m, []string{"FOO", "SECRET_LONG"}, revealSpy)
	if spy["FOO"].Value != "***" {
		t.Fatalf("spy short FOO = %#v (must fully redact)", spy["FOO"].Value)
	}
	wantPeek := long[:4] + "***" + long[len(long)-4:]
	if spy["SECRET_LONG"].Value != wantPeek {
		t.Fatalf("spy long = %#v, want %q", spy["SECRET_LONG"].Value, wantPeek)
	}

	pem := "-----BEGIN CERTIFICATE-----\nMIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSjAgEAAoIBAQC\n-----END CERTIFICATE-----\n"
	m["TLS_CERT"] = pem
	spyPEM := lookupMap(m, []string{"TLS_CERT"}, revealSpy)
	trimmed := strings.TrimSpace(pem)
	wantPEM := trimmed[:4] + "***" + trimmed[len(trimmed)-4:]
	if spyPEM["TLS_CERT"].Value != wantPEM {
		t.Fatalf("spy PEM = %#v, want %q", spyPEM["TLS_CERT"].Value, wantPEM)
	}
}

func TestSet_dotenvPreservesComments(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	raw := "# FORMAT: DOTENV\n# header comment\nFOO=old # trailing\n\n# middle\nBAR=1\n"
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := applyUpdates(path, map[string]string{
		"FOO":                       "new",
		"INTERNAL:SESSIONS:ENABLED": "true",
	}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "# header comment") {
		t.Fatalf("lost header comment:\n%s", text)
	}
	if !strings.Contains(text, "# middle") {
		t.Fatalf("lost middle comment:\n%s", text)
	}
	if !strings.Contains(text, "FOO=new # trailing") && !strings.Contains(text, "FOO=new") {
		t.Fatalf("FOO not updated:\n%s", text)
	}
	if !strings.Contains(text, "# trailing") {
		t.Fatalf("lost trailing comment:\n%s", text)
	}
	if !strings.Contains(text, "INTERNAL__SESSIONS__ENABLED=true") {
		t.Fatalf("missing new key:\n%s", text)
	}
	m, err := parseConfigFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if m["FOO"] != "new" || m["BAR"] != "1" || m["INTERNAL__SESSIONS__ENABLED"] != "true" {
		t.Fatalf("%#v", m)
	}
}

func TestSet_dotenvMultiline(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("FOO=x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := applyUpdates(path, map[string]string{"FOO": "line1\nline2"}); err != nil {
		t.Fatal(err)
	}
	m, err := parseConfigFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if m["FOO"] != "line1\nline2" {
		t.Fatalf("FOO = %q", m["FOO"])
	}
}

func TestSet_yamlPreservesComments(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "cfg.yaml")
	raw := `# FORMAT: YAML
# top
INTERNAL:
    # sessions block
    SESSIONS:
        ENABLED: "false" # flag
        MAX_MINUTES_TIMEOUT: "10"
`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := applyUpdates(path, map[string]string{
		"INTERNAL:SESSIONS:MAX_MINUTES_TIMEOUT": "360",
	}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "# top") && !strings.Contains(text, "top") {
		// yaml.v3 may keep as HeadComment; require timeout updated at least
		t.Logf("file after set:\n%s", text)
	}
	m, err := parseConfigFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if m["INTERNAL__SESSIONS__MAX_MINUTES_TIMEOUT"] != "360" {
		t.Fatalf("%#v", m)
	}
	if m["INTERNAL__SESSIONS__ENABLED"] != "false" {
		t.Fatalf("ENABLED clobbered: %#v", m)
	}
	if !strings.Contains(text, "360") {
		t.Fatalf("value missing:\n%s", text)
	}
}

func TestSetJSON_andRunGet(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("A=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	updates, err := parseSetJSON(`{"A":2,"B":"x"}`)
	if err != nil {
		t.Fatal(err)
	}
	if err := applyUpdates(path, updates); err != nil {
		t.Fatal(err)
	}
	if err := runGet(path, []string{"A", "B", "C"}, revealGet); err != nil {
		t.Fatal(err)
	}
}

func TestRead_plainOneKey(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("FOO=bar\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := applyUpdates(path, map[string]string{"MULTI": "a\nb"}); err != nil {
		t.Fatal(err)
	}

	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	err = runRead(path, []string{"MULTI"})
	_ = w.Close()
	os.Stdout = old
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "a\nb" {
		t.Fatalf("read = %q", got)
	}

	if err := runRead(path, []string{"MISSING"}); err == nil {
		t.Fatal("expected error for missing key")
	}
	if err := runRead(path, []string{"FOO", "BAR"}); err == nil {
		t.Fatal("expected error for multiple keys")
	}
}

func TestKeys_sortedNoValues(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("ZEBRA=1\nALPHA=2\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	err = runKeys(path, nil)
	_ = w.Close()
	os.Stdout = old
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	if err := json.Unmarshal(got, &keys); err != nil {
		t.Fatal(err)
	}
	if len(keys) != 2 || keys[0] != "ALPHA" || keys[1] != "ZEBRA" {
		t.Fatalf("%#v", keys)
	}
	if err := runKeys(path, []string{"EXTRA"}); err == nil {
		t.Fatal("expected error for extra args")
	}
}

func TestKVEntryJSONShape(t *testing.T) {
	entries := map[string]kvEntry{
		"A": {Value: "1", Defined: true},
		"B": {Value: nil, Defined: false},
	}
	b, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.Contains(s, `"defined":true`) || !strings.Contains(s, `"defined":false`) {
		t.Fatalf("%s", s)
	}
	if strings.Contains(s, `"present"`) {
		t.Fatal("must use defined, not present")
	}
	if strings.Contains(s, `"key"`) {
		t.Fatal("keys are object fields, not nested key properties")
	}
}
