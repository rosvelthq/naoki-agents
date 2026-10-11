package testworkspace_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/library/naokifile/completiongate"
	testworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/testworkspace"
	wsinternal "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/internal"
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

// recordingPipeline captures the request so the test can assert on the pin
// rather than on a downstream side effect.
type recordingPipeline struct {
	interfaces.NaokifilePipelineService
	last interfaces.NaokifileOperationRequest
}

func (p *recordingPipeline) Build(_ context.Context, req interfaces.NaokifileOperationRequest) (interfaces.NaokifileOperationOutcome, error) {
	p.last = req
	return interfaces.NaokifileOperationOutcome{
		Operation: naokifile.OperationBuild,
		Code:      interfaces.NaokifileOperationSucceeded,
	}, nil
}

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

// Regression: the request carried no RevisionID, so the pipeline rejected every
// call with "invalid operation request" — which the agent read as its own
// NAOKIFILE being broken. The pin is the document hash.
func TestRunPinsTheOperationToTheDocumentHash(t *testing.T) {
	t.Parallel()
	pipeline := &recordingPipeline{}
	deps := wsinternal.Deps{Parser: stubParser{nf: validDoc()}, Pipeline: pipeline}

	res, err := testworkspace.Run(context.Background(), deps, "api",
		interfaces.NaokifileScope{OrganizationID: "org", ProjectID: "proj", RepositoryID: "repo"},
		naokifile.OperationBuild, readEnv{})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	wantHash := wsinternal.DocumentHash([]byte(doc))
	if pipeline.last.RevisionID != wantHash {
		t.Fatalf("revision pin = %q, want the document hash %q", pipeline.last.RevisionID, wantHash)
	}

	var out struct {
		Code string `json:"code"`
	}
	if err := json.Unmarshal([]byte(res.Content), &out); err != nil {
		t.Fatalf("result is not JSON: %v", err)
	}
	if out.Code != wsinternal.CodeSuccess {
		t.Fatalf("BUILD result = %q, want SUCCESS (%s)", out.Code, res.Content)
	}
}

func TestRunRecordsBuildInTheLedger(t *testing.T) {
	t.Parallel()
	ledger := completiongate.NewLedger()
	deps := wsinternal.Deps{Parser: stubParser{nf: validDoc()}, Pipeline: &recordingPipeline{}, Ledger: ledger}

	if _, err := testworkspace.Run(context.Background(), deps, "api",
		interfaces.NaokifileScope{OrganizationID: "org", ProjectID: "proj", RepositoryID: "repo"},
		naokifile.OperationBuild, readEnv{}); err != nil {
		t.Fatalf("Run: %v", err)
	}

	v := ledger.Verification("api")
	if !v.BuildPassed || v.DocumentHash != wsinternal.DocumentHash([]byte(doc)) {
		t.Fatalf("ledger did not record the build: %+v", v)
	}
}

// RUN and BUILD_SERVE are offered by the schema but not wired. The agent must be
// told plainly, not handed something that looks like a document failure.
func TestRunReportsUnwiredOperationsAsUnavailable(t *testing.T) {
	t.Parallel()
	deps := wsinternal.Deps{Parser: stubParser{nf: validDoc()}, Pipeline: &recordingPipeline{}}

	res, err := testworkspace.Run(context.Background(), deps, "api",
		interfaces.NaokifileScope{OrganizationID: "org", ProjectID: "proj", RepositoryID: "repo"},
		naokifile.OperationRun, readEnv{})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.Contains(res.Content, wsinternal.CodeBlocked) {
		t.Fatalf("RUN should report OPERATION_UNAVAILABLE, got %s", res.Content)
	}
}
