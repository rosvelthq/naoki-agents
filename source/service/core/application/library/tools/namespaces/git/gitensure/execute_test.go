package gitensuretool_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	gitensuretool "naokiagents/service/core/application/library/tools/namespaces/git/gitensure"
	"naokiagents/service/core/ports/output/pod"
)

type seqEnv struct {
	resps []pod.ExecResult
	i     int
}

func (e *seqEnv) Key() string        { return "seq" }
func (e *seqEnv) Ref() string        { return "seq" }
func (e *seqEnv) Spec() pod.Spec     { return pod.Spec{} }
func (e *seqEnv) Status() pod.Status { return pod.StatusActive }
func (e *seqEnv) Disconnect() error  { return nil }
func (e *seqEnv) Exec(context.Context, []string, string) (pod.ExecResult, error) {
	if e.i >= len(e.resps) {
		return pod.ExecResult{ExitCode: 1, Stderr: "unexpected"}, nil
	}
	r := e.resps[e.i]
	e.i++
	return r, nil
}

func TestRun_DetectBehindFeedback(t *testing.T) {
	t.Parallel()
	env := &seqEnv{resps: []pod.ExecResult{
		{ExitCode: 0},                 // remote set-branches
		{Stdout: "false\n"},           // is-shallow-repository
		{ExitCode: 0},                 // fetch base refspec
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
