package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestDeployHealthzWaitsForReadinessWithBothEndpoints(t *testing.T) {
	script, err := os.ReadFile("../../scripts/metalnode/deploy-ovh-node.sh")
	if err != nil {
		t.Fatal(err)
	}
	_, retry, found := strings.Cut(string(script), "HEALTHZ_DEADLINE=")
	if !found {
		t.Fatal("healthz retry block missing")
	}
	retry, _, found = strings.Cut("HEALTHZ_DEADLINE="+retry, "\necho\n")
	if !found {
		t.Fatal("healthz retry block terminator missing")
	}
	for _, scenario := range []string{"delayed", "fallback", "timeout", "stalled"} {
		t.Run(scenario, func(t *testing.T) {
			// Virtual time and shell functions keep this local: no SSH, curl,
			// servers, or actual waits. Exercise the deploy script's real loop.
			stub := fmt.Sprintf(`set -euo pipefail
SECONDS=0
ADDR=node:8090
SCENARIO=%q
curl() {
  echo "attempt $SECONDS $*" >&2
  case "$SCENARIO" in
    delayed) (( SECONDS >= 12 )) ;;
    fallback) [[ "${!#}" == http://127.0.0.1:8090/healthz ]] ;;
    stalled) SECONDS=$((SECONDS + $5)); return 1 ;;
    timeout) return 1 ;;
  esac
}
sleep() { SECONDS=$((SECONDS + $1)); }
`, scenario)
			out, err := exec.Command("bash", "-c", stub+retry+"\necho ready:$SECONDS\n").CombinedOutput()
			text := string(out)
			failure := scenario == "timeout" || scenario == "stalled"
			if (err != nil) != failure {
				t.Fatalf("healthz outcome: %v: %s", err, out)
			}
			if !strings.Contains(text, "http://node:8090/healthz") || !strings.Contains(text, "http://127.0.0.1:8090/healthz") {
				t.Fatalf("expected endpoints not checked: %s", out)
			}
			if failure {
				if !strings.Contains(text, "within 60 seconds") || strings.Contains(text, "ready:") || strings.Contains(text, "attempt 60 ") {
					t.Fatalf("retry deadline not enforced: %s", out)
				}
			} else if scenario == "delayed" && !strings.Contains(text, "ready:12") {
				t.Fatalf("did not wait for adoption: %s", out)
			}
		})
	}
}

func TestDeployScriptsDefaultToTailscaleAndAllowHostOverride(t *testing.T) {
	for _, name := range []string{"deploy-ovh-node.sh", "deploy-ovh-probe-node.sh"} {
		script, err := os.ReadFile("../../scripts/metalnode/" + name)
		if err != nil {
			t.Fatal(err)
		}
		var assignment string
		for line := range strings.SplitSeq(string(script), "\n") {
			if strings.HasPrefix(line, "HOST=") {
				assignment = line
				break
			}
		}
		for _, host := range []string{"", "ubuntu@custom-node"} {
			cmd := exec.Command("bash", "-c", "unset NAOKI_OVH_HOST\n"+"if [[ -n \"$1\" ]]; then export NAOKI_OVH_HOST=\"$1\"; fi\n"+assignment+"\nprintf '%s' \"$HOST\"", "bash", host)
			out, err := cmd.CombinedOutput()
			want := host
			if want == "" {
				want = "ubuntu@naoki-node-1"
			}
			if err != nil || string(out) != want {
				t.Fatalf("%s host=%q: %s, %v", name, host, out, err)
			}
		}
	}
}
