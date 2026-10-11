package testworkspace_test

import (
	"context"
	"encoding/json"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/workspace/naokifilepipeline"
	wsinternal "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/internal"
	testworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace/testworkspace"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

type fakeBuilder struct{}

func (fakeBuilder) Exists(context.Context, string) (output.Digest, string, bool, error) {
	return "", "", false, nil
}
func (fakeBuilder) Build(context.Context, naokifile.Image, string) (output.Digest, error) {
	return "sha256:deadbeef", nil
}
func (fakeBuilder) Verify(context.Context, output.Digest, naokifile.Script) error { return nil }
func (fakeBuilder) Publish(context.Context, output.Digest, string, string) (string, error) {
	return "registry/app:test", nil
}

type fakeEvaluations struct {
	output.NaokifileEvaluationRepository
}

// The bug this guards was a contract mismatch: the tool built a request the
// pipeline's own validation rejected, and nothing tested the two together. A
// stub pipeline would have kept passing throughout — so this uses the real one.
func TestToolRequestIsAcceptedByTheRealPipeline(t *testing.T) {
	t.Parallel()
	pipeline := naokifilepipeline.NewService(
		stubParser{nf: validDoc()},
		fakeBuilder{},
		fakeEvaluations{},
		nil,
	)
	deps := wsinternal.Deps{Parser: stubParser{nf: validDoc()}, Pipeline: pipeline}

	res, err := testworkspace.Run(context.Background(), deps, "api",
		interfaces.NaokifileScope{OrganizationID: "org", ProjectID: "proj", RepositoryID: "repo"},
		naokifile.OperationBuild, readEnv{})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	var out struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal([]byte(res.Content), &out); err != nil {
		t.Fatalf("result is not JSON: %v", err)
	}
	if out.Code != wsinternal.CodeSuccess {
		t.Fatalf("real pipeline rejected the tool's request: code=%q message=%q", out.Code, out.Message)
	}
}
