package gitensuretool_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	gitensuretool "naokiagents/service/core/application/library/tools/namespaces/git/gitensure"
	"naokiagents/services/agentruntime/tools/unit"
)

type seqEnv struct {
	resps []unit.Result
	i     int
}

func (e *seqEnv) Key() string       { return "seq" }
func (e *seqEnv) Ref() string       { return "seq" }
func (e *seqEnv) Disconnect() error { return nil }
func (e *seqEnv) Exec(context.Context, []string, string) (unit.Result, error) {
	if e.i >= len(e.resps) {
		return unit.Result{ExitCode: 1, Stderr: "unexpected"}, nil
	}
	r := e.resps[e.i]
	e.i++
	return r, nil
}

func TestRun_DetectBehindFeedback(t *testing.T) {
	t.Parallel()
	env := &seqEnv{resps: []unit.Result{
		{ExitCode: 0},       // remote set-branches
		{Stdout: "false\n"}, // is-shallow-repository
		{ExitCode: 0},       // fetch base refspec
		{Stdout: "REPO=true\nHEAD=abc\nBEHIND=2\nAHEAD=0\n"},
		{Stdout: "naoki/exec/t-1/1\n"},
	}}
	res, err := gitensuretool.Run(context.Background(), env, json.RawMessage(`{"base_branch":"main"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Content, "branch_behind") {
		t.Fatalf("content = %q", res.Content)
	}
	if !strings.Contains(res.Content, "GIT_SYNC_BASE") {
		t.Fatalf("missing CTA: %q", res.Content)
	}
}
