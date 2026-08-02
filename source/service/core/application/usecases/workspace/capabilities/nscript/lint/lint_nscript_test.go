package lint_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/workspace/capabilities/nscript/lint"
	"naokiagents/service/core/domain/naokifile"
)

func TestNewUseCase_PanicsWithoutCodec(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = lint.NewUseCase(nil)
}

func TestExecute_RequiresScripts(t *testing.T) {
	uc := lint.NewUseCase(panicCodec{})
	_, err := uc.Execute(context.Background(), lint.Command{})
	if err == nil {
		t.Fatal("expected error")
	}
}

type panicCodec struct{}

func (panicCodec) ParseScript([]byte, string) (naokifile.Script, error) {
	panic("parse must not be called")
}
func (panicCodec) MarshalScript(naokifile.Script) ([]byte, error) {
	panic("marshal must not be called")
}
