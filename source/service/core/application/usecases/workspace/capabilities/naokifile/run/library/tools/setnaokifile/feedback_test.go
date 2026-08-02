package setnaokifile

import (
	"fmt"
	"testing"

	"naokiagents/service/core/application/library/naokifilepipeline"
	"naokiagents/service/core/application/usecases/workspace/capabilities/repository/finalize"
)

func TestClassifyCommitError_Smoke(t *testing.T) {
	err := &finalize.ErrSmokeToolFailure{Workflow: "SETUP", LogTail: "npm ERR!"}
	out := classifyCommitError(err)
	if out.Status != StatusRetryableFailure || out.Phase != PhaseSmoke {
		t.Fatalf("out=%+v", out)
	}
	if out.Workflow != "SETUP" || out.LogTail == "" {
		t.Fatalf("workflow/log: %+v", out)
	}
}

func TestClassifyCommitError_AwaitingConfiguration(t *testing.T) {
	out := classifyCommitError(finalize.ErrAwaitingConfiguration)
	if out.Status != StatusTerminalFailure || out.Phase != PhaseConfig {
		t.Fatalf("out=%+v", out)
	}
}

func TestClassifyCommitError_Verify(t *testing.T) {
	out := classifyCommitError(fmt.Errorf("%w: which node failed", naokifilepipeline.ErrVerify))
	if out.Phase != PhaseVerify {
		t.Fatalf("phase=%s", out.Phase)
	}
}

func TestClassifyCommitError_ParseTyped(t *testing.T) {
	out := classifyCommitError(fmt.Errorf("%w: bad yaml", naokifilepipeline.ErrParse))
	if out.Phase != PhaseParse {
		t.Fatalf("phase=%s", out.Phase)
	}
}
