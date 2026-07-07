package commit

import (
	"context"
	"errors"
	"testing"

	evaluate "naokiagents/service/core/application/usecases/workspace/capabilities/repository/evaluate"
	"naokiagents/service/core/application/usecases/workspace/capabilities/repository/finalize"
	persist "naokiagents/service/core/application/usecases/workspace/resources/drafts/persist"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

type fakeParser struct{}

func (fakeParser) Parse(context.Context, []byte) (naokifile.ParseResult, error) {
	return naokifile.ParseResult{Naokifile: naokifile.Naokifile{}}, nil
}
func (fakeParser) Marshal(naokifile.Naokifile) ([]byte, error) { return []byte("yaml"), nil }

type fakePersist struct {
	got []byte
}

func (f *fakePersist) Execute(_ context.Context, cmd persist.Command) (persist.Response, error) {
	f.got = cmd.CanonicalYAML
	return persist.Response{}, nil
}

type fakeEval struct {
	err error
}

func (f *fakeEval) Execute(context.Context, evaluate.Command) (evaluate.Response, error) {
	if f.err != nil {
		return evaluate.Response{}, f.err
	}
	return evaluate.Response{Digest: "sha256:x"}, nil
}

type fakeFin struct {
	err error
}

func (f *fakeFin) Execute(context.Context, finalize.Command) (finalize.Response, error) {
	if f.err != nil {
		return finalize.Response{}, f.err
	}
	return finalize.Response{Note: "digest sha256:x"}, nil
}

func TestExecute_EmptyVolatile(t *testing.T) {
	uc := NewUseCase(fakeParser{}, &fakePersist{}, &fakeEval{}, &fakeFin{})
	_, err := uc.Execute(context.Background(), Command{RepoID: "r-1", CanonicalYAML: nil})
	if err == nil {
		t.Fatal("want error")
	}
}

func TestExecute_HappyPath(t *testing.T) {
	p := &fakePersist{}
	uc := NewUseCase(fakeParser{}, p, &fakeEval{}, &fakeFin{})
	res, err := uc.Execute(context.Background(), Command{RepoID: "r-1", CanonicalYAML: []byte("x")})
	if err != nil || res.Note != "digest sha256:x" || string(p.got) != "yaml" {
		t.Fatalf("res=%+v err=%v got=%q", res, err, p.got)
	}
}

func TestExecute_PropagatesAwaitingConfiguration(t *testing.T) {
	uc := NewUseCase(fakeParser{}, &fakePersist{}, &fakeEval{}, &fakeFin{
		err: finalize.ErrAwaitingConfiguration,
	})
	_, err := uc.Execute(context.Background(), Command{RepoID: "r-1", CanonicalYAML: []byte("x")})
	if !errors.Is(err, finalize.ErrAwaitingConfiguration) {
		t.Fatalf("err=%v", err)
	}
}

var _ output.NaokifileParser = fakeParser{}
