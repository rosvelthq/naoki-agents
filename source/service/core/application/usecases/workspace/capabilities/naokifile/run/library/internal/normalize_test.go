package internal

import (
	"testing"

	wshelpers "naokiagents/service/core/application/usecases/workspace/library"
	"naokiagents/service/core/domain/naokifile"
)

func TestNormalizeDraft_TAGAndName(t *testing.T) {
	nf := NormalizeDraft(naokifile.Naokifile{
		Tag: "rosvelthq/nsb-bookmark-manager:latest",
		Image: naokifile.Image{
			Name:    "rosvelthq/nsb-bookmark-manager:latest",
			Base:    "alpine:3.20",
			Build:   naokifile.Script{{Kind: naokifile.ActionRun, Run: "apk add git"}},
			Workdir: "/app",
		},
	}, "nsb-bookmark-manager")

	if nf.Tag != "nsb-bookmark-manager" {
		t.Fatalf("tag=%q", nf.Tag)
	}
	if nf.Image.Name != "nsb-bookmark-manager" {
		t.Fatalf("name=%q", nf.Image.Name)
	}
	if nf.Compiler != "1.0" {
		t.Fatalf("compiler=%q", nf.Compiler)
	}
	if _, ok := nf.Workflows.Scripts[naokifile.SetupScriptName]; !ok {
		t.Fatal("missing SETUP")
	}
}

func TestSanitizeIdent(t *testing.T) {
	if got := wshelpers.SanitizeIdent("owner/repo:tag"); got != "repo" {
		t.Fatalf("got %q", got)
	}
}

func TestNormalizeDraft_passesValidate(t *testing.T) {
	nf := NormalizeDraft(naokifile.Naokifile{
		Tag: "rosvelthq/nsb-bookmark-manager:latest",
		Image: naokifile.Image{
			Name:    "rosvelthq/nsb-bookmark-manager",
			Base:    "php:8.3-cli-alpine",
			Build:   naokifile.Script{{Kind: naokifile.ActionRun, Run: "apk add --no-cache git"}},
			Workdir: "/app",
		},
	}, "nsb-bookmark-manager")
	if err := naokifile.Validate(nf); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}
