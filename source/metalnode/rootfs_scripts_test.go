package main

import (
	"archive/tar"
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestOCIStartQuotesValuesAndDropsInvalidNames(t *testing.T) {
	script, err := os.ReadFile("rootfs/build-rootfs-from-oci.sh")
	if err != nil {
		t.Fatal(err)
	}
	start := bytes.Index(script, []byte("quote_sh()"))
	end := bytes.Index(script, []byte("# apply_pod_runtime_contract"))
	if start < 0 || end < start {
		t.Fatal("runtime generator functions missing")
	}
	for _, invalid := range []bool{false, true} {
		t.Run(map[bool]string{false: "literal value", true: "invalid name"}[invalid], func(t *testing.T) {
			dir := t.TempDir()
			root := filepath.Join(dir, "root")
			if err := os.MkdirAll(filepath.Join(root, "usr/local/lib/naoki"), 0o755); err != nil {
				t.Fatal(err)
			}
			marker := filepath.Join(dir, "unexpected")
			value := "' quotes $HOME $(touch " + shellQuote(marker) + ") `false`"
			entry := "VALUE=" + value
			if invalid {
				entry += "\nX;false=private-invalid-value\n1BAD=another-private-value"
			}
			config := filepath.Join(dir, "config")
			writeTestFile(t, config, "/bin/sh\n---\n-c\nprintf '%s' \"$VALUE\"\n---\n/\n---\n"+entry+"\n", 0o600)
			generator := filepath.Join(dir, "generate.sh")
			writeTestFile(t, generator, "set -eu\n"+string(script[start:end])+"\nwrite_oci_start \"$1\" \"$2\"\n", 0o755)
			cmd := exec.Command("bash", generator, root, config)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("generate launcher: %v: %s", err, out)
			}
			if invalid && (!strings.Contains(string(out), "warning:") || !strings.Contains(string(out), "X") || !strings.Contains(string(out), "1BAD") || strings.Contains(string(out), "private")) {
				t.Fatalf("missing name-only warning: %s", out)
			}
			launcher := filepath.Join(root, "usr/local/lib/naoki/oci-start.sh")
			contents, err := os.ReadFile(launcher)
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(contents, []byte("private")) || bytes.Contains(contents, []byte("1BAD")) {
				t.Fatal("invalid image variable reached launcher")
			}
			// The fixture must not consult a real host runtime.env.
			envPath := filepath.Join(dir, "runtime.env")
			writeTestFile(t, envPath, "", 0o600)
			writeTestFile(t, envPath+".ready", "", 0o600)
			contents = bytes.ReplaceAll(contents, []byte("/run/naoki/runtime.env"), []byte(envPath))
			writeTestFile(t, launcher, string(contents), 0o755)
			cmd = exec.Command("sh", launcher)
			cmd.Dir = dir
			out, err = cmd.CombinedOutput()
			if err != nil || string(out) != value {
				t.Fatalf("launcher roundtrip: %q, %v", out, err)
			}
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatal("image value was executed")
			}
		})
	}
}

func TestOCIStartRejectsNULBeforeParsing(t *testing.T) {
	script, err := os.ReadFile("rootfs/build-rootfs-from-oci.sh")
	if err != nil {
		t.Fatal(err)
	}
	start := bytes.Index(script, []byte("quote_sh()"))
	end := bytes.Index(script, []byte("# apply_pod_runtime_contract"))
	for _, entry := range []string{"VALUE=private\x00value", "BAD-NAME=private\x00value", "NA\x00ME=value"} {
		dir := t.TempDir()
		config := filepath.Join(dir, "config")
		writeTestFile(t, config, "/bin/true\n---\n---\n/\n---\n"+entry+"\n", 0o600)
		generator := filepath.Join(dir, "generate.sh")
		writeTestFile(t, generator, "set -eu\n"+string(script[start:end])+"\nwrite_oci_start \"$1\" \"$2\"\n", 0o755)
		out, err := exec.Command("bash", generator, dir, config).CombinedOutput()
		if err == nil || !strings.Contains(string(out), "NUL byte") || strings.Contains(string(out), "private") {
			t.Fatalf("NUL was not rejected safely: %v: %s", err, out)
		}
	}
}

