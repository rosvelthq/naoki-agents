package verify_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	verify "naokiagents/service/core/application/usecases/organizations/resources/llmcredentials/verify"
	"naokiagents/service/core/domain/llmcredential"
	"naokiagents/service/core/ports/output"
)

type repo struct {
	credential llmcredential.Credential
	status     llmcredential.Status
}

func (r *repo) List(context.Context, string) ([]llmcredential.Credential, error) { return nil, nil }
func (r *repo) Get(context.Context, string, string) (*llmcredential.Credential, error) {
	c := r.credential
	return &c, nil
}
func (r *repo) GetByProvider(context.Context, string, llmcredential.Provider) (*llmcredential.Credential, error) {
	return nil, nil
}
func (r *repo) Upsert(context.Context, llmcredential.Credential) (llmcredential.Credential, error) {
	return llmcredential.Credential{}, nil
}
func (r *repo) Delete(context.Context, string, string) error { return nil }
func (r *repo) SetVerification(_ context.Context, _, _ string, status llmcredential.Status, _ *time.Time, _ string) error {
	r.status = status
	return nil
}
func (r *repo) CountByOrganization(context.Context, string) (int64, error) { return 1, nil }

type keys struct{}

func (keys) Seal(context.Context, string, []byte) ([]byte, error) { return nil, nil }
func (keys) Open(context.Context, string, []byte) ([]byte, error) { return []byte("api-key"), nil }

type factory struct{ err error }

func (f factory) BuildOrgClient(llmcredential.Provider, string, string) (output.LLMClient, error) {
	return client(f), nil
}

type client struct {
	err error
}

func (c client) Complete(_ context.Context, _ []output.LLMMessage, opts output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	return output.LLMCompleteResult{}, c.err
}
func (client) SendMessage(context.Context, []output.LLMMessage, []output.ToolSchema, output.LLMSendOptions) (output.LLMSendResponse, error) {
	return output.LLMSendResponse{}, nil
}
func (client) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }

func TestExecute_SetsActiveStatus(t *testing.T) {
	repository := &repo{credential: llmcredential.Credential{ID: "cred-1", Provider: llmcredential.ProviderOpenAI, SealedSecret: []byte("sealed"), Status: llmcredential.StatusUnverified}}
	response, err := verify.NewUseCase(repository, keys{}, factory{}).Execute(context.Background(), verify.Command{OrganizationID: "org-1", ID: "cred-1"})
	if err != nil {
		t.Fatal(err)
	}
	if repository.status != llmcredential.StatusActive || response.Credential.Status != llmcredential.StatusActive || response.Credential.VerifiedAt == nil {
		t.Fatalf("status=%q response=%+v", repository.status, response.Credential)
	}
}

func TestExecute_StatusFollowsOnlyAuthErrors(t *testing.T) {
	cases := []struct {
		name    string
		err     error
		status  llmcredential.Status
		wantErr error
	}{
		{"rejected key", fmt.Errorf("401: %w", output.ErrLLMUnauthorized), llmcredential.StatusFailing, nil},
		{"endpoint never answered", fmt.Errorf("dial: %w", output.ErrLLMUnreachable), llmcredential.StatusFailing, nil},
		{"unknown model still authenticated", fmt.Errorf("404: %w", output.ErrLLMPermanent), llmcredential.StatusActive, nil},
		{"provider down leaves status", fmt.Errorf("503: %w", output.ErrLLMTransient), "", llmcredential.ErrVerificationUnavailable},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repository := &repo{credential: llmcredential.Credential{ID: "cred-1", Provider: llmcredential.ProviderOpenAI, SealedSecret: []byte("sealed"), Status: llmcredential.StatusUnverified}}
			_, err := verify.NewUseCase(repository, keys{}, factory{err: tc.err}).Execute(context.Background(), verify.Command{OrganizationID: "org-1", ID: "cred-1"})
			if !errors.Is(err, tc.wantErr) || repository.status != tc.status {
				t.Fatalf("err=%v status=%q", err, repository.status)
			}
		})
	}
}

type captureFactory struct{ model string }

func (f *captureFactory) BuildOrgClient(llmcredential.Provider, string, string) (output.LLMClient, error) {
	return captureClient{factory: f}, nil
}

type captureClient struct{ factory *captureFactory }

func (c captureClient) Complete(_ context.Context, _ []output.LLMMessage, opts output.LLMCompleteOptions) (output.LLMCompleteResult, error) {
	c.factory.model = opts.Model
	return output.LLMCompleteResult{}, nil
}
func (captureClient) SendMessage(context.Context, []output.LLMMessage, []output.ToolSchema, output.LLMSendOptions) (output.LLMSendResponse, error) {
	return output.LLMSendResponse{}, nil
}
func (captureClient) ModelLimits(string) output.ModelLimits { return output.ModelLimits{} }

func TestExecute_CustomProviderVerifiesFirstDeclaredModel(t *testing.T) {
	factory := &captureFactory{}
	repository := &repo{credential: llmcredential.Credential{ID: "cred-1", Provider: llmcredential.ProviderOpenAICompatible, Models: []string{"org/Model-B"}, SealedSecret: []byte("sealed")}}
	if _, err := verify.NewUseCase(repository, keys{}, factory).Execute(context.Background(), verify.Command{OrganizationID: "org-1", ID: "cred-1"}); err != nil {
		t.Fatal(err)
	}
	if factory.model != "org/Model-B" {
		t.Fatalf("model = %q", factory.model)
	}
}
