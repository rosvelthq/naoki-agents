package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func deployScript(t *testing.T) string {
	t.Helper()
	script, err := os.ReadFile("../../scripts/metalnode/deploy-ovh-node.sh")
	if err != nil {
		t.Fatal(err)
	}
	return string(script)
}

func deployBlock(t *testing.T, start, end string) string {
	t.Helper()
	_, block, found := strings.Cut(deployScript(t), start)
	if !found {
		t.Fatalf("deploy block start missing: %q", start)
	}
	block, _, found = strings.Cut(block, end)
	if !found {
		t.Fatalf("deploy block end missing: %q", end)
	}
	return block
}

func TestDeployInstanceNameValidation(t *testing.T) {
	prefix, _, found := strings.Cut(deployScript(t), "RSYNC_SSH=")
	if !found {
		t.Fatal("deploy validation block missing")
	}
	for _, name := range []string{"unset", "", "g", "gd", "stage-node-1234x", "abcdefghijklmnop", "abcdefghijklmnopq", "1stage", "Stage", "stage_node", "../stage", "stage;exit", "stage\nnode"} {
		t.Run(name, func(t *testing.T) {
			setup := "unset NAOKI_NODE_INSTANCE NAOKI_OVH_REMOTE_BASE\n"
			if name != "unset" {
				setup += fmt.Sprintf("export NAOKI_NODE_INSTANCE=%q\n", name)
			}
			out, err := exec.Command("bash", "-c", setup+prefix+"printf 'base:%s' \"$REMOTE_BASE\"\n").CombinedOutput()
			valid := name == "unset" || name == "g" || name == "gd" || name == "stage-node-1234x" || name == "abcdefghijklmnop"
			if (err == nil) != valid {
				t.Fatalf("validation outcome: %v: %s", err, out)
			}
			if !valid && !strings.Contains(string(out), "must match") {
				t.Fatalf("missing validation diagnostic: %s", out)
			}
			if valid {
				want := "base:/opt/naoki"
				if name != "unset" {
					want += "/instances/" + name
				}
				if string(out) != want {
					t.Fatalf("got %q, want %q", out, want)
				}
			}
		})
	}
}

func TestDeployInstanceNeverReachesDefaultResources(t *testing.T) {
	// Record both the transport commands and the remote payloads without SSH.
	stub := `set -euo pipefail
export NAOKI_NODE_INSTANCE=gd
unset NAOKI_OVH_REMOTE_BASE
ssh() { printf 'ssh %s\n' "$*"; cat; }
rsync() { printf 'rsync %s\n' "$*"; }
`
	out, err := exec.Command("bash", "-c", stub+deployScript(t)).CombinedOutput()
	if err != nil {
		t.Fatalf("instance deploy: %v: %s", err, out)
	}
	text := string(out)
	for _, forbidden := range []string{
		`nknode\.service`, `/etc/naoki/nknode\.env`, `/var/lib/naoki([/\s"']|$)`,
		`systemctl (stop|disable|restart|enable) nknode([\s"']|$)`, `fuser`, `8090`,
	} {
		if regexp.MustCompile(forbidden).MatchString(text) {
			t.Fatalf("instance touched default resource %q: %s", forbidden, out)
		}
	}
	for _, required := range []string{
		"/opt/naoki/instances/gd/metalnode/", "nknode-instance.env.example", "nknode@.service",
		`DATA_DIR="/var/lib/naoki-$INSTANCE"`, `ENV_FILE="/etc/naoki/nknode-$INSTANCE.env"`,
		`FC_BIN="$DATA_DIR/bin/firecracker"`, "Deploy OK", "instance=gd",
	} {
		if !strings.Contains(text, required) {
			t.Fatalf("instance path missing %q: %s", required, out)
		}
	}
}

func TestDeployInstanceRefusesMissingEnvBeforeBuild(t *testing.T) {
	preflight := deployBlock(t, "<<'PREFLIGHT_EOF'\n", "\nPREFLIGHT_EOF")
	out, err := exec.Command("bash", "-c", "INSTANCE=gd\nREMOTE_BASE=/unused\nsudo() { return 1; }\n"+preflight).CombinedOutput()
	if err == nil || !strings.Contains(string(out), "Missing /etc/naoki/nknode-gd.env") || !strings.Contains(string(out), "nknode-instance.env.example") {
		t.Fatalf("missing-env outcome: %v: %s", err, out)
	}
}

