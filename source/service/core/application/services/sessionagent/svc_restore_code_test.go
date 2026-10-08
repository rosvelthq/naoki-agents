package sessionagent

import (
	"context"
	"strings"
	"testing"

	"naokiagents/service/core/application/interfaces"
	domainenvironment "naokiagents/service/core/domain/environment"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/ecosystem"
)

const (
	restoreSHA  = "1111111111111111111111111111111111111111"
	restoreHead = "2222222222222222222222222222222222222222"
)

// restoreEnvs is one running environment with the given workspaces.
type restoreEnvs struct {
	output.EnvironmentRepository
	status    domainenvironment.Status
	endpoints []domainenvironment.Endpoint
}

func (f *restoreEnvs) GetActiveByTicketID(context.Context, string) (*domainenvironment.Environment, error) {
	if f.status == "" {
		return nil, nil
	}
	return &domainenvironment.Environment{ID: "env-1", Status: f.status}, nil
}

func (f *restoreEnvs) ListEndpointsByEnvironmentID(context.Context, string) ([]domainenvironment.Endpoint, error) {
	return f.endpoints, nil
}

func (f *restoreEnvs) SetPhase(context.Context, string, domainenvironment.Phase) error {
	return nil
}

// gitUnits answers git by command prefix and records which unit ran what.
type gitUnits struct {
	answers map[string]ecosystem.ExecResult
	calls   []string
}

func (g *gitUnits) Declaration() ecosystem.Declaration { return ecosystem.Declaration{Driver: "fake"} }

func (g *gitUnits) Exec(_ context.Context, ref ecosystem.UnitRef, cmd ecosystem.Command) (ecosystem.ExecResult, error) {
	line := strings.Join(cmd.Argv, " ")
	g.calls = append(g.calls, string(ref)+": "+line)
	for prefix, res := range g.answers {
		if strings.HasPrefix(line, prefix) {
			return res, nil
		}
	}
	return ecosystem.ExecResult{}, nil
}

func cleanRepo() map[string]ecosystem.ExecResult {
	return map[string]ecosystem.ExecResult{
		"sh -c":                                {Stdout: "REPO=true\nBRANCH=naoki/exec/t1/1\nHEAD=" + restoreHead + "\nDIRTY=false\nAHEAD=false\n"},
		"git -C /workspace diff --cached":      {ExitCode: 1},
		"git -C /workspace rev-parse HEAD":     {Stdout: "3333333333333333333333333333333333333333\n"},
		"git -C /workspace cat-file":           {},
		"git -C /workspace restore --source=1": {},
	}
}

func restoreReq() interfaces.SessionCodeRestoreRequest {
	return interfaces.SessionCodeRestoreRequest{TicketID: "t1", SHA: restoreSHA, Message: "Restore to before: «x»"}
}

func TestRestoreCode_NoRunningWorkspaceRestoresNothing(t *testing.T) {
	for name, envs := range map[string]*restoreEnvs{
		"no environment": {},
		"stopped":        {status: domainenvironment.StatusStopped, endpoints: []domainenvironment.Endpoint{{ContainerName: "web", ContainerRef: "u-web"}}},
		"no workspaces":  {status: domainenvironment.StatusRunning},
	} {
		units := &gitUnits{}
		got, err := NewCodeRestorer(RestoreDeps{Envs: envs, Provider: units}).RestoreCode(context.Background(), restoreReq())
		if err != nil || got.Restored || got.Note != noteNoWorkspace || len(units.calls) != 0 {
			t.Fatalf("%s: got %+v, %v, calls %v", name, got, err, units.calls)
		}
	}
	got, err := NewCodeRestorer(RestoreDeps{}).RestoreCode(context.Background(), restoreReq())
	if err != nil || got.Restored || got.Note == "" {
		t.Fatalf("no deps: got %+v, %v", got, err)
	}
}

// Only the primary workspace — the first by name, whose head turn_ended
// records — is restored.
func TestRestoreCode_RestoresThePrimaryWorkspace(t *testing.T) {
	envs := &restoreEnvs{status: domainenvironment.StatusRunning, endpoints: []domainenvironment.Endpoint{
		{ContainerName: "web", ContainerRef: "u-web"},
		{ContainerName: "api", ContainerRef: "u-api"},
	}}
	units := &gitUnits{answers: cleanRepo()}
	got, err := NewCodeRestorer(RestoreDeps{Envs: envs, Provider: units}).RestoreCode(context.Background(), restoreReq())
	if err != nil || !got.Restored || got.Note != "" || got.Branch != "naoki/exec/t1/1" {
		t.Fatalf("got %+v, %v", got, err)
	}
	pushed := false
	for _, c := range units.calls {
		if !strings.HasPrefix(c, "u-api: ") {
			t.Fatalf("ran on a non-primary workspace: %s", c)
		}
		if strings.Contains(c, " push ") {
			pushed = true
			if strings.Contains(c, "--force") {
				t.Fatalf("restore must never force-push: %s", c)
			}
		}
	}
	if !pushed {
		t.Fatalf("no push in %v", units.calls)
	}
}

func TestRestoreCode_ReportsTheStepNotGitOutput(t *testing.T) {
	envs := &restoreEnvs{status: domainenvironment.StatusRunning, endpoints: []domainenvironment.Endpoint{{ContainerName: "web", ContainerRef: "u-web"}}}

	missing := cleanRepo()
	missing["git -C /workspace cat-file"] = ecosystem.ExecResult{ExitCode: 128}
	missing["git -C /workspace fetch"] = ecosystem.ExecResult{ExitCode: 128, Stderr: "fatal: https://x-access-token:SECRET@github.com/acme/web.git not our ref"}
	got, err := NewCodeRestorer(RestoreDeps{Envs: envs, Provider: &gitUnits{answers: missing}}).RestoreCode(context.Background(), restoreReq())
	if err != nil || got.Restored || !strings.Contains(got.Note, "fetch the commit") || strings.Contains(got.Note, "SECRET") {
		t.Fatalf("fetch failure: got %+v, %v", got, err)
	}

	// Committed but not pushed: the workspace (and its preview) is restored.
	rejected := cleanRepo()
	rejected["git -C /workspace push"] = ecosystem.ExecResult{ExitCode: 1, Stderr: "rejected"}
	got, err = NewCodeRestorer(RestoreDeps{Envs: envs, Provider: &gitUnits{answers: rejected}}).RestoreCode(context.Background(), restoreReq())
	if err != nil || !got.Restored || got.Note != notePushPending {
		t.Fatalf("push failure: got %+v, %v", got, err)
	}
}

func TestRedactURLCredentials(t *testing.T) {
	in := "push https://x-access-token:ghs_abc@github.com/acme/web.git failed"
	if got := redactURLCredentials(in); strings.Contains(got, "ghs_abc") || !strings.Contains(got, "https://***@github.com") {
		t.Fatalf("got %q", got)
	}
}
