package resolve_runtime_env

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"testing"

	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/projectenv"
	"naokiagents/service/core/ports/output"
)

type fakeVault struct {
	values  map[string]string
	missing []string
	err     error

	gotProjectID string
	gotRefs      []string
	calls        int
}

var _ output.ProjectSecretVault = (*fakeVault)(nil)

func (f *fakeVault) ListMetadata(context.Context, string) ([]projectenv.SecretMetadata, error) {
	return nil, nil
}

func (f *fakeVault) Resolve(_ context.Context, projectID string, refs []string) (output.ResolveResult, error) {
	f.calls++
	f.gotProjectID = projectID
	f.gotRefs = append([]string(nil), refs...)
	if f.err != nil {
		return output.ResolveResult{}, f.err
	}
	values := map[string]string{}
	for _, r := range refs {
		if v, ok := f.values[r]; ok {
			values[r] = v
		}
	}
	missing := append([]string(nil), f.missing...)
	if missing == nil {
		for _, r := range refs {
			if _, ok := f.values[r]; !ok {
				missing = append(missing, r)
			}
		}
	}
	sort.Strings(missing)
	return output.ResolveResult{Values: values, Missing: missing}, nil
}

func (f *fakeVault) Put(context.Context, string, string, string, string) error { return nil }
func (f *fakeVault) Delete(context.Context, string, string) error              { return nil }

func TestExecute_ProjectIDRequired(t *testing.T) {
	uc := NewUseCase(&fakeVault{})
	_, err := uc.Execute(context.Background(), Command{})
	if err == nil {
		t.Fatalf("expected error for empty project_id")
	}
}

