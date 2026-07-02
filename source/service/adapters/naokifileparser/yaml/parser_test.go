package yaml

import (
	"context"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"naokiagents/service/core/domain/naokifile"
)

var update = flag.Bool("update", false, "rewrite golden testdata fixtures")

// fixtures with paired .normalized.yaml goldens.
var goldenFixtures = []string{"minimal", "full", "lowercase", "with_comments"}

func TestYAMLParser_GoldenNormalized(t *testing.T) {
	p := New()
	for _, name := range goldenFixtures {
		t.Run(name, func(t *testing.T) {
			input := readFile(t, name+".naokifile")
			res, err := p.Parse(context.Background(), input)
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}
			goldenPath := filepath.Join("testdata", name+".normalized.yaml")
			if *update {
				if err := os.WriteFile(goldenPath, res.NormalizedBytes, 0o644); err != nil {
					t.Fatalf("write golden: %v", err)
				}
				return
			}
			want := readFile(t, name+".normalized.yaml")
			if string(res.NormalizedBytes) != string(want) {
				t.Fatalf("normalized bytes differ from %s\n--- got ---\n%s\n--- want ---\n%s",
					goldenPath, res.NormalizedBytes, want)
			}
		})
	}
}

func TestYAMLParser_Idempotent(t *testing.T) {
	p := New()
	for _, name := range goldenFixtures {
		t.Run(name, func(t *testing.T) {
			input := readFile(t, name+".naokifile")
			first, err := p.Parse(context.Background(), input)
			if err != nil {
				t.Fatalf("first parse: %v", err)
			}
			second, err := p.Parse(context.Background(), first.NormalizedBytes)
			if err != nil {
				t.Fatalf("re-parse: %v", err)
			}
			if string(second.NormalizedBytes) != string(first.NormalizedBytes) {
				t.Fatalf("not idempotent\n--- first ---\n%s\n--- second ---\n%s",
					first.NormalizedBytes, second.NormalizedBytes)
			}
		})
	}
}

func TestYAMLParser_LowercaseEqualsUppercase(t *testing.T) {
	p := New()
	upper, err := p.Parse(context.Background(), readFile(t, "full.naokifile"))
	if err != nil {
		t.Fatalf("upper parse: %v", err)
	}
	lower, err := p.Parse(context.Background(), readFile(t, "lowercase.naokifile"))
	if err != nil {
		t.Fatalf("lower parse: %v", err)
	}
	if string(upper.NormalizedBytes) != string(lower.NormalizedBytes) {
		t.Fatalf("uppercase and lowercase fixtures normalized to different bytes\n--- upper ---\n%s\n--- lower ---\n%s",
			upper.NormalizedBytes, lower.NormalizedBytes)
	}
}

func TestYAMLParser_CommentsDoNotAffectNormalization(t *testing.T) {
	p := New()
	clean, err := p.Parse(context.Background(), readFile(t, "full.naokifile"))
	if err != nil {
		t.Fatalf("clean parse: %v", err)
	}
	commented, err := p.Parse(context.Background(), readFile(t, "with_comments.naokifile"))
	if err != nil {
		t.Fatalf("commented parse: %v", err)
	}
	if string(clean.NormalizedBytes) != string(commented.NormalizedBytes) {
		t.Fatalf("comments leaked into normalized output")
	}
}

