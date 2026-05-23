package mock

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"naokiagents/service/core/ports/output"
)

func TestRuntime_StartUnknownContainer(t *testing.T) {
	var r Runtime
	err := r.Start(context.Background(), "nope")
	if !errors.Is(err, output.ErrEnvironmentNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestRuntime_ExecWithoutStart(t *testing.T) {
	var r Runtime
	id, err := r.Create(context.Background(), createConfig{
		Image:       "x",
		NetworkMode: output.NetworkNone,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = r.Exec(context.Background(), id, []string{"true"}, "")
	if err == nil || !strings.Contains(err.Error(), "started") {
		t.Fatalf("got %v", err)
	}
}

func TestRuntime_RemoveMissing(t *testing.T) {
	var r Runtime
	if err := r.Remove(context.Background(), "gone"); err != nil {
		t.Fatal(err)
	}
}

func TestRuntime_CreateEmptyImage(t *testing.T) {
	var r Runtime
	_, err := r.Create(context.Background(), createConfig{
		Image:       "",
		NetworkMode: output.NetworkNone,
	})
	if !errors.Is(err, output.ErrImageNotFound) {
		t.Fatalf("got %v", err)
	}
}

func TestRuntime_FailOnCreate(t *testing.T) {
	want := errors.New("boom")
	r := Runtime{FailOn: map[string]error{"Create": want}}
	_, err := r.Create(context.Background(), createConfig{
		Image:       "x",
		NetworkMode: output.NetworkNone,
	})
	if !errors.Is(err, want) {
		t.Fatalf("got %v", err)
	}
}

func TestRuntime_LogsAfterRemove(t *testing.T) {
	r := Runtime{
		ExecFunc: func(string, []string) (output.ExecResult, error) {
			return output.ExecResult{Stdout: "hi\n"}, nil
		},
	}
	id, err := r.Create(context.Background(), createConfig{
		Image:       "x",
		NetworkMode: output.NetworkNone,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Start(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Exec(context.Background(), id, []string{"/bin/sh", "-c", "echo hi"}, ""); err != nil {
		t.Fatal(err)
	}
	if err := r.Remove(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	outR, errR, err := r.Logs(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	defer outR.Close()
	defer errR.Close()
	b, err := io.ReadAll(outR)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "hi") {
		t.Fatalf("stdout %q", b)
	}
	_ = errR
}