func TestDeployInstancePinRewritePreservesOtherSettings(t *testing.T) {
	function := "rewrite_pin() {" + deployBlock(t, "rewrite_pin() {", "\n}\n") + "\n}\n"
	for _, contents := range []string{
		"# keep\r\nNAOKI_INITRAMFS=old\r\nNAOKI_INITRAMFS_SHA256=old\r\nNAOKI_KERNEL_SHA256=old\r\nNAOKI_METALNODE_INSTANCE=g\r\nNAOKI_OCI_DOCKERHUB_MIRROR=mirror/path\r\n",
		"# NAOKI_INITRAMFS=comment\n NAOKI_INITRAMFS =\"old\"\nNAOKI_INITRAMFS=duplicate\nNAOKI_NODE_API_TOKENS_FILE=/etc/naoki/api-tokens-stage",
		"",
	} {
		dir := t.TempDir()
		path := filepath.Join(dir, "nknode-gd.env")
		if err := os.WriteFile(path, []byte(contents), 0640); err != nil {
			t.Fatal(err)
		}
		stub := "set -euo pipefail\nsudo() { \"$@\"; }\nENV_FILE=$1\n"
		calls := "rewrite_pin NAOKI_INITRAMFS /var/lib/naoki-gd/art/new.cpio\nrewrite_pin NAOKI_INITRAMFS_SHA256 init-sha\nrewrite_pin NAOKI_KERNEL_SHA256 kernel-sha\n"
		var firstRewrite string
		for i := range 2 {
			out, err := exec.Command("bash", "-c", stub+function+calls, "bash", path).CombinedOutput()
			if err != nil {
				t.Fatalf("pin rewrite: %v: %s", err, out)
			}
			rewritten, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if i == 0 {
				firstRewrite = string(rewritten)
			} else if string(rewritten) != firstRewrite {
				t.Fatalf("pin rewrite is not idempotent: %q then %q", firstRewrite, rewritten)
			}
		}
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, setting := range []string{"NAOKI_INITRAMFS=/var/lib/naoki-gd/art/new.cpio", "NAOKI_INITRAMFS_SHA256=init-sha", "NAOKI_KERNEL_SHA256=kernel-sha"} {
			if !strings.Contains(string(got), setting) {
				t.Fatalf("pin missing %q: %s", setting, got)
			}
		}
		if strings.Contains(string(got), "old") || strings.Contains(string(got), "duplicate") {
			t.Fatalf("stale pin survived rewrite: %s", got)
		}
		stripPins := func(value string) string {
			return regexp.MustCompile(`(?m)^[ \t]*NAOKI_(INITRAMFS|INITRAMFS_SHA256|KERNEL_SHA256)[ \t]*=[^\n]*(\n|$)`).ReplaceAllString(value, "")
		}
		if strings.TrimSuffix(stripPins(string(got)), "\n") != strings.TrimSuffix(stripPins(contents), "\n") {
			t.Fatalf("unrelated settings changed: before %q, after %q", contents, got)
		}
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0640 {
			t.Fatalf("env permissions changed: %v, %v", info, err)
		}
	}
}

func TestDeployInstanceStartsOrRestartsOnlyNamedUnit(t *testing.T) {
	block := "sudo install -m 644" + deployBlock(t, "\nsudo install -m 644", "\nINSTANCE_EOF")
	for _, active := range []string{"0", "1"} {
		stub := `set -euo pipefail
UNIT=nknode@gd
REMOTE_BASE=/opt/naoki/instances/gd
DATA_DIR=/var/lib/naoki-gd
sudo() {
  printf '%s\n' "$*"
  if [[ "$1 $2" == 'systemctl is-active' ]]; then [[ "$ACTIVE" == 1 ]]; fi
}
`
		out, err := exec.Command("bash", "-c", "ACTIVE="+active+"\n"+stub+block).CombinedOutput()
		if err != nil {
			t.Fatalf("instance startup: %v: %s", err, out)
		}
		if !strings.Contains(string(out), "systemctl enable --now nknode@gd") || strings.Contains(string(out), "systemctl restart nknode@gd") != (active == "1") {
			t.Fatalf("instance startup active=%s: %s", active, out)
		}
		if !strings.Contains(string(out), "status nknode@gd") || !strings.Contains(string(out), "tail -n 40 /var/lib/naoki-gd/nknode.log") {
			t.Fatalf("instance diagnostics missing: %s", out)
		}
	}
}

func TestDeployInstanceKernelIsOnlyUpdatedWithSource(t *testing.T) {
	block := "KERNEL_SOURCE=" + deployBlock(t, "\nKERNEL_SOURCE=", "\nsudo install -m 644")
	for _, source := range []string{"", "/var/lib/naoki-gd/art/kernel-source/vmlinux"} {
		stub := `set -euo pipefail
DATA_DIR=/var/lib/naoki-gd
read_env_value() { printf '%s' "$1" >&2; printf '%s' "$SOURCE"; }
rewrite_pin() { printf 'pin %s\n' "$*"; }
sudo() {
  printf '%s\n' "$*" >&2
  if [[ "$1" == sha256sum ]]; then printf 'kernel-sha  %s\n' "$2"; fi
}
`
		out, err := exec.Command("bash", "-c", "SOURCE=$1\n"+stub+block, "bash", source).CombinedOutput()
		if err != nil {
			t.Fatalf("kernel update source=%q: %v: %s", source, err, out)
		}
		if source == "" {
			if string(out) != "NAOKI_KERNEL_SOURCE" {
				t.Fatalf("kernel changed without source: %s", out)
			}
			continue
		}
		for _, want := range []string{
			"install -o root -g root -m 444 " + source + " /var/lib/naoki-gd/vmlinux.new",
			"mv -f /var/lib/naoki-gd/vmlinux.new /var/lib/naoki-gd/vmlinux",
			"pin NAOKI_KERNEL_SHA256 kernel-sha",
		} {
			if !strings.Contains(string(out), want) {
				t.Fatalf("kernel update missing %q: %s", want, out)
			}
		}
	}
}

func TestDeployInstanceUnitPreservesServiceSettings(t *testing.T) {
	unit, err := os.ReadFile("systemd/nknode.service")
	if err != nil {
		t.Fatal(err)
	}
	template, err := os.ReadFile("systemd/nknode@.service")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.NewReplacer(
		"EnvironmentFile=-/etc/naoki/nknode.env", "EnvironmentFile=/etc/naoki/nknode-%i.env",
		"ExecStart=/usr/local/bin/nknode serve", "ExecStart=/usr/local/bin/nknode-%i serve\nStandardOutput=append:/var/lib/naoki-%i/nknode.log\nStandardError=append:/var/lib/naoki-%i/nknode.log",
		"/var/lib/naoki/state.json", "/var/lib/naoki-%i/state.json",
	).Replace(string(unit))
	if string(template) != want {
		t.Fatalf("instance service settings differ from default: %s", template)
	}
}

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
