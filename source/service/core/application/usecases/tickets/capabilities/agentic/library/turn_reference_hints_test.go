package library

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"naokiagents/service/core/application/library/referencehints"
	"naokiagents/service/core/application/unit"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/ecosystem"
)

type referenceHostStub struct {
	exec *referenceExecutorStub
}

func (h referenceHostStub) WorkspaceNames() []string { return []string{"web"} }

func (h referenceHostStub) ResolveWorkspace(name string) (unit.Executor, bool) {
	return h.exec, name == "web"
}

type referenceExecutorStub struct {
	queries []string
}

func (e *referenceExecutorStub) Exec(_ context.Context, argv []string, _ string) (unit.Result, error) {
	// git grep ends with "-e value"; rg/grep end with "-- value /workspace".
	value := argv[len(argv)-2]
	if argv[0] == "git" {
		value = argv[len(argv)-1]
	}
	e.queries = append(e.queries, value)
	if value == "Current heading" {
		return unit.Result{Stdout: "/workspace/src/page.tsx:17:<h1>Current heading</h1>\n"}, nil
	}
	return unit.Result{ExitCode: 1}, nil
}

type nonRunningEnvironmentRepository struct {
	output.EnvironmentRepository
	activeCalls   int
	endpointCalls int
}

func (r *nonRunningEnvironmentRepository) GetActiveByTicketID(context.Context, string) (*domainenvironment.Environment, error) {
	r.activeCalls++
	return &domainenvironment.Environment{ID: "starting", Status: domainenvironment.StatusBooting}, nil
}

func (r *nonRunningEnvironmentRepository) ListEndpointsByEnvironmentID(context.Context, string) ([]domainenvironment.Endpoint, error) {
	r.endpointCalls++
	return nil, nil
}

type provisionCapableProvider struct {
	provisionCalls int
	execCalls      int
}

func (p *provisionCapableProvider) Provision(context.Context, ecosystem.Spec) (ecosystem.Provisioned, error) {
	p.provisionCalls++
	return ecosystem.Provisioned{}, nil
}

func (p *provisionCapableProvider) Exec(context.Context, ecosystem.UnitRef, ecosystem.Command) (ecosystem.ExecResult, error) {
	p.execCalls++
	return ecosystem.ExecResult{}, nil
}

func (p *provisionCapableProvider) Declaration() ecosystem.Declaration {
	return ecosystem.Declaration{}
}

func TestReferenceHintsUseOnlyLatestUserMessage(t *testing.T) {
	exec := &referenceExecutorStub{}
	runtime := Runtime{referenceHost: func(string) referencehints.Host {
		return referenceHostStub{exec: exec}
	}}
	oldToken := referenceToken(t, referencehints.Ref{Label: "Old", Selector: "main > h1", Content: "Old heading"})
	currentToken := referenceToken(t, referencehints.Ref{Label: "Current", Selector: "main > h2", Content: "Current heading", Route: "/home", Endpoint: "web:5173"})

	withoutCurrent := runtime.applyReferenceHints(context.Background(), "system", []output.LLMMessage{
		{Role: output.LLMRoleUser, Content: oldToken},
		{Role: output.LLMRoleAssistant, Content: "done"},
		{Role: output.LLMRoleUser, Content: "change something else"},
	}, "ticket")
	if withoutCurrent != "system" || len(exec.queries) != 0 {
		t.Fatalf("prior token affected turn: prompt %q, queries %v", withoutCurrent, exec.queries)
	}

	withCurrent := runtime.applyReferenceHints(context.Background(), "system", []output.LLMMessage{
		{Role: output.LLMRoleUser, Content: oldToken},
		{Role: output.LLMRoleAssistant, Content: "done"},
		{Role: output.LLMRoleUser, Content: "please change " + currentToken},
	}, "ticket")
	if !strings.Contains(withCurrent, "src/page.tsx:17") || strings.Contains(withCurrent, "Old heading") {
		t.Fatalf("prompt = %q", withCurrent)
	}
	if len(exec.queries) == 0 || exec.queries[0] != "Current heading" {
		t.Fatalf("queries = %v", exec.queries)
	}
}

func TestReferenceHintsDoNotProvisionWhenNoEnvironmentIsRunning(t *testing.T) {
	provider := &provisionCapableProvider{}
	environments := &nonRunningEnvironmentRepository{}
	runtime := Runtime{Provider: provider, Environments: environments}
	token := referenceToken(t, referencehints.Ref{Content: "Current heading", Endpoint: "web:5173"})

	prompt := runtime.applyReferenceHints(context.Background(), "system", []output.LLMMessage{
		{Role: output.LLMRoleUser, Content: "please change " + token},
	}, "ticket")

	if prompt != "system" {
		t.Fatalf("prompt = %q", prompt)
	}
	if provider.provisionCalls != 0 || provider.execCalls != 0 {
		t.Fatalf("provider calls: provision=%d exec=%d", provider.provisionCalls, provider.execCalls)
	}
	if environments.activeCalls == 0 || environments.endpointCalls != 0 {
		t.Fatalf("repository calls: active=%d endpoints=%d", environments.activeCalls, environments.endpointCalls)
	}
}

func referenceToken(t *testing.T, ref referencehints.Ref) string {
	t.Helper()
	data, err := json.Marshal(ref)
	if err != nil {
		t.Fatal(err)
	}
	return "⟦ctx " + string(data) + "⟧"
}

type noEnvironmentRepository struct {
	output.EnvironmentRepository
}

func (noEnvironmentRepository) GetActiveByTicketID(context.Context, string) (*domainenvironment.Environment, error) {
	return nil, nil
}

func TestReferenceHintsDoNotProvisionWhenTheTicketHasNoEnvironment(t *testing.T) {
	provider := &provisionCapableProvider{}
	runtime := Runtime{Provider: provider, Environments: noEnvironmentRepository{}}
	token := referenceToken(t, referencehints.Ref{Content: "Current heading", Endpoint: "web:5173"})

	prompt := runtime.applyReferenceHints(context.Background(), "system", []output.LLMMessage{
		{Role: output.LLMRoleUser, Content: "please change " + token},
	}, "ticket")

	if prompt != "system" || provider.provisionCalls != 0 || provider.execCalls != 0 {
		t.Fatalf("prompt=%q provision=%d exec=%d", prompt, provider.provisionCalls, provider.execCalls)
	}
}
