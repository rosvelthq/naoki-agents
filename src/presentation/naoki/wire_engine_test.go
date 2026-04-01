package main

import (
	"testing"

	"naokiagents/core/domain/agent"
)

func TestWireEngine_Default(t *testing.T) {
	eng, err := wireEngine("", nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("wireEngine with empty name should default to muttsu1: %v", err)
	}
	if eng == nil {
		t.Fatal("expected non-nil engine")
	}
}

func TestWireEngine_Muttsu1(t *testing.T) {
	eng, err := wireEngine("muttsu1", nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("wireEngine muttsu1: %v", err)
	}
	if eng == nil {
		t.Fatal("expected non-nil engine")
	}
}

func TestWireEngine_Hatsu1(t *testing.T) {
	eng, err := wireEngine("hatsu1", nil, nil, nil, nil, nil, nil)
	if err != nil {
		t.Fatalf("wireEngine hatsu1: %v", err)
	}
	if eng == nil {
		t.Fatal("expected non-nil engine")
	}
}

func TestWireEngine_Hatsu2(t *testing.T) {
	models := map[agent.ModelTier]string{
		agent.TierLight:  "test-model",
		agent.TierMedium: "test-model",
		agent.TierHeavy:  "test-model",
	}
	eng, err := wireEngine("hatsu2", nil, nil, nil, nil, nil, models)
	if err != nil {
		t.Fatalf("wireEngine hatsu2: %v", err)
	}
	if eng == nil {
		t.Fatal("expected non-nil engine")
	}
}

func TestWireEngine_UnknownReturnsError(t *testing.T) {
	_, err := wireEngine("unknown_engine", nil, nil, nil, nil, nil, nil)
	if err == nil {
		t.Fatal("expected error for unknown engine name")
	}
}
