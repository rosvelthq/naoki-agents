package naokifilepipeline

import (
	"context"
	"testing"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

func TestDeriveReadinessUsesDomainDerivation(t *testing.T) {
	svc := NewService(pipelineParser{}, pipelineBuilder{}, pipelineEvaluations{}, nil)
	got, err := svc.DeriveReadiness(context.Background(), interfaces.NaokifileOperationRequest{
		Scope:      interfaces.NaokifileScope{OrganizationID: "org", ProjectID: "project", RepositoryID: "repo"},
		RevisionID: "revision",
		Source:     interfaces.NaokifileSource{Kind: naokifile.SourceKindDraft, RevisionID: "revision"},
		ReadinessInput: naokifile.ReadyDerivationInput{
			HasAnyDocument: true, HasDraftHead: true, HeadValid: true,
			ImageSucceeded: true, IdentityUnchanged: true, SmokeNotConfigured: true,
		},
	})
	if err != nil {
		t.Fatalf("DeriveReadiness() error = %v", err)
	}
	if got.Readiness.Overall != naokifile.OverallReady || got.Readiness.RequiredAction != naokifile.ActionNone {
		t.Fatalf("DeriveReadiness() = %#v", got.Readiness)
	}
}

type pipelineParser struct{}

func (pipelineParser) Parse(context.Context, []byte) (naokifile.ParseResult, error) {
	return naokifile.ParseResult{}, nil
}
func (pipelineParser) Marshal(naokifile.Naokifile) ([]byte, error) { return nil, nil }

type pipelineBuilder struct{}

func (pipelineBuilder) Exists(context.Context, string) (output.Digest, string, bool, error) {
	return "", "", false, nil
}
func (pipelineBuilder) Build(context.Context, naokifile.Image, string) (output.Digest, error) {
	return "", nil
}
func (pipelineBuilder) Verify(context.Context, output.Digest, naokifile.Script) error { return nil }
func (pipelineBuilder) Publish(context.Context, output.Digest, string, string) (string, error) {
	return "", nil
}

type pipelineEvaluations struct{}

func (pipelineEvaluations) Create(context.Context, naokifile.Evaluation) (*naokifile.Evaluation, error) {
	return nil, nil
}
func (pipelineEvaluations) Get(context.Context, string, string, string, string) (*naokifile.Evaluation, error) {
	return nil, nil
}
func (pipelineEvaluations) List(context.Context, string, string, string) ([]naokifile.Evaluation, error) {
	return nil, nil
}
func (pipelineEvaluations) Transition(context.Context, naokifile.Evaluation, naokifile.EvaluationState, int64) (*naokifile.Evaluation, error) {
	return nil, nil
}