func TestYAMLParser_Errors(t *testing.T) {
	const cp = "COMPILER: \"1.0\"\n"
	cases := []struct {
		name    string
		input   string
		wantSub string
	}{
		{
			name:    "unknown top-level key",
			input:   cp + "IMAGE:\n  NAME: x\n  BASE: y\n  BUILD:\n    - RUN: echo\nWHATEVER: 1\n",
			wantSub: "unknown top-level key",
		},
		{
			name:    "malformed yaml",
			input:   cp + "IMAGE: [unterminated\n",
			wantSub: "yaml",
		},
		{
			name:    "cmd not a list",
			input:   cp + "IMAGE:\n  NAME: x\n  BASE: y\n  CMD: sh\n  BUILD:\n    - RUN: echo\n",
			wantSub: "IMAGE.CMD must be a list",
		},
		{
			name:    "cmd entry not a string",
			input:   cp + "IMAGE:\n  NAME: x\n  BASE: y\n  CMD:\n    - [nested]\n  BUILD:\n    - RUN: echo\n",
			wantSub: "IMAGE.CMD entries must be strings",
		},
		{
			name:    "unknown IMAGE key",
			input:   cp + "IMAGE:\n  NAME: x\n  BASE: y\n  WAT: hi\n  BUILD:\n    - RUN: echo\n",
			wantSub: "unknown IMAGE key",
		},
		{
			name:    "duplicate top-level",
			input:   cp + "IMAGE:\n  NAME: x\n  BASE: y\n  BUILD:\n    - RUN: echo\nimage:\n  NAME: y\n",
			wantSub: "duplicate",
		},
		{
			name:    "missing COMPILER",
			input:   "IMAGE:\n  NAME: x\n  BASE: y\n  BUILD:\n    - RUN: echo\n",
			wantSub: "COMPILER is required",
		},
		{
			name:    "unsupported COMPILER",
			input:   "COMPILER: \"99.0\"\nIMAGE:\n  NAME: x\n  BASE: y\n  BUILD:\n    - RUN: echo\n",
			wantSub: "unsupported COMPILER",
		},
		{
			name:    "unknown WORKFLOWS key",
			input:   cp + "IMAGE:\n  NAME: x\n  BASE: y\n  BUILD:\n    - RUN: echo\nWORKFLOWS:\n  WAT: 1\n",
			wantSub: "unknown WORKFLOWS key",
		},
		{
			name:    "unknown WORKFLOWS.RUNTIME key",
			input:   cp + "IMAGE:\n  NAME: x\n  BASE: y\n  BUILD:\n    - RUN: echo\nWORKFLOWS:\n  RUNTIME:\n    NETWORK: open\n",
			wantSub: "WORKFLOWS.RUNTIME was renamed to WORKFLOWS.ENVIRONMENT in v2",
		},
		{
			name:    "BUILD with old STEPS wrapper",
			input:   cp + "IMAGE:\n  NAME: x\n  BASE: y\n  BUILD:\n    STEPS:\n      - RUN: echo\n",
			wantSub: "IMAGE.BUILD must be a list of actions",
		},
	}
	p := New()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := p.Parse(context.Background(), []byte(tc.input))
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantSub)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("error %q does not contain %q", err.Error(), tc.wantSub)
			}
		})
	}
}

// TestParseAndFingerprint_GoldenAcrossSourceVariants is the integration
// guard that domain.Fingerprint and the YAML parser stay aligned: the same
// content expressed as upper / lowercase / commented YAML must produce
// byte-identical fingerprints. The expected digests live in the domain
// testdata next to Fingerprint.
func TestParseAndFingerprint_GoldenAcrossSourceVariants(t *testing.T) {
	p := New()
	cases := []struct {
		fixture       string
		fingerprintAt string // path relative to domain testdata
	}{
		{"full.naokifile", "full.fingerprint"},
		{"minimal.naokifile", "minimal.fingerprint"},
		{"lowercase.naokifile", "full.fingerprint"},
		{"with_comments.naokifile", "full.fingerprint"},
	}
	for _, tc := range cases {
		t.Run(tc.fixture, func(t *testing.T) {
			res, err := p.Parse(context.Background(), readFile(t, tc.fixture))
			if err != nil {
				t.Fatalf("parse: %v", err)
			}
			got := naokifile.Fingerprint(res.Naokifile)
			golden := readDomainFingerprint(t, tc.fingerprintAt)
			if got != golden {
				t.Fatalf("fingerprint mismatch for %s\n  got:  %s\n  want: %s", tc.fixture, got, golden)
			}
		})
	}
}

func readFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return b
}

func readDomainFingerprint(t *testing.T, name string) string {
	t.Helper()
	// The domain fingerprint goldens live under core/domain/naokifile/testdata
	// to keep them adjacent to Fingerprint itself. This adapter test reads
	// them via a relative path so the goldens stay single-source.
	path := filepath.Join("..", "..", "..", "core", "domain", "naokifile", "testdata", name)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read domain golden %s: %v", name, err)
	}
	return strings.TrimRight(string(b), "\n")
}
