package helpers

import (
	"testing"

	"naokiagents/service/core/domain/naokifile"
)

func TestNormalizeDraft_TAGAndName(t *testing.T) {
	nf := NormalizeDraft(naokifile.Naokifile{
		Tag: "nsb-bookmark-manager:latest",
		Image: naokifile.Image{
			Name:  "naoki-private-repos/nsb-bookmark-manager",
			Base:  "alpine:3.20",
			Build: naokifile.Script{{Kind: naokifile.ActionRun, Run: "apk add git"}},
		},
	}, "nsb-bookmark-manager")

	if nf.Tag != "nsb-bookmark-manager" {
		t.Fatalf("Tag=%q want slug", nf.Tag)
	}
	if nf.Image.Name != "nsb-bookmark-manager" {
		t.Fatalf("Name=%q want slug", nf.Image.Name)
	}
	if nf.Compiler != "1.0" {
		t.Fatalf("Compiler=%q", nf.Compiler)
	}
	if _, ok := nf.Workflows.Scripts[naokifile.SetupScriptName]; !ok {
		t.Fatal("missing SETUP script")
	}
}

func TestNormalizeDraft_passesValidate(t *testing.T) {
	nf := NormalizeDraft(naokifile.Naokifile{
		Tag: "x",
		Image: naokifile.Image{
			Name:    "y",
			Base:    "alpine:3.20",
			Workdir: "/app",
			Build:   naokifile.Script{{Kind: naokifile.ActionRun, Run: "apk add --no-cache git"}},
			Verify:  naokifile.Script{{Kind: naokifile.ActionRun, Run: "which git"}},
		},
	}, "myrepo")
	if err := naokifile.Validate(nf); err != nil {
		t.Fatalf("validate: %v", err)
	}
}
