package commit_volatile_naokifile

import (
	"context"
	"errors"
	"testing"

	evaluate "naokiagents/service/core/application/usecases/workspace/evaluate_repo"
	"naokiagents/service/core/application/usecases/workspace/finalize_repo_eval"
	persistvirtual "naokiagents/service/core/application/usecases/workspace/persist_virtual_draft"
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

func (f *fakePersist) Execute(_ context.Context, cmd persistvirtual.Command) (persistvirtual.Response, error) {
	f.got = cmd.CanonicalYAML
	return persistvirtual.Response{}, nil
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

func (f *fakeFin) Execute(context.Context, finalize_repo_eval.Command) (finalize_repo_eval.Response, error) {
	if f.err != nil {
		return finalize_repo_eval.Response{}, f.err
	}
	return finalize_repo_eval.Response{Note: "digest sha256:x"}, nil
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
		err: finalize_repo_eval.ErrAwaitingConfiguration,
	})
	_, err := uc.Execute(context.Background(), Command{RepoID: "r-1", CanonicalYAML: []byte("x")})
	if !errors.Is(err, finalize_repo_eval.ErrAwaitingConfiguration) {
		t.Fatalf("err=%v", err)
	}
}

var _ output.NaokifileParser = fakeParser{}
