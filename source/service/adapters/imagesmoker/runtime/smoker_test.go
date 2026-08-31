package runtime

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	environmentmock "naokiagents/service/adapters/environments/mock"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

// mockProvider wraps a [environmentmock.Runtime] as [output.EnvironmentsProvider].
type mockProvider struct {
	rt *environmentmock.Runtime
}

func mockProviderFor(rt *environmentmock.Runtime) output.EnvironmentsProvider {
	return &mockProvider{rt: rt}
}

func (p *mockProvider) NewGroup() output.EnvironmentsGroup {
	return environmentmock.NewEnvironmentsGroup(p.rt)
}
func (*mockProvider) List(context.Context, map[string]string) ([]output.ListedEnvironment, error) {
	return nil, nil
}
func (*mockProvider) Remove(context.Context, string) error { return nil }
func (*mockProvider) ExecContainer(context.Context, string, []string, string) (output.ExecResult, error) {
	return output.ExecResult{}, nil
}
func (*mockProvider) CopyPath(context.Context, string, string, string) error { return nil }
func (*mockProvider) ContainerReachableAddr(context.Context, string, string, int) (string, error) {
	return "127.0.0.1:8080", nil
}
func (*mockProvider) PruneOrphanJobNetworks(context.Context) error {
	return nil
}
func (*mockProvider) Close() error { return nil }

