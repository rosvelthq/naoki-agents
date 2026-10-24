package main

import (
	"bytes"
	"context"
	"log"
	"regexp"
	"testing"
)

func TestPhaseFormat(t *testing.T) {
	var output bytes.Buffer
	writer, flags, prefix := log.Writer(), log.Flags(), log.Prefix()
	t.Cleanup(func() { log.SetOutput(writer); log.SetFlags(flags); log.SetPrefix(prefix) })
	log.SetOutput(&output)
	log.SetFlags(0)
	log.SetPrefix("")
	ctx := withPhases(context.Background(), "env", "project-1")
	done := startPhase(ctx, "clone")
	done()
	done()
	startPhase(ctx, "total")()
	want := regexp.MustCompile(`^phase op=env id=project-1 name=clone ms=[0-9]+\nphase op=env id=project-1 name=total ms=[0-9]+\n$`)
	if !want.MatchString(output.String()) {
		t.Fatalf("unexpected phase format: %q", output.String())
	}
	output.Reset()
	startPhase(context.Background(), "clone")()
	if output.Len() != 0 {
		t.Fatalf("unscoped timing logged: %q", output.String())
	}
	ctx = context.WithValue(ctx, phaseKey{}, phaseScope{op: "verify", id: "abcdef0123456789", prefix: "step-2-"})
	startPhase(ctx, "exec")()
	if !regexp.MustCompile(`^phase op=verify id=abcdef0123456789 name=step-2-exec ms=[0-9]+\n$`).MatchString(output.String()) {
		t.Fatalf("unexpected step format: %q", output.String())
	}
}
