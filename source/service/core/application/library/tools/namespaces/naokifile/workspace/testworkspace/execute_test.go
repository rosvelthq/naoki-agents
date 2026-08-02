package testworkspace_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"naokiagents/service/core/application/library/naokifile/completiongate"
	wsinternal "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/internal"
	testworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/testworkspace"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

const doc = "COMPILER: \"1.0\"\n"

type readEnv struct {
	output.Environment
}

func (readEnv) Exec(_ context.Context, _ []string, _ string) (output.ExecResult, error) {
	return output.ExecResult{Stdout: doc}, nil
}

type stubParser struct {
	nf naokifile.Naokifile
}

func (p stubParser) Parse(context.Context, []byte) (naokifile.ParseResult, error) {
	return naokifile.ParseResult{Naokifile: p.nf, NormalizedBytes: []byte(doc)}, nil
}
func (stubParser) Marshal(naokifile.Naokifile) ([]byte, error) { return nil, nil }

func validDoc() naokifile.Naokifile {
	return naokifile.Naokifile{
		Compiler: "1.0",
		Tag:      "test",
		Image: naokifile.Image{
			Name: "app", Base: "alpine:3.20", Workdir: "/workspace",
			Build: naokifile.Script{{Kind: naokifile.ActionRun, Run: "true"}},
		},
		Workflows: naokifile.Workflows{Scripts: map[string]naokifile.Script{
			naokifile.SetupScriptName: {{Kind: naokifile.ActionRun, Run: "true"}},
			naokifile.RunScriptName:   {{Kind: naokifile.ActionRun, Run: "true"}},
		}},
	}
}

func buildOK() wsinternal.BuildFunc {
	return func(context.Context, naokifile.Naokifile) (wsinternal.BuildOutcome, error) {
		return wsinternal.BuildOutcome{Fingerprint: "fp-1"}, nil
	}
}

func decodeCode(t *testing.T, content string) string {
	t.Helper()
	var out struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal([]byte(content), &out); err != nil {
		t.Fatalf("result is not JSON: %v", err)
	}
	return out.Code
}

// The ledger entry is what the completion gate reads, and it is pinned to the
// bytes that were built rather than to the workspace, so a later edit cannot
// inherit this result.
func TestBuildRecordsTheLedgerAgainstTheDocumentHash(t *testing.T) {
	t.Parallel()
	ledger := completiongate.NewLedger()
	deps := wsinternal.Deps{Parser: stubParser{nf: validDoc()}, Build: buildOK(), Ledger: ledger}

	res, err := testworkspace.Run(context.Background(), deps, "api", naokifile.OperationBuild, readEnv{})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := decodeCode(t, res.Content); got != wsinternal.CodeSuccess {
		t.Fatalf("BUILD result = %q, want SUCCESS (%s)", got, res.Content)
	}

	v := ledger.Verification("api")
	if !v.BuildPassed || v.DocumentHash != wsinternal.DocumentHash([]byte(doc)) {
		t.Fatalf("ledger did not record the build: %+v", v)
	}
}

// A failed build is recorded as failed rather than left absent: the gate treats
// both as unproven, but the agent is told which one it is.
func TestFailedBuildIsReportedAndRecorded(t *testing.T) {
	t.Parallel()
	ledger := completiongate.NewLedger()
	deps := wsinternal.Deps{
		Parser: stubParser{nf: validDoc()},
		Build: func(context.Context, naokifile.Naokifile) (wsinternal.BuildOutcome, error) {
			return wsinternal.BuildOutcome{}, errors.New("step 3: apt-get: no such package")
		},
		Ledger: ledger,
	}

	res, err := testworkspace.Run(context.Background(), deps, "api", naokifile.OperationBuild, readEnv{})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := decodeCode(t, res.Content); got != testworkspace.CodeBuildFailed {
		t.Fatalf("result = %q, want BUILD_FAILED (%s)", got, res.Content)
	}
	if ledger.Verification("api").BuildPassed {
		t.Fatal("a failed build must not satisfy the gate")
	}
}

// SMOKE, RUN and BUILD_SERVE are in the schema but nothing executes them. The
// agent has to be told plainly, or it starts repairing a document that is fine.
func TestUnimplementedOperationsAreReportedAsUnavailable(t *testing.T) {
	t.Parallel()
	deps := wsinternal.Deps{Parser: stubParser{nf: validDoc()}, Build: buildOK()}

	for _, op := range []naokifile.Operation{naokifile.OperationSmoke, naokifile.OperationRun, naokifile.OperationBuildServe} {
		res, err := testworkspace.Run(context.Background(), deps, "api", op, readEnv{})
		if err != nil {
			t.Fatalf("Run(%s): %v", op, err)
		}
		if got := decodeCode(t, res.Content); got != wsinternal.CodeBlocked {
			t.Fatalf("%s = %q, want OPERATION_UNAVAILABLE (%s)", op, got, res.Content)
		}
	}
}

func TestBuildWithoutABuilderIsBlockedNotPassed(t *testing.T) {
	t.Parallel()
	ledger := completiongate.NewLedger()
	deps := wsinternal.Deps{Parser: stubParser{nf: validDoc()}, Ledger: ledger}

	res, err := testworkspace.Run(context.Background(), deps, "api", naokifile.OperationBuild, readEnv{})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := decodeCode(t, res.Content); got != wsinternal.CodeBlocked {
		t.Fatalf("result = %q, want OPERATION_UNAVAILABLE (%s)", got, res.Content)
	}
	if ledger.Verification("api").BuildPassed {
		t.Fatal("an unwired builder must never count as a passing build")
	}
}
