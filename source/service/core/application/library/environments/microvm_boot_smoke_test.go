package environments_test

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"testing"
	"time"

	envshared "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/application/library/environments/phases"
	"naokiagents/service/core/application/library/sessionworkspace"
	resolveenv "naokiagents/service/core/application/services/projects"
	execlib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/library"
	proclib "naokiagents/service/core/application/usecases/tickets/capabilities/ticketsexecution/process/library"
	environmentmicrovm "naokiagents/service/adapters/environments/microvm"
	"naokiagents/service/core/domain/environment"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/domain/repoimagebuild"
	"naokiagents/service/core/ports/output"
)

func TestBootGroupSmokeMicroVM(t *testing.T) {
	if os.Getenv("NAOKI_MICROVM_BOOT_SMOKE") != "1" {
		t.Skip("set NAOKI_MICROVM_BOOT_SMOKE=1 to run boot-path smoke against node-agent")
	}
	nodeURL := os.Getenv("NAOKI_MICROVM_NODE_URL")
	if nodeURL == "" {
		nodeURL = "http://127.0.0.1:8090"
	}
	image := os.Getenv("NAOKI_MICROVM_BOOT_IMAGE")
	if image == "" {
		image = "host.lima.internal:11032/naoki/dev/naoki-boot:spike"
	}
	cloneURL := os.Getenv("NAOKI_MICROVM_BOOT_CLONE_URL")
	if cloneURL == "" {
		cloneURL = "https://github.com/octocat/Hello-World.git"
	}
	defaultBranch := os.Getenv("NAOKI_MICROVM_BOOT_DEFAULT_BRANCH")
	if defaultBranch == "" {
		defaultBranch = "master"
	}

	environmentID := bootSmokeEnvironmentID(t)
	ticketID := bootSmokeEnvironmentID(t)
	branchName := execlib.BranchName(ticketID)

	ws := proclib.WorkspaceEnv{
		Owner:     "octocat",
		Name:      "Hello-World",
		ShortName: "demo",
		Branch:    defaultBranch,
		Build:     &repoimagebuild.Build{Digest: image},
		Env:       &resolveenv.ResolvedRuntime{EnvValues: map[string]string{}, SecretValues: map[string]string{}},
		Naoki: naokifile.Naokifile{
			Image: naokifile.Image{Ports: []string{"3000"}},
			Workflows: naokifile.Workflows{
				Scripts: map[string]naokifile.Script{
					naokifile.RunScriptName: {{
						Kind: naokifile.ActionRun,
						Run:  "echo running > /tmp/naoki-run.status\nwhile true; do sleep 10; done",
					}},
				},
			},
		},
	}

	resolved, err := phases.Resolve([]proclib.WorkspaceEnv{ws}, phases.ResolveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	serviceKey := envshared.ServiceName(ws)
	binding := resolved.Bindings[serviceKey]

	provider, err := environmentmicrovm.NewProvider(environmentmicrovm.Config{
		NodeURL:          nodeURL,
		PollInterval:     2 * time.Second,
		ProvisionTimeout: 10 * time.Minute,
		DeleteTimeout:    3 * time.Minute,
		TTLMinutes:       30,
	})
	if err != nil {
		t.Fatal(err)
	}

	group := provider.NewGroup()
	cleaned := false
	defer func() {
		if !cleaned {
			_ = group.Disconnect()
		}
	}()

	bootCfg, err := envshared.BootConfig(environmentID, ws, serviceKey, resolved.Peers, binding.PortSpec)
	if err != nil {
		t.Fatal(err)
	}
	booted, err := phases.BootService(context.Background(), group, serviceKey, bootCfg, resolved.NKI)
	if err != nil {
		t.Fatal(err)
	}

	wsPath := booted.WorkingDir
	clearScript := fmt.Sprintf(
		"rm -rf %s/* %s/.[!.]* %s/..?* 2>/dev/null || true",
		wsPath, wsPath, wsPath,
	)
	if res, err := booted.Env.Exec(context.Background(), []string{"/bin/sh", "-c", clearScript}, "/"); err != nil {
		t.Fatal(err)
	} else if res.ExitCode != 0 {
		t.Fatalf("clear workspace exit %d: %s", res.ExitCode, res.Stderr)
	}

	repoKey := ws.Owner + "/" + ws.Name
	if err := execlib.BootstrapWorkspace(
		context.Background(),
		booted.Env,
		repoKey,
		defaultBranch,
		cloneURL,
		branchName,
		wsPath,
	); err != nil {
		t.Fatal(err)
	}

	run, ok := ws.Naoki.Workflows.Scripts[naokifile.RunScriptName]
	if !ok {
		t.Fatal("missing RUN script")
	}
	if err := phases.StartSupervisor(context.Background(), booted, run); err != nil {
		t.Fatal(err)
	}

	ports, err := phases.PublishedPorts(context.Background(), provider, booted, environmentID, binding.PortSpec)
	if err != nil {
		t.Fatal(err)
	}
	if len(ports) == 0 {
		t.Fatal("expected published ports")
	}

	readyCtx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	if err := phases.WaitReady(readyCtx, booted, resolved.Entry, time.Minute); err != nil {
		t.Fatal(err)
	}

	containerRef := booted.Env.Name()
	execCtx, cancelExec := context.WithTimeout(context.Background(), time.Minute)
	defer cancelExec()
	result, err := provider.ExecContainer(execCtx, containerRef, []string{"git", "-C", wsPath, "rev-parse", "--is-inside-work-tree"}, wsPath)
	if err != nil {
		t.Fatal(err)
	}
	if result.ExitCode != 0 || result.Stdout != "true\n" {
		t.Fatalf("git workspace probe = exit %d stdout=%q stderr=%q", result.ExitCode, result.Stdout, result.Stderr)
	}

	sws := sessionworkspace.NewGroup(ticketID, &bootSmokeEnvRepo{
		row: &environment.Environment{ID: environmentID, Status: environment.StatusRunning},
		endpoints: []environment.Endpoint{{
			EnvironmentID: environmentID,
			ContainerName: serviceKey,
			ContainerRef:  containerRef,
			HostPort:      ports[0].HostPort,
			ContainerPort: ports[0].ContainerPort,
		}},
	}, provider)
	sessionEnv, err := sws.Get(serviceKey)
	if err != nil {
		t.Fatal(err)
	}
	sessionResult, err := sessionEnv.Exec(execCtx, []string{"test", "-f", wsPath + "/.git/HEAD"}, wsPath)
	if err != nil {
		t.Fatal(err)
	}
	if sessionResult.ExitCode != 0 {
		t.Fatalf("sessionworkspace exec exit %d stderr=%q", sessionResult.ExitCode, sessionResult.Stderr)
	}

	if err := group.Disconnect(); err != nil {
		t.Fatal(err)
	}
	cleaned = true
}

type bootSmokeEnvRepo struct {
	row       *environment.Environment
	endpoints []environment.Endpoint
}

func (r *bootSmokeEnvRepo) Insert(context.Context, environment.Environment) (*environment.Environment, error) {
	return nil, nil
}
func (r *bootSmokeEnvRepo) GetByID(context.Context, string) (*environment.Environment, error) {
	return nil, nil
}
func (r *bootSmokeEnvRepo) GetActiveByTicketID(context.Context, string) (*environment.Environment, error) {
	return r.row, nil
}
func (r *bootSmokeEnvRepo) List(context.Context, output.EnvironmentListFilter) ([]environment.Environment, int, error) {
	return nil, 0, nil
}
func (r *bootSmokeEnvRepo) Update(context.Context, environment.Environment) error { return nil }
func (r *bootSmokeEnvRepo) ReplaceEndpoints(context.Context, string, []environment.Endpoint) error {
	return nil
}
func (r *bootSmokeEnvRepo) ListEndpointsByEnvironmentID(context.Context, string) ([]environment.Endpoint, error) {
	return r.endpoints, nil
}
func (r *bootSmokeEnvRepo) GetEndpoint(context.Context, string, string, int) (*environment.Endpoint, error) {
	return nil, nil
}
func (r *bootSmokeEnvRepo) DeleteEndpointsByEnvironmentID(context.Context, string) error { return nil }

func bootSmokeEnvironmentID(t *testing.T) string {
	t.Helper()
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		t.Fatal(err)
	}
	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80
	return fmt.Sprintf(
		"%x-%x-%x-%x-%x",
		value[0:4],
		value[4:6],
		value[6:8],
		value[8:10],
		value[10:16],
	)
}