func TestExecute_HappyPath(t *testing.T) {
	v := &fakeVault{values: map[string]string{
		"secret://naoki/github-token": "ghp_abc",
	}}
	uc := NewUseCase(v)

	cmd := Command{
		ProjectID: "p-1",
		Image: naokifile.Image{
			Envs: map[string]string{"DOTNET_ROOT": "/usr/share/dotnet"},
		},
		Runtime: naokifile.Runtime{
			Envs: map[string]string{
				"NODE_ENV":  "production",
				"LOG_LEVEL": "${LOG_LEVEL:-info}",
				"PATH":      "${DOTNET_ROOT}:/usr/bin",
			},
			Secrets: map[string]string{
				"GITHUB_TOKEN": "secret://naoki/github-token",
			},
		},
	}
	resp, err := uc.Execute(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.EnvValues["NODE_ENV"] != "production" {
		t.Errorf("NODE_ENV = %q", resp.EnvValues["NODE_ENV"])
	}
	if resp.EnvValues["LOG_LEVEL"] != "info" {
		t.Errorf("LOG_LEVEL = %q (want info via default)", resp.EnvValues["LOG_LEVEL"])
	}
	if resp.EnvValues["PATH"] != "/usr/share/dotnet:/usr/bin" {
		t.Errorf("PATH = %q", resp.EnvValues["PATH"])
	}
	if resp.SecretValues["GITHUB_TOKEN"] != "ghp_abc" {
		t.Errorf("GITHUB_TOKEN = %q", resp.SecretValues["GITHUB_TOKEN"])
	}
	if len(resp.UnboundEnvVars) != 0 || len(resp.UnresolvedRefs) != 0 {
		t.Errorf("expected no gaps, got unbound=%v unresolved=%v", resp.UnboundEnvVars, resp.UnresolvedRefs)
	}
	if v.gotProjectID != "p-1" {
		t.Errorf("vault projectID = %q", v.gotProjectID)
	}
}

func TestExecute_UnresolvedSecret(t *testing.T) {
	v := &fakeVault{missing: []string{"secret://naoki/github-token"}}
	uc := NewUseCase(v)

	cmd := Command{
		ProjectID: "p-1",
		Runtime: naokifile.Runtime{
			Secrets: map[string]string{
				"GITHUB_TOKEN": "secret://naoki/github-token",
			},
		},
	}
	resp, err := uc.Execute(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reflect.DeepEqual(resp.UnresolvedRefs, []string{"GITHUB_TOKEN"}) {
		t.Fatalf("UnresolvedRefs = %v", resp.UnresolvedRefs)
	}
	if len(resp.SecretValues) != 0 {
		t.Errorf("SecretValues should be empty, got %v", resp.SecretValues)
	}
}

func TestExecute_UnboundVarNoDefault(t *testing.T) {
	uc := NewUseCase(&fakeVault{})
	cmd := Command{
		ProjectID: "p-1",
		Runtime: naokifile.Runtime{
			Envs: map[string]string{"GREETING": "hello, ${WHO}"},
		},
	}
	resp, err := uc.Execute(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !reflect.DeepEqual(resp.UnboundEnvVars, []string{"WHO"}) {
		t.Fatalf("UnboundEnvVars = %v", resp.UnboundEnvVars)
	}
	if resp.EnvValues["GREETING"] != "hello, " {
		t.Errorf("GREETING = %q (unbound should expand empty)", resp.EnvValues["GREETING"])
	}
}

func TestExecute_DefaultProvidesNoGap(t *testing.T) {
	uc := NewUseCase(&fakeVault{})
	cmd := Command{
		ProjectID: "p-1",
		Runtime: naokifile.Runtime{
			Envs: map[string]string{"FOO": "${UNKNOWN:-fallback}"},
		},
	}
	resp, err := uc.Execute(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.EnvValues["FOO"] != "fallback" {
		t.Errorf("FOO = %q", resp.EnvValues["FOO"])
	}
	if len(resp.UnboundEnvVars) != 0 {
		t.Errorf("expected no gaps, got %v", resp.UnboundEnvVars)
	}
}

func TestExecute_PerJobOverrideShadowsRuntimeEnv(t *testing.T) {
	uc := NewUseCase(&fakeVault{})
	cmd := Command{
		ProjectID: "p-1",
		Runtime: naokifile.Runtime{
			Envs: map[string]string{"NODE_ENV": "production"},
		},
		PerJobOverrides: map[string]string{"NODE_ENV": "staging"},
	}
	resp, err := uc.Execute(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.EnvValues["NODE_ENV"] != "staging" {
		t.Errorf("NODE_ENV = %q (want staging from per-job override)", resp.EnvValues["NODE_ENV"])
	}
}

func TestExecute_PerJobOverrideAppearsEvenWhenNotDeclared(t *testing.T) {
	uc := NewUseCase(&fakeVault{})
	cmd := Command{
		ProjectID:       "p-1",
		PerJobOverrides: map[string]string{"DEBUG": "1"},
	}
	resp, err := uc.Execute(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if resp.EnvValues["DEBUG"] != "1" {
		t.Errorf("DEBUG = %q (per-job override missing from output)", resp.EnvValues["DEBUG"])
	}
}

func TestExecute_VaultErrorIsSurfaced(t *testing.T) {
	uc := NewUseCase(&fakeVault{err: errors.New("boom")})
	cmd := Command{
		ProjectID: "p-1",
		Runtime: naokifile.Runtime{
			Secrets: map[string]string{"X": "secret://naoki/x"},
		},
	}
	_, err := uc.Execute(context.Background(), cmd)
	if err == nil {
		t.Fatalf("expected error from vault, got nil")
	}
}

func TestExecute_DedupesSecretRefs(t *testing.T) {
	v := &fakeVault{values: map[string]string{"secret://naoki/foo": "v"}}
	uc := NewUseCase(v)

	cmd := Command{
		ProjectID: "p-1",
		Runtime: naokifile.Runtime{
			Secrets: map[string]string{
				"A": "secret://naoki/foo",
				"B": "secret://naoki/foo",
			},
		},
	}
	resp, err := uc.Execute(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(v.gotRefs) != 1 {
		t.Fatalf("expected vault to receive 1 deduped ref, got %v", v.gotRefs)
	}
	if resp.SecretValues["A"] != "v" || resp.SecretValues["B"] != "v" {
		t.Errorf("SecretValues = %v", resp.SecretValues)
	}
}

func TestExecute_OtherShellFormsPassThrough(t *testing.T) {
	uc := NewUseCase(&fakeVault{})
	cmd := Command{
		ProjectID: "p-1",
		Runtime: naokifile.Runtime{
			Envs: map[string]string{
				"BARE":    "$VAR_no_braces",
				"FAIL":    "${VAR:?nope}",
				"CMD_SUB": "$(date)",
				"OPEN":    "${UNTERMINATED",
			},
		},
	}
	resp, err := uc.Execute(context.Background(), cmd)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, name := range []string{"BARE", "FAIL", "CMD_SUB", "OPEN"} {
		if resp.EnvValues[name] != cmd.Runtime.Envs[name] {
			t.Errorf("%s passthrough failed: got %q want %q", name, resp.EnvValues[name], cmd.Runtime.Envs[name])
		}
	}
	if len(resp.UnboundEnvVars) != 0 {
		t.Errorf("non-${VAR} forms should not produce gaps, got %v", resp.UnboundEnvVars)
	}
}