func TestDiskHelperInitDevMount(t *testing.T) {
	script, err := os.ReadFile("rootfs/build-disk-helper.sh")
	if err != nil {
		t.Fatal(err)
	}
	_, init, ok := strings.Cut(string(script), "<<'INIT'\n")
	if !ok {
		t.Fatal("helper init missing")
	}
	init, _, ok = strings.Cut(init, "\nINIT\n")
	if !ok {
		t.Fatal("helper init terminator missing")
	}
	// Run the real bootstrap up to nkpod, with disk commands replaced by stubs.
	// No host mounts, devices or privileged image provisioning are needed.
	init, _, ok = strings.Cut(init, "/usr/local/bin/nkpod -disk-helper &")
	if !ok {
		t.Fatal("helper agent launch missing")
	}
	for _, scenario := range []string{"kernel mounted dev", "mount dev", "dev mount failure", "scratch mount failure"} {
		t.Run(scenario, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "bin")
			trace := filepath.Join(dir, "trace")
			stub := `#!/bin/sh
set -eu
command=${0##*/}
printf '%s %s\n' "$command" "$*" >> "$TEST_TRACE"
case "$command" in
    mountpoint)
        [ "$*" = '-q /dev' ] || exit 2
        [ "$TEST_SCENARIO" = 'kernel mounted dev' ] ;;
    mount)
        case "$*" in
            '-t devtmpfs devtmpfs /dev')
                case "$TEST_SCENARIO" in
                    'kernel mounted dev'|'dev mount failure') exit 32 ;;
                esac ;;
            '-t ext4 -o nodev,nosuid,noexec /dev/vdb /work')
                [ "$TEST_SCENARIO" != 'scratch mount failure' ] || exit 32 ;;
        esac ;;
    mkfs.ext4) [ "$*" = '-F -q -m 0 /dev/vdb' ] ;;
    *) exit 2 ;;
esac
`
			for _, name := range []string{"mount", "mountpoint", "mkfs.ext4"} {
				writeTestFile(t, filepath.Join(bin, name), stub, 0o755)
			}
			bootstrap := strings.Replace(init,
				"export PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin",
				"export PATH="+shellQuote(bin), 1)
			path := filepath.Join(dir, "init.sh")
			writeTestFile(t, path, bootstrap+"printf 'ready for nkpod\\n'\n", 0o755)
			cmd := exec.Command("sh", path)
			cmd.Env = append(os.Environ(), "TEST_TRACE="+trace, "TEST_SCENARIO="+scenario)
			out, err := cmd.CombinedOutput()
			failure := strings.HasSuffix(scenario, "failure")
			if failure {
				if err == nil || strings.Contains(string(out), "ready for nkpod") {
					t.Fatalf("bootstrap ignored mount failure: %v: %s", err, out)
				}
			} else if err != nil || string(out) != "ready for nkpod\n" {
				t.Fatalf("bootstrap failed before nkpod: %v: %s", err, out)
			}
			calls, err := os.ReadFile(trace)
			if err != nil {
				t.Fatal(err)
			}
			devMounts := strings.Count(string(calls), "mount -t devtmpfs devtmpfs /dev\n")
			wantDevMounts := 1
			if scenario == "kernel mounted dev" {
				wantDevMounts = 0
			}
			if devMounts != wantDevMounts {
				t.Fatalf("dev mount calls=%d, want %d: %s", devMounts, wantDevMounts, calls)
			}
			if scenario == "dev mount failure" && strings.Contains(string(calls), "mkfs.ext4") {
				t.Fatal("continued disk setup after dev mount failure")
			}
			if !failure && !strings.Contains(string(calls), "mkfs.ext4 -F -q -m 0 /dev/vdb\nmount -t ext4 -o nodev,nosuid,noexec /dev/vdb /work\n") {
				t.Fatalf("scratch was not prepared before nkpod: %s", calls)
			}
		})
	}
}

