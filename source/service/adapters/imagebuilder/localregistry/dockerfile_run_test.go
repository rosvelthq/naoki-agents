package localregistry

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The step is the real one from acme-org/acme-supabase's .naoki/NAOKIFILE: it
// starts dockerd and waits for it in a loop. That repository runs in stage and in
// production, where IMAGE_BUILD_IMPL=microvm hands each step to `/bin/sh -c`
// whole, so nothing there ever had to survive being expressed as Dockerfile lines.
const acmeSupabaseStep = `set -eux
mkdir -p /var/run /var/lib/docker /var/log
dockerd --host=unix:///var/run/docker.sock >>/var/log/dockerd-build.log 2>&1 &
for i in $(seq 1 120); do docker info >/dev/null 2>&1 && break; sleep 1; done
docker info`

// A multi-line step becomes a file plus COPY + RUN. Every alternative that keeps
// it on one RUN line either corrupts it or — with a heredoc under the legacy
// builder — skips it and passes. The file is the only form that is correct on
// both builders.
func TestDockerfileRun_multilineBecomesACopiedScript(t *testing.T) {
	dir := t.TempDir()
	line, err := dockerfileRun(dir, 3, acmeSupabaseStep)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(line, "<<") {
		t.Fatalf("still a heredoc, which the legacy builder silently skips:\n%s", line)
	}
	if !strings.HasPrefix(line, "COPY naoki-step-3.sh ") || !strings.Contains(line, "\nRUN sh /tmp/naoki-step-3.sh") {
		t.Fatalf("unexpected instruction pair:\n%s", line)
	}
	// No cleanup: COPY lands the file as root and /tmp is sticky, so a non-root
	// USER in the base image cannot unlink it and the RUN would fail on EPERM.
	if strings.Contains(line, "rm ") {
		t.Fatalf("removing the script breaks every non-root base image:\n%s", line)
	}

	body, err := os.ReadFile(filepath.Join(dir, "naoki-step-3.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimRight(string(body), "\n") != acmeSupabaseStep {
		t.Fatalf("the script is not the step verbatim:\n--- got ---\n%s\n--- want ---\n%s", body, acmeSupabaseStep)
	}

	// And what the shell will be handed has to parse. `sh -n` says so without
	// running dockerd.
	cmd := exec.Command("/bin/sh", "-n")
	cmd.Stdin = strings.NewReader(string(body))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the step is not valid shell: %v\n%s", err, out)
	}
}

// A single-line step needs no file and must not grow one.
func TestDockerfileRun_singleLineStaysInline(t *testing.T) {
	dir := t.TempDir()
	line, err := dockerfileRun(dir, 0, "apt-get update")
	if err != nil {
		t.Fatal(err)
	}
	if line != "RUN apt-get update" {
		t.Fatalf("line = %q", line)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("wrote %d file(s) for a single-line step", len(entries))
	}
}

// Two multi-line steps must not land on the same file, or the second overwrites
// the first and one of them runs twice.
func TestDockerfileRun_stepsDoNotCollide(t *testing.T) {
	dir := t.TempDir()
	if _, err := dockerfileRun(dir, 0, "echo a\necho b"); err != nil {
		t.Fatal(err)
	}
	if _, err := dockerfileRun(dir, 1, "echo c\necho d"); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"naoki-step-0.sh": "echo a\necho b", "naoki-step-1.sh": "echo c\necho d"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if strings.TrimRight(string(b), "\n") != want {
			t.Fatalf("%s = %q, want %q", name, b, want)
		}
	}
}
