package mock

import (
	"context"
	"io"
	"testing"

	ecosystemcontract "naokiagents/services/ecosystem"
)

func TestTerminalEchoesInput(t *testing.T) {
	adapter, err := New()
	if err != nil {
		t.Fatal(err)
	}
	provisioned, err := adapter.Provision(context.Background(), ecosystemcontract.Spec{
		Name:  "terminal-test",
		Units: []ecosystemcontract.Unit{{Name: "web", Image: "test:latest", Net: ecosystemcontract.NetNone}},
	})
	if err != nil {
		t.Fatal(err)
	}
	unit, ok := provisioned.Unit("web")
	if !ok {
		t.Fatal("provisioned unit missing")
	}
	session, err := adapter.Terminal(context.Background(), unit.Ref, ecosystemcontract.TerminalOptions{Columns: 80, Rows: 24})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if _, err := session.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	buffer := make([]byte, 5)
	if _, err := io.ReadFull(session, buffer); err != nil || string(buffer) != "hello" {
		t.Fatalf("terminal echo = %q, %v", buffer, err)
	}
	if err := session.Resize(context.Background(), 120, 40); err != nil {
		t.Fatal(err)
	}
}
