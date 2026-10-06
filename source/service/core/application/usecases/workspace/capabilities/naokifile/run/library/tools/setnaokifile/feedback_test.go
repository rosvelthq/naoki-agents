package setnaokifile

import (
	"fmt"
	"strings"
	"testing"

	"naokiagents/service/core/application/library/naokifilepipeline"
	"naokiagents/service/core/application/usecases/workspace/capabilities/repository/finalize"
	"naokiagents/service/core/ports/output"
)

func TestClassifyCommitError_Smoke(t *testing.T) {
	err := &finalize.ErrSmokeToolFailure{
		Workflow: "SETUP", ExitCode: 1, FailedStep: 2,
		FailedCommand: "bundle exec rails db:prepare", LogTail: "npm ERR!",
	}
	out := classifyCommitError(err)
	if out.Status != StatusRetryableFailure || out.Phase != PhaseSmoke {
		t.Fatalf("out=%+v", out)
	}
	if out.Workflow != "SETUP" || out.Command != "bundle exec rails db:prepare" || out.LogTail == "" {
		t.Fatalf("workflow/log: %+v", out)
	}
	text := out.String()
	if !strings.Contains(text, "workflow=SETUP") || !strings.Contains(text, `command="bundle exec rails db:prepare"`) || !strings.Contains(text, "npm ERR!") {
		t.Fatalf("feedback lacks smoke detail: %q", text)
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

func TestOutcomeFailureSummaryIsBounded(t *testing.T) {
	out := Outcome{Status: StatusRetryableFailure, Phase: PhaseSmoke, Message: strings.Repeat("x", 1000)}
	summary := out.failureSummary()
	if len(summary) != 600 || !strings.HasPrefix(summary, "smoke: ") {
		t.Fatalf("summary length=%d value=%q", len(summary), summary)
	}
}

func TestClassifyCommitError_InfrastructureStopsWithoutBlamingTheNaokifile(t *testing.T) {
	err := fmt.Errorf("build image: exists check: %w: ecr credentials", output.ErrInfrastructure)
	out := classifyCommitError(err)
	if out.Status != StatusTerminalFailure || out.Phase != PhaseInfrastructure {
		t.Fatalf("out=%+v", out)
	}
}
