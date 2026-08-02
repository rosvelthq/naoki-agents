package format_test

import (
	"context"
	"testing"

	"naokiagents/service/core/application/usecases/workspace/capabilities/yaml/format"
	"naokiagents/service/core/domain/naokifile"
)

func TestNewUseCase_PanicsWithoutParser(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = format.NewUseCase(nil, panicCodec{})
}

func TestNewUseCase_PanicsWithoutCodec(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic")
		}
	}()
	_ = format.NewUseCase(panicParser{}, nil)
}

func TestExecute_RequiresRecords(t *testing.T) {
	uc := format.NewUseCase(panicParser{}, panicCodec{})
	_, err := uc.Execute(context.Background(), format.Command{})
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

type panicCodec struct{}

func (panicCodec) ParseScript([]byte, string) (naokifile.Script, error) {
	panic("parse must not be called")
}
func (panicCodec) MarshalScript(naokifile.Script) ([]byte, error) {
	panic("marshal must not be called")
}
