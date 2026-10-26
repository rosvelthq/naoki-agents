package evaluate

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/workspace/capabilities/images/build"
	"naokiagents/service/core/domain/naokifile"
)

func validParseResult() naokifile.ParseResult {
	return naokifile.ParseResult{
		Naokifile: naokifile.Naokifile{
			Compiler: "1.0",
			Tag:      "v1",
			Image: naokifile.Image{
				Name:    "naoki/x",
				Base:    "alpine:3.20",
				Workdir: "/app",
				Cmd:     []string{"sh"},
				Build:   naokifile.Script{{Kind: naokifile.ActionRun, Run: "apk add --no-cache bash"}},
				Verify:  naokifile.Script{{Kind: naokifile.ActionRun, Run: "bash --version"}},
			},
			Workflows: naokifile.Workflows{Scripts: map[string]naokifile.Script{
				naokifile.SetupScriptName: {{Kind: naokifile.ActionRun, Run: "echo ready"}},
				naokifile.RunScriptName:   {{Kind: naokifile.ActionRun, Run: "echo run"}},
			}},
		},
	}
}

func TestExecute_HappyPath_DBOrigin(t *testing.T) {
	r := &fakeResolver{resp: &interfaces.ResolvedFile{
		Content: []byte("draft"), Origin: naokifile.OriginDatabase,
	}}
	p := &fakeParser{result: validParseResult()}
	b := &fakeBuilder{resp: build.Response{
		Digest: "sha256:fresh", ImageRef: "localhost:5000/r@sha256:fresh", Fingerprint: "fp1",
	}}
	uc := NewUseCase(r, p, b, nil)

	resp, err := uc.Execute(context.Background(), Command{RepoID: "repo-1"})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if resp.Digest != "sha256:fresh" || resp.ImageRef != "localhost:5000/r@sha256:fresh" || resp.Fingerprint != "fp1" {
		t.Fatalf("unexpected response: %+v", resp)
	}
	if resp.Origin != naokifile.OriginDatabase {
		t.Fatalf("want Database origin, got %s", resp.Origin)
	}
	if resp.Cached {
		t.Fatalf("want Cached=false")
	}
}

func TestExecute_HappyPath_BlobOrigin(t *testing.T) {
	r := &fakeResolver{resp: &interfaces.ResolvedFile{
		Content: []byte("committed"), Origin: naokifile.OriginRepoBlob,
	}}
	p := &fakeParser{result: validParseResult()}
	b := &fakeBuilder{resp: build.Response{Digest: "sha256:fresh", Fingerprint: "fp1"}}
	uc := NewUseCase(r, p, b, nil)

	resp, err := uc.Execute(context.Background(), Command{RepoID: "repo-1"})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if resp.Origin != naokifile.OriginRepoBlob {
		t.Fatalf("want RepoBlob origin, got %s", resp.Origin)
	}
}

func TestExecute_NoNaokifileAnywhere(t *testing.T) {
	r := &fakeResolver{err: interfaces.ErrNaokifileNotFound}
	uc := NewUseCase(r, &fakeParser{}, &fakeBuilder{}, nil)

	_, err := uc.Execute(context.Background(), Command{RepoID: "repo-1"})
	if !errors.Is(err, interfaces.ErrNaokifileNotFound) {
		t.Fatalf("want ErrNotFound to propagate, got %v", err)
	}
}

func TestExecute_InvalidNaokifile(t *testing.T) {
	parseErr := errors.New("parse boom: unknown top-level KEY")
	r := &fakeResolver{resp: &interfaces.ResolvedFile{Content: []byte("garbage"), Origin: naokifile.OriginRepoBlob}}
	p := &fakeParser{err: parseErr}
	uc := NewUseCase(r, p, &fakeBuilder{}, nil)

	_, err := uc.Execute(context.Background(), Command{RepoID: "repo-1"})
	if !errors.Is(err, parseErr) {
		t.Fatalf("want parse error to propagate, got %v", err)
	}
	if !errors.Is(err, ErrParseNaokifile) {
		t.Fatalf("error should wrap ErrParseNaokifile: %v", err)
	}
}

func TestExecute_BuildCacheHit(t *testing.T) {
	r := &fakeResolver{resp: &interfaces.ResolvedFile{
		Content: []byte("anything"), Origin: naokifile.OriginRepoBlob,
	}}
	p := &fakeParser{result: validParseResult()}
	b := &fakeBuilder{resp: build.Response{
		Digest: "sha256:cached", Fingerprint: "fp1", Cached: true,
	}}
	uc := NewUseCase(r, p, b, nil)

	resp, err := uc.Execute(context.Background(), Command{RepoID: "repo-1"})
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if !resp.Cached {
		t.Fatalf("want Cached=true to propagate")
	}
	if resp.Digest != "sha256:cached" {
		t.Fatalf("want cached digest, got %q", resp.Digest)
	}
}

// fakes

type fakeResolver struct {
	resp *interfaces.ResolvedFile
	err  error
}

func (f *fakeResolver) Resolve(_ context.Context, _ string) (*interfaces.ResolvedFile, error) {
	return f.resp, f.err
}

type fakeParser struct {
	result naokifile.ParseResult
	err    error
}

func (f *fakeParser) Parse(_ context.Context, _ []byte) (naokifile.ParseResult, error) {
	return f.result, f.err
}

func (f *fakeParser) Marshal(naokifile.Naokifile) ([]byte, error) {
	return nil, nil
}

type fakeBuilder struct {
	resp build.Response
	err  error
}

func (f *fakeBuilder) Execute(_ context.Context, _ build.Command) (build.Response, error) {
	return f.resp, f.err
}