// makeRepoTar produces a GitHub-style tar with a leading
// `owner-repo-sha/` directory wrapping the supplied files.
func makeRepoTar(t *testing.T, prefix string, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := tw.WriteHeader(&tar.Header{
		Name:     prefix + "/",
		Typeflag: tar.TypeDir,
		Mode:     0o755,
	}); err != nil {
		t.Fatalf("tar dir hdr: %v", err)
	}
	for name, content := range files {
		if err := tw.WriteHeader(&tar.Header{
			Name:     prefix + "/" + name,
			Typeflag: tar.TypeReg,
			Mode:     0o644,
			Size:     int64(len(content)),
		}); err != nil {
			t.Fatalf("tar hdr %s: %v", name, err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatalf("tar write %s: %v", name, err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar close: %v", err)
	}
	return buf.Bytes()
}

func baseInput(t *testing.T) output.SmokeInput {
	t.Helper()
	return output.SmokeInput{
		Digest:  "sha256:abcdef",
		WorkDir: "/workspace",
		RepoTar: bytes.NewReader(makeRepoTar(t, "owner-repo-deadbeef", map[string]string{
			"README.md": "hello\n",
		})),
	}
}

func TestSmoke_SetupOnly_Success(t *testing.T) {
	rt := &environmentmock.Runtime{
		ExecFunc: func(_ string, cmd []string) (output.ExecResult, error) {
			return output.ExecResult{ExitCode: 0, Stdout: "ok " + strings.Join(cmd, " ")}, nil
		},
	}
	in := baseInput(t)
	in.Setup = naokifile.Script{{Kind: naokifile.ActionRun, Run: "true"}}

	res, err := New(mockProviderFor(rt), "", "").Smoke(context.Background(), in)
	if err != nil {
		t.Fatalf("smoke: %v", err)
	}
	if res.ExitCode != 0 || res.Failed != "" {
		t.Fatalf("expected success, got %+v", res)
	}
	if !strings.Contains(res.LogTail, "ok /bin/sh") {
		t.Fatalf("log tail missing exec output: %q", res.LogTail)
	}
}

func TestSmoke_CheckOnly_Success(t *testing.T) {
	rt := &environmentmock.Runtime{
		ExecFunc: func(_ string, _ []string) (output.ExecResult, error) {
			return output.ExecResult{ExitCode: 0}, nil
		},
	}
	in := baseInput(t)
	in.Smoke = naokifile.Script{{Kind: naokifile.ActionRun, Run: "echo hi"}}

	res, err := New(mockProviderFor(rt), "", "").Smoke(context.Background(), in)
	if err != nil {
		t.Fatalf("smoke: %v", err)
	}
	if res.ExitCode != 0 || res.Failed != "" {
		t.Fatalf("expected success, got %+v", res)
	}
}

func TestSmoke_SetupAndCheck_Success(t *testing.T) {
	var seen []string
	rt := &environmentmock.Runtime{
		ExecFunc: func(_ string, cmd []string) (output.ExecResult, error) {
			if len(cmd) == 3 && cmd[0] == "/bin/sh" && cmd[1] == "-c" {
				if strings.HasPrefix(cmd[2], "setup-") || strings.HasPrefix(cmd[2], "check-") {
					seen = append(seen, cmd[2])
				}
			}
			return output.ExecResult{ExitCode: 0}, nil
		},
	}
	in := baseInput(t)
	in.Setup = naokifile.Script{
		{Kind: naokifile.ActionRun, Run: "setup-1"},
		{Kind: naokifile.ActionRun, Run: "setup-2"},
	}
	in.Smoke = naokifile.Script{{Kind: naokifile.ActionRun, Run: "check-1"}}

	if _, err := New(mockProviderFor(rt), "", "").Smoke(context.Background(), in); err != nil {
		t.Fatalf("smoke: %v", err)
	}
	want := []string{"setup-1", "setup-2", "check-1"}
	if !equalSlice(seen, want) {
		t.Fatalf("step order: got %v want %v", seen, want)
	}
}

func TestSmoke_SetupFails_StopsBeforeCheck(t *testing.T) {
	var checkRan bool
	rt := &environmentmock.Runtime{
		ExecFunc: func(_ string, cmd []string) (output.ExecResult, error) {
			run := cmd[len(cmd)-1]
			if strings.HasPrefix(run, "check") {
				checkRan = true
			}
			if run == "setup" {
				return output.ExecResult{ExitCode: 7, Stderr: "boom\n"}, nil
			}
			return output.ExecResult{ExitCode: 0}, nil
		},
	}
	in := baseInput(t)
	in.Setup = naokifile.Script{{Kind: naokifile.ActionRun, Run: "setup"}}
	in.Smoke = naokifile.Script{{Kind: naokifile.ActionRun, Run: "check"}}

	res, err := New(mockProviderFor(rt), "", "").Smoke(context.Background(), in)
	if err != nil {
		t.Fatalf("smoke: %v", err)
	}
	if res.ExitCode != 7 || res.Failed != failedSetup {
		t.Fatalf("expected SETUP failure exit 7, got %+v", res)
	}
	if checkRan {
		t.Fatal("smoke phase ran after SETUP failure")
	}
	if !strings.Contains(res.LogTail, "boom") {
		t.Fatalf("log tail missing failure output: %q", res.LogTail)
	}
}

func TestSmoke_CheckFails(t *testing.T) {
	rt := &environmentmock.Runtime{
		ExecFunc: func(_ string, cmd []string) (output.ExecResult, error) {
			if strings.HasSuffix(cmd[len(cmd)-1], "fail") {
				return output.ExecResult{ExitCode: 2, Stderr: "nope"}, nil
			}
			return output.ExecResult{ExitCode: 0}, nil
		},
	}
	in := baseInput(t)
	in.Setup = naokifile.Script{{Kind: naokifile.ActionRun, Run: "ok"}}
	in.Smoke = naokifile.Script{
		{Kind: naokifile.ActionRun, Run: "ok"},
		{Kind: naokifile.ActionRun, Run: "fail"},
	}

	res, err := New(mockProviderFor(rt), "", "").Smoke(context.Background(), in)
	if err != nil {
		t.Fatalf("smoke: %v", err)
	}
	if res.ExitCode != 2 || res.Failed != failedSmoke {
		t.Fatalf("expected SMOKE failure exit 2, got %+v", res)
	}
}

func TestSmoke_RejectsWorkDirDriftFromExec(t *testing.T) {
	rt := &environmentmock.Runtime{}
	in := baseInput(t)
	in.WorkDir = "/app"
	in.Setup = naokifile.Script{{Kind: naokifile.ActionRun, Run: "true"}}

	_, err := New(mockProviderFor(rt), "", "").Smoke(context.Background(), in)
	if err == nil {
		t.Fatal("expected WorkDir drift error")
	}
	if !strings.Contains(err.Error(), "WorkDir") {
		t.Fatalf("expected WorkDir in error, got %v", err)
	}
}

func TestSmoke_EmptyScripts_Success(t *testing.T) {
	rt := &environmentmock.Runtime{
		ExecFunc: func(_ string, _ []string) (output.ExecResult, error) {
			t.Fatal("Exec should not be called when both scripts are empty")
			return output.ExecResult{}, nil
		},
	}
	in := baseInput(t)
	in.RepoTar = nil // no repo payload — shell steps are empty
	res, err := New(mockProviderFor(rt), "", "").Smoke(context.Background(), in)
	if err != nil {
		t.Fatalf("smoke: %v", err)
	}
	if res.ExitCode != 0 || res.Failed != "" {
		t.Fatalf("expected trivial success, got %+v", res)
	}
}

func TestSmoke_PrefersImageRefForRuntimePull(t *testing.T) {
	inner := &environmentmock.Runtime{
		ExecFunc: func(string, []string) (output.ExecResult, error) {
			return output.ExecResult{ExitCode: 0}, nil
		},
	}
	in := baseInput(t)
	in.Digest = "sha256:digest-alone-would-pull-wrong"
	in.ImageRef = "127.0.0.1:5000/naoki/repo@sha256:real-manifest"
	in.Setup = naokifile.Script{{Kind: naokifile.ActionRun, Run: "true"}}

	if _, err := New(mockProviderFor(inner), "", "").Smoke(context.Background(), in); err != nil {
		t.Fatalf("smoke: %v", err)
	}
	if inner.LastCreateImage != in.ImageRef {
		t.Fatalf("runtime Image: got %q want %q", inner.LastCreateImage, in.ImageRef)
	}
}

func TestSmoke_RuntimeUnavailable_PropagatesAsCrashClass(t *testing.T) {
	rt := &environmentmock.Runtime{
		FailOn: map[string]error{"Create": output.ErrRuntimeUnavailable},
	}
	in := baseInput(t)
	in.Setup = naokifile.Script{{Kind: naokifile.ActionRun, Run: "true"}}

	_, err := New(mockProviderFor(rt), "", "").Smoke(context.Background(), in)
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.Is(err, output.ErrRuntimeUnavailable) {
		t.Fatalf("expected ErrRuntimeUnavailable, got %v", err)
	}
}

func TestUntarStripFirst_StripsLeadingDir(t *testing.T) {
	dst := t.TempDir()
	tarBytes := makeRepoTar(t, "owner-repo-sha", map[string]string{
		"README.md":      "hello",
		"src/main.go":    "package main",
		"src/sub/file.x": "x",
	})
	if err := untarStripFirst(bytes.NewReader(tarBytes), dst); err != nil {
		t.Fatalf("untar: %v", err)
	}
	for _, rel := range []string{"README.md", "src/main.go", "src/sub/file.x"} {
		path := filepath.Join(dst, filepath.FromSlash(rel))
		if _, err := os.Stat(path); err != nil {
			t.Errorf("expected %q at %s: %v", rel, path, err)
		}
	}
	// The leading `owner-repo-sha` directory must NOT survive at dst.
	if _, err := os.Stat(filepath.Join(dst, "owner-repo-sha")); !os.IsNotExist(err) {
		t.Errorf("leading dir was not stripped: err=%v", err)
	}
}

func TestResourceLimitsFromEnvironment(t *testing.T) {
	cases := []struct {
		name    string
		env     naokifile.Environment
		wantCPU float64
		wantMem uint64
	}{
		{"empty uses defaults", naokifile.Environment{}, 1, 1024 << 20},
		{"cores", naokifile.Environment{CPU: "2", Memory: "1024"}, 2, 1024},
		{"millicpu", naokifile.Environment{CPU: "500m"}, 0.5, 1024 << 20},
		{"mebi", naokifile.Environment{Memory: "512Mi"}, 1, 512 * 1024 * 1024},
		{"gibi", naokifile.Environment{Memory: "1Gi"}, 1, 1 << 30},
		{"junk falls back to defaults", naokifile.Environment{CPU: "fast", Memory: "lots"}, 1, 1024 << 20},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			got := resourceLimitsFromEnvironment(tc.env)
			if got.CPUCores != tc.wantCPU {
				t.Errorf("CPU: got %v want %v", got.CPUCores, tc.wantCPU)
			}
			if got.MemoryBytes != tc.wantMem {
				t.Errorf("Mem: got %v want %v", got.MemoryBytes, tc.wantMem)
			}
		})
	}
}

func TestSmokeJobID_NoColons(t *testing.T) {
	digest := "sha256:abcdef0123456789abcdef0123456789abcdef0123456789abcdef0123456"
	jobID := "smoke-" + sanitizeJobID(digest)
	if strings.Contains(jobID, ":") {
		t.Fatalf("job ID must not contain colons for Docker names, got %q", jobID)
	}
	wantPrefix := "smoke-sha256-"
	if !strings.HasPrefix(jobID, wantPrefix) {
		t.Fatalf("job ID %q want prefix %q", jobID, wantPrefix)
	}
}

func TestMergeEnv_SecretsShadowEnvs(t *testing.T) {
	got := mergeEnv(map[string]string{"A": "1", "B": "x"}, map[string]string{"B": "secret"})
	if got["A"] != "1" || got["B"] != "secret" {
		t.Fatalf("expected secrets to shadow envs, got %v", got)
	}
}

func TestMaxChunkForBrokerLimit_FitsPlatformCeiling(t *testing.T) {
	chunk := maxChunkForBrokerLimit(executionBrokerMaxCommandBytes)
	if chunk < 90*1024 {
		t.Fatalf("chunk=%d want ≥90KiB under 128KiB broker budget (was 48KiB)", chunk)
	}
	path := "/workspace/.naoki-inject.tar.gz"
	for _, trunc := range []bool{true, false} {
		got := injectCommandArgBytes(path, chunk, trunc)
		if got > executionBrokerMaxCommandBytes {
			t.Fatalf("truncate=%v argBytes=%d exceeds broker limit %d", trunc, got, executionBrokerMaxCommandBytes)
		}
		over := injectCommandArgBytes(path, chunk+3, trunc)
		if over <= executionBrokerMaxCommandBytes {
			t.Fatalf("truncate=%v chunk+3 still fits (%d); binary search too conservative?", trunc, over)
		}
	}
}

func TestGzipBytes_ShrinksCompressiblePayload(t *testing.T) {
	raw := bytes.Repeat([]byte("naoki-smoke-inject-"), 64*1024)
	gz, err := gzipBytes(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(gz) >= len(raw)/10 {
		t.Fatalf("gzip=%d raw=%d; expected large shrink for repetitive payload", len(gz), len(raw))
	}
}

func TestWriteBytesChunked_UsesBrokerSizedChunks(t *testing.T) {
	// ~3 chunks at the new budget (not ~6 at the old 48KiB).
	payload := bytes.Repeat([]byte{1, 2, 3, 4}, (maxSmokeTarChunk*2+1024)/4)
	var writes int
	env := &execEnv{fn: func(_ context.Context, cmd []string, _ string) (output.ExecResult, error) {
		joined := strings.Join(cmd, " ")
		if strings.Contains(joined, "base64 -d") {
			writes++
			if len(cmd) >= 3 {
				n := len(cmd[0]) + len(cmd[1]) + len(cmd[2])
				if n > executionBrokerMaxCommandBytes {
					t.Fatalf("exec argv %d exceeds broker limit", n)
				}
			}
		}
		return output.ExecResult{ExitCode: 0}, nil
	}}
	if err := writeBytesChunked(context.Background(), env, "/workspace/.naoki-inject.tar.gz", payload); err != nil {
		t.Fatal(err)
	}
	// truncate empty + ceil(len/chunk) appends
	wantMin := 1 + (len(payload)+maxSmokeTarChunk-1)/maxSmokeTarChunk
	if writes != wantMin {
		t.Fatalf("writes=%d want %d (chunk=%d payload=%d)", writes, wantMin, maxSmokeTarChunk, len(payload))
	}
	oldChunks := 1 + (len(payload)+48*1024-1)/(48*1024)
	if writes >= oldChunks {
		t.Fatalf("writes=%d not fewer than old 48KiB path (%d)", writes, oldChunks)
	}
}

type execEnv struct {
	fn func(context.Context, []string, string) (output.ExecResult, error)
}

func (e *execEnv) Name() string                     { return "test" }
func (e *execEnv) Config() output.EnvironmentConfig { return output.EnvironmentConfig{} }
func (e *execEnv) Status() output.EnvironmentStatus { return output.EnvironmentActive }
func (e *execEnv) Disconnect() error                { return nil }
func (e *execEnv) Exec(ctx context.Context, cmd []string, wd string) (output.ExecResult, error) {
	return e.fn(ctx, cmd, wd)
}

func TestSmoke_FetchesArchiveURL(t *testing.T) {
	var sawCurlTar bool
	rt := &environmentmock.Runtime{
		ExecFunc: func(_ string, cmd []string) (output.ExecResult, error) {
			joined := strings.Join(cmd, " ")
			if strings.Contains(joined, "curl -fsSL") && strings.Contains(joined, "tar -xzf") &&
				strings.Contains(joined, "strip-components=1") &&
				strings.Contains(joined, "https://example.test/archive.tgz") {
				sawCurlTar = true
			}
			if strings.Contains(joined, "base64 -d") {
				t.Fatalf("archive URL path must not chunk-inject: %s", joined)
			}
			return output.ExecResult{ExitCode: 0, Stdout: "ok"}, nil
		},
	}
	in := output.SmokeInput{
		Digest:         "sha256:abcdef",
		WorkDir:        "/workspace",
		RepoArchiveURL: "https://example.test/archive.tgz",
		Setup:          naokifile.Script{{Kind: naokifile.ActionRun, Run: "true"}},
	}
	if _, err := New(mockProviderFor(rt), "", "").Smoke(context.Background(), in); err != nil {
		t.Fatalf("smoke: %v", err)
	}
	if !sawCurlTar {
		t.Fatal("expected curl|tar archive fetch inside the environment")
	}
}

func TestShellSingleQuote(t *testing.T) {
	if got := shellSingleQuote(`a'b`); got != `'a'\''b'` {
		t.Fatalf("got %q", got)
	}
}

func TestSmoke_InjectsGzipArchive(t *testing.T) {
	var sawGzipExtract, sawGzipPath bool
	rt := &environmentmock.Runtime{
		ExecFunc: func(_ string, cmd []string) (output.ExecResult, error) {
			joined := strings.Join(cmd, " ")
			if strings.Contains(joined, ".naoki-inject.tar.gz") {
				sawGzipPath = true
			}
			if strings.Contains(joined, "tar -xzf") {
				sawGzipExtract = true
			}
			return output.ExecResult{ExitCode: 0, Stdout: "ok"}, nil
		},
	}
	in := baseInput(t)
	in.Setup = naokifile.Script{{Kind: naokifile.ActionRun, Run: "true"}}
	if _, err := New(mockProviderFor(rt), "", "").Smoke(context.Background(), in); err != nil {
		t.Fatalf("smoke: %v", err)
	}
	if !sawGzipPath || !sawGzipExtract {
		t.Fatalf("expected gzip inject path; path=%v extract=%v", sawGzipPath, sawGzipExtract)
	}
}

func equalSlice(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
