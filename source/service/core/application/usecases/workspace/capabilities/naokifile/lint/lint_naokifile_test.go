package lint_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/lint"
	"naokiagents/service/core/domain/naokifile"
)

func TestNewUseCase_PanicsWithoutParser(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = lint.NewUseCase(nil)
}

func TestExecute_RequiresDocuments(t *testing.T) {
	// Parser is required at construction; Execute only validates the command.
	// Use a stub that panics if called so an empty command never touches it.
	uc := lint.NewUseCase(panicParser{})
	_, err := uc.Execute(context.Background(), lint.Command{})
	if err == nil {
		t.Fatal("expected error")
	}
}

type panicParser struct{}

func (panicParser) Parse(context.Context, []byte) (naokifile.ParseResult, error) {
	panic("parse must not be called")
}
func (panicParser) Marshal(naokifile.Naokifile) ([]byte, error) {
	panic("marshal must not be called")
}
