package yaml

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"naokiagents/service/core/domain/naokifile"
)

func sampleNaokifile() naokifile.Naokifile {
	return naokifile.Naokifile{
		Compiler: "1.0",
		Tag:      "autogen-v1",
		Image: naokifile.Image{
			Name:    "my/repo",
			Base:    "node:20-alpine",
			Workdir: "/app",
			Ports:   []string{"8080:8080", "10001:3000"},
			Build: naokifile.Script{
				{Kind: naokifile.ActionRun, Run: "apk add --no-cache git"},
				{Kind: naokifile.ActionRun, Run: "echo hello\necho world"},
			},
			Verify: naokifile.Script{{Kind: naokifile.ActionRun, Run: "node --version"}},
		},
		Workflows: naokifile.Workflows{Scripts: map[string]naokifile.Script{
			naokifile.SetupScriptName: {{Kind: naokifile.ActionRun, Run: "npm install"}},
			naokifile.RunScriptName:   {{Kind: naokifile.ActionRun, Run: "npm start"}},
		}},
	}
}

func TestMarshal_ImagePortsRoundTrip(t *testing.T) {
	in := sampleNaokifile()
	bytes, err := Parser{}.Marshal(in)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	s := string(bytes)
	for _, want := range []string{`PORTS:`, `"8080:8080"`, `"10001:3000"`} {
		if !strings.Contains(s, want) {
			t.Errorf("marshal missing %q\n--- output ---\n%s", want, s)
		}
	}
	parsed, err := Parser{}.Parse(context.Background(), bytes)
	if err != nil {
		t.Fatalf("Parse: %v\n--- bytes ---\n%s", err, bytes)
	}
	if !reflect.DeepEqual(in.Image.Ports, parsed.Naokifile.Image.Ports) {
		t.Errorf("PORTS lost on round-trip\nin:  %#v\nout: %#v", in.Image.Ports, parsed.Naokifile.Image.Ports)
	}
	// Normalize path (Parse → NormalizedBytes) must also retain PORTS.
	again, err := Parser{}.Parse(context.Background(), parsed.NormalizedBytes)
	if err != nil {
		t.Fatalf("Parse(normalized): %v", err)
	}
	if !reflect.DeepEqual(in.Image.Ports, again.Naokifile.Image.Ports) {
		t.Errorf("PORTS lost after normalize\nin:  %#v\nout: %#v", in.Image.Ports, again.Naokifile.Image.Ports)
	}
}

func TestMarshal_AllSingleLineScalarsDoubleQuoted(t *testing.T) {
	out, err := Parser{}.Marshal(sampleNaokifile())
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	s := string(out)
	for _, want := range []string{
		`COMPILER: "1.0"`,
		`TAG: "autogen-v1"`,
		`NAME: "my/repo"`,
		`BASE: "node:20-alpine"`,
		`WORKDIR: "/app"`,
		`RUN: "apk add --no-cache git"`,
		`RUN: "node --version"`,
		`RUN: "npm install"`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("output missing %q\n--- output ---\n%s", want, s)
		}
	}
}

func TestMarshal_MultiLineRunUsesLiteralBlock(t *testing.T) {
	out, err := Parser{}.Marshal(sampleNaokifile())
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	s := string(out)
	// The two-line RUN should NOT be flattened into a quoted scalar.
	if strings.Contains(s, `"echo hello\necho world"`) {
		t.Errorf("multi-line RUN was double-quoted; expected literal block:\n%s", s)
	}
	if !strings.Contains(s, "RUN: |") && !strings.Contains(s, "RUN: |-") {
		t.Errorf("expected literal block style for multi-line RUN:\n%s", s)
	}
}

func TestMarshal_RoundTripsThroughParser(t *testing.T) {
	in := sampleNaokifile()
	bytes, err := Parser{}.Marshal(in)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	parsed, err := Parser{}.Parse(context.Background(), bytes)
	if err != nil {
		t.Fatalf("Parse(canonical): %v\n--- bytes ---\n%s", err, bytes)
	}
	if !reflect.DeepEqual(in, parsed.Naokifile) {
		t.Errorf("round-trip mismatch\nin:  %+v\nout: %+v", in, parsed.Naokifile)
	}
}

func TestMarshal_Idempotent(t *testing.T) {
	in := sampleNaokifile()
	first, err := Parser{}.Marshal(in)
	if err != nil {
		t.Fatalf("first Marshal: %v", err)
	}
	parsed, err := Parser{}.Parse(context.Background(), first)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	second, err := Parser{}.Marshal(parsed.Naokifile)
	if err != nil {
		t.Fatalf("second Marshal: %v", err)
	}
	if string(first) != string(second) {
		t.Errorf("Marshal not idempotent\nfirst:\n%s\nsecond:\n%s", first, second)
	}
}