func TestExportRootfsRepairsMountsAndExcludesRuntimeEnvironment(t *testing.T) {
	for _, scenario := range []string{"clean", "corrected", "repair failure", "busy unmount", "symlink env"} {
		t.Run(scenario, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "bin")
			fixture := filepath.Join(dir, "fixture")
			writeTestFile(t, filepath.Join(fixture, "usr/local/lib/naoki/runtime.env"), "VALUE=transient\n", 0o600)
			runtimePath := "usr/local/lib/naoki/runtime.env"
			if scenario == "symlink env" {
				if err := os.MkdirAll(filepath.Join(fixture, "opt"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(filepath.Join(fixture, "usr/local/lib/naoki"), filepath.Join(fixture, "opt/runtime")); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("/opt/runtime", filepath.Join(fixture, "usr/local/lib/naoki")); err != nil {
					t.Fatal(err)
				}
				root, err := os.OpenRoot(fixture)
				if err != nil {
					t.Fatal(err)
				}
				runtimePath, err = guestParentPath(root, runtimePath)
				root.Close()
				if err != nil || runtimePath != "opt/runtime/runtime.env" {
					t.Fatalf("resolved runtime file: %q, %v", runtimePath, err)
				}
			}
			writeTestFile(t, filepath.Join(fixture, "app"), "keep", 0o644)
			disk := filepath.Join(dir, "rootfs.ext4")
			writeTestFile(t, disk, "fake disk", 0o600)
			status := "0"
			switch scenario {
			case "corrected":
				status = "1"
			case "repair failure":
				status = "4"
			}
			writeTestFile(t, filepath.Join(bin, "uname"), "#!/bin/sh\nprintf 'Linux\\n'\n", 0o755)
			writeTestFile(t, filepath.Join(bin, "e2fsck"), "#!/bin/sh\nexit "+status+"\n", 0o755)
			writeTestFile(t, filepath.Join(bin, "mount"), `#!/bin/sh
printf '%s\n' "$@" > "$TEST_MOUNT_ARGS"
for last; do :; done
printf '%s' "$last" > "$TEST_MOUNT_PATH"
cp -R "$TEST_FIXTURE/." "$last/"
`, 0o755)
			unmount := "#!/bin/sh\nexit 0\n"
			if scenario == "busy unmount" {
				unmount = "#!/bin/sh\nexit 1\n"
			}
			writeTestFile(t, filepath.Join(bin, "umount"), unmount, 0o755)
			writeTestFile(t, filepath.Join(bin, "sleep"), "#!/bin/sh\nexit 0\n", 0o755)
			node := filepath.Join(bin, "nknode")
			writeTestFile(t, node, "#!/bin/sh\nif [ \"$1\" = rootfs-env-path ]; then echo "+runtimePath+"; exit 0; fi\ncat > \"$TEST_CAPTURE\"\nprintf 'sha256:%064d\\n' 0\n", 0o755)
			script, err := filepath.Abs("rootfs/export-rootfs-to-oci.sh")
			if err != nil {
				t.Fatal(err)
			}
			capture := filepath.Join(dir, "capture.tar")
			mountArgs := filepath.Join(dir, "mount-args")
			mountPath := filepath.Join(dir, "mount-path")
			cmd := exec.Command("bash", script, disk, filepath.Join(dir, "layout"), `["/bin/sh"]`)
			cmd.Dir = dir
			cmd.Env = append(os.Environ(),
				"PATH="+bin+":"+os.Getenv("PATH"),
				"TMPDIR="+dir,
				"NAOKI_NKNODE_BIN="+node,
				"TEST_FIXTURE="+fixture,
				"TEST_CAPTURE="+capture,
				"TEST_MOUNT_ARGS="+mountArgs,
				"TEST_MOUNT_PATH="+mountPath,
			)
			out, err := cmd.CombinedOutput()
			if scenario == "repair failure" {
				if err == nil {
					t.Fatal("repair failure ignored")
				}
				if _, err := os.Stat(mountArgs); !os.IsNotExist(err) {
					t.Fatal("mounted disk after failed repair")
				}
				return
			}
			if scenario == "busy unmount" {
				if err == nil {
					t.Fatal("unmount failure ignored")
				}
				mnt, err := os.ReadFile(mountPath)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := os.Stat(filepath.Join(string(mnt), "app")); err != nil {
					t.Fatal("cleanup removed a still-mounted tree")
				}
			} else if err != nil {
				t.Fatalf("export: %v: %s", err, out)
			}
			args, err := os.ReadFile(mountArgs)
			if err != nil || !strings.Contains(string(args), "-t\next4\n-o\nro,nodev,nosuid,noexec\n") {
				t.Fatalf("unsafe mount args: %q, %v", args, err)
			}
			data, err := os.ReadFile(capture)
			if err != nil {
				t.Fatal(err)
			}
			reader := tar.NewReader(bytes.NewReader(data))
			foundApp := false
			for {
				header, err := reader.Next()
				if err == io.EOF {
					break
				}
				if err != nil {
					t.Fatal(err)
				}
				if strings.HasSuffix(header.Name, "/runtime.env") {
					t.Fatal("transient environment included in OCI capture")
				}
				if header.Name == "./app" {
					foundApp = true
				}
			}
			if !foundApp {
				t.Fatal("ordinary image contents lost")
			}
		})
	}
}

