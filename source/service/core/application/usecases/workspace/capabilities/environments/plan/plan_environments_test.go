package plan_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/workspace/capabilities/environments/plan"
	"naokiagents/service/core/domain/naokifile"
)

func TestNewUseCase_PanicsWithoutParser(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = plan.NewUseCase(nil)
}

func TestExecute_RequiresServices(t *testing.T) {
	uc := plan.NewUseCase(panicParser{})
	_, err := uc.Execute(context.Background(), plan.Command{})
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
