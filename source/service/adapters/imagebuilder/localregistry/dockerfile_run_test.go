package localregistry

import (
	"os/exec"
	"strings"
	"testing"
)

// The step is the real one from acme-org/acme-supabase's .naoki/NAOKIFILE: it
// starts dockerd and waits for it in a loop. That repository runs in stage and in
// production, where IMAGE_BUILD_IMPL=microvm hands each step to `/bin/sh -c`
// whole, so nothing there ever had to survive being folded into a Dockerfile.
//
// Here it does, and the fold used to insert a literal `\n` instead of a line
// continuation. The result was one physical line, the loop lost its structure,
// and docker build died with `Syntax error: "do" unexpected`.
const acmeSupabaseStep = `set -eux
mkdir -p /var/run /var/lib/docker /var/log
dockerd --host=unix:///var/run/docker.sock >>/var/log/dockerd-build.log 2>&1 &
for i in $(seq 1 120); do docker info >/dev/null 2>&1 && break; sleep 1; done
docker info`

func TestDockerfileRun_multilineReachesTheShellVerbatim(t *testing.T) {
	got := dockerfileRun(acmeSupabaseStep)

	// A heredoc, not a fold: every folding scheme either concatenates commands
	// (`set -euxmkdir`) or breaks a line that ends in `&`.
	if !strings.HasPrefix(got, "<<'") {
		t.Fatalf("multi-line step was not written as a heredoc:\n%s", got)
	}
	body := got[strings.Index(got, "\n")+1 : strings.LastIndex(got, "\n")]
	if body != acmeSupabaseStep {
		t.Fatalf("heredoc body is not the step verbatim:\n--- got ---\n%s\n--- want ---\n%s", body, acmeSupabaseStep)
	}

	// And what the shell gets has to parse. `sh -n` says so without running dockerd.
	cmd := exec.Command("/bin/sh", "-n")
	cmd.Stdin = strings.NewReader(body)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("the step is not valid shell: %v\n%s", err, out)
	}
}

// A single-line step needs no heredoc and must not grow one.
func TestDockerfileRun_singleLineStaysInline(t *testing.T) {
	const step = "apt-get update"
	if got := dockerfileRun(step); got != step {
		t.Fatalf("dockerfileRun(%q) = %q", step, got)
	}
}

// A body that contains the delimiter would end the heredoc early and spill the
// rest into the Dockerfile as instructions.
func TestDockerfileRun_delimiterAvoidsCollision(t *testing.T) {
	step := "echo one\nNAOKIRUN\necho two"
	got := dockerfileRun(step)
	delim := got[3:strings.Index(got, "'\n")]
	if delim == "NAOKIRUN" {
		t.Fatalf("delimiter collides with the body:\n%s", got)
	}
	if !strings.HasSuffix(got, "\n"+delim) {
		t.Fatalf("heredoc does not end with its delimiter:\n%s", got)
	}
}