func TestOCIStartWaitsForBootEnvAndTimesOut(t *testing.T) {
	script, err := os.ReadFile("rootfs/build-rootfs-from-oci.sh")
	if err != nil {
		t.Fatal(err)
	}
	start := bytes.Index(script, []byte("quote_sh()"))
	end := bytes.Index(script, []byte("# apply_pod_runtime_contract"))
	if start < 0 || end < start {
		t.Fatal("generator missing")
	}
	for _, scenario := range []string{"ready", "delayed", "timeout"} {
		t.Run(scenario, func(t *testing.T) {
			dir := t.TempDir()
			root := filepath.Join(dir, "root")
			if err := os.MkdirAll(filepath.Join(root, "usr/local/lib/naoki"), 0o755); err != nil {
				t.Fatal(err)
			}
			config := filepath.Join(dir, "config")
			writeTestFile(t, config, "/bin/sh\n---\n-c\nprintf '%s' \"$VALUE\"\n---\n/\n---\nVALUE=image\nPATH=/image-only-bin\n", 0o600)
			generator := filepath.Join(dir, "generate.sh")
			writeTestFile(t, generator, "set -eu\n"+string(script[start:end])+"\nwrite_oci_start \"$1\" \"$2\"\n", 0o755)
			if out, err := exec.Command("bash", generator, root, config).CombinedOutput(); err != nil {
				t.Fatalf("generate: %v %s", err, out)
			}
			launcher := filepath.Join(root, "usr/local/lib/naoki/oci-start.sh")
			contents, err := os.ReadFile(launcher)
			if err != nil {
				t.Fatal(err)
			}
			envPath := filepath.Join(dir, "runtime.env")
			writeTestFile(t, envPath, "VALUE='boot'\n", 0o600)
			if scenario == "ready" {
				writeTestFile(t, envPath+".ready", "", 0o600)
			}
			trace := filepath.Join(dir, "polls")
			sleeper := filepath.Join(dir, "sleep")
			stub := "#!/bin/sh\nprintf x >>" + shellQuote(trace) + "\n"
			if scenario == "delayed" {
				stub += "touch " + shellQuote(envPath+".ready") + "\n"
			}
			writeTestFile(t, sleeper, stub, 0o755)
			contents = bytes.ReplaceAll(contents, []byte("/run/naoki/runtime.env"), []byte(envPath))
			contents = bytes.ReplaceAll(contents, []byte("sleep 1"), []byte(shellQuote(sleeper)))
			console := filepath.Join(dir, "console")
			contents = bytes.ReplaceAll(contents, []byte("/dev/console"), []byte(console))
			writeTestFile(t, launcher, string(contents), 0o755)
			out, err := exec.Command("sh", launcher).CombinedOutput()
			polls, _ := os.ReadFile(trace)
			if scenario == "timeout" {
				if err == nil || !strings.Contains(string(out), "timed out after 300s") || len(polls) != 300 {
					t.Fatalf("timeout: %v %s polls=%d", err, out, len(polls))
				}
				message, err := os.ReadFile(console)
				if err != nil || !strings.Contains(string(message), "waiting for boot environment") {
					t.Fatal("console diagnostic missing")
				}
			} else {
				if err != nil || string(out) != "boot" {
					t.Fatalf("launch: %v %s", err, out)
				}
				want := 0
				if scenario == "delayed" {
					want = 1
				}
				if len(polls) != want {
					t.Fatalf("polls=%d want=%d", len(polls), want)
				}
			}
		})
	}
}
