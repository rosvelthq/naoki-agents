package setnaokifile

import (
	"errors"
	"testing"

	"naokiagents/service/core/application/usecases/workspace/finalize_repo_eval"
)

func TestClassifyCommitError_Smoke(t *testing.T) {
	err := &finalize_repo_eval.ErrSmokeToolFailure{Workflow: "SETUP", LogTail: "npm ERR!"}
	out := classifyCommitError(err)
	if out.Status != StatusRetryableFailure || out.Phase != PhaseSmoke {
		t.Fatalf("out=%+v", out)
	}
	if out.Workflow != "SETUP" || out.LogTail == "" {
		t.Fatalf("workflow/log: %+v", out)
	}
}

func TestClassifyCommitError_AwaitingConfiguration(t *testing.T) {
	out := classifyCommitError(finalize_repo_eval.ErrAwaitingConfiguration)
	if out.Status != StatusTerminalFailure || out.Phase != PhaseConfig {
		t.Fatalf("out=%+v", out)
	}
}

func TestClassifyCommitError_Verify(t *testing.T) {
	out := classifyCommitError(errors.New("build image: naokifile: verify: which node failed"))
	if out.Phase != PhaseVerify {
		t.Fatalf("phase=%s", out.Phase)
	}
}
