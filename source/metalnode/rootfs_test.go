package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCloneRootfsIsPrivateAndInstallsOnlyCompleteCopies(t *testing.T) {
	for _, scenario := range []string{"copy", "fallback", "failure"} {
		t.Run(scenario, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "bin")
			cp := "#!/bin/sh\ncat \"$3\" > \"$4\"\n"
			if scenario != "copy" {
				cp = "#!/bin/sh\nprintf '%1000000s' x | tr ' ' x; printf last-line; exit 1\n"
			}
			writeTestFile(t, filepath.Join(bin, "cp"), cp, 0o755)
			t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
			template, dest := filepath.Join(dir, "template"), filepath.Join(dir, "rootfs.ext4")
			if scenario != "failure" {
				writeTestFile(t, template, "guest disk with boot variables", 0o644)
			}
			writeTestFile(t, dest, "previous disk", 0o644)
			err := cloneRootfsForVM(template, dest)
			got, readErr := os.ReadFile(dest)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if scenario == "failure" {
				if err == nil || len(err.Error()) > 9000 || !strings.Contains(err.Error(), "last-line") {
					t.Fatal("unbounded or missing clone diagnostic")
				}
				if string(got) != "previous disk" {
					t.Fatal("failed clone replaced the previous disk")
				}
			} else {
				if err != nil || string(got) != "guest disk with boot variables" {
					t.Fatalf("clone: %q, %v", got, err)
				}
				info, err := os.Stat(dest)
				if err != nil {
					t.Fatal(err)
				}
				if info.Mode().Perm() != 0o600 {
					t.Fatalf("guest disk permissions: %o", info.Mode().Perm())
				}
			}
			matches, err := filepath.Glob(filepath.Join(dir, ".rootfs-clone-*"))
			if err != nil || len(matches) != 0 {
				t.Fatalf("temporary clones left behind: %v, %v", matches, err)
			}
		})
	}
}

func TestDiskHelperDiagnosticsAreBounded(t *testing.T) {
	for _, helper := range []string{"mount", "umount", "e2fsck", "resize2fs", "runCmd"} {
		t.Run(helper, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "bin")
			for _, name := range []string{"mount", "umount", "e2fsck", "resize2fs", "runCmd"} {
				body := "#!/bin/sh\nexit 0\n"
				if name == "e2fsck" && helper == "resize2fs" {
					body = "#!/bin/sh\nexit 1\n" // repaired; resize must still run
				}
				if name == helper {
					body = "#!/bin/sh\nprintf '%1000000s' x | tr ' ' x; printf last-line >&2; exit 4\n"
				}
				writeTestFile(t, filepath.Join(bin, name), body, 0o755)
			}
			t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
			disk := filepath.Join(dir, "rootfs.ext4")
			writeTestFile(t, disk, "disk", 0o600)
			var err error
			switch helper {
			case "mount":
				err = injectVariables(disk, map[string]string{"VALUE": "test"})
			case "umount":
				// Check the raw helper result too: unmountWithRetry logs it.
				var out []byte
				out, err = umountCmd(dir)
				if err == nil || len(out) != 8<<10 || !strings.HasSuffix(string(out), "last-line") {
					t.Fatalf("unbounded unmount output: %d bytes", len(out))
				}
			case "runCmd":
				err = runCmd(context.Background(), "runCmd")
			default:
				err = growRootfs(disk, 1)
			}
			if err == nil || len(err.Error()) > 9000 {
				t.Fatal("unbounded or missing helper diagnostic")
			}
			if helper != "umount" && !strings.HasSuffix(err.Error(), "last-line") {
				t.Fatal("lost final diagnostic")
			}
		})
	}
}

func TestCloneRootfsForVM_DoesNotMutateTemplate(t *testing.T) {
	dir := t.TempDir()
	template := filepath.Join(dir, "template.ext4")
	dest := filepath.Join(dir, "vm", "rootfs.ext4")

	payload := []byte("pristine-rootfs-template")
	if err := os.WriteFile(template, payload, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := cloneRootfsForVM(template, dest); err != nil {
		t.Fatalf("cloneRootfsForVM: %v", err)
	}

	gotTemplate, err := os.ReadFile(template)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotTemplate) != string(payload) {
		t.Fatalf("template mutated: %q", gotTemplate)
	}

	gotDest, err := os.ReadFile(dest)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotDest) != string(payload) {
		t.Fatalf("dest mismatch: %q", gotDest)
	}

	// Mutate the VM disk; template must stay pristine.
	if err := os.WriteFile(dest, []byte("dirty-pod-writes"), 0o644); err != nil {
		t.Fatal(err)
	}
	gotTemplate, err = os.ReadFile(template)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotTemplate) != string(payload) {
		t.Fatalf("template mutated after Pod write: %q", gotTemplate)
	}

	// Second clone must still see the pristine template.
	dest2 := filepath.Join(dir, "vm2", "rootfs.ext4")
	if err := cloneRootfsForVM(template, dest2); err != nil {
		t.Fatalf("second clone: %v", err)
	}
	gotDest2, err := os.ReadFile(dest2)
	if err != nil {
		t.Fatal(err)
	}
	if string(gotDest2) != string(payload) {
		t.Fatalf("second clone not pristine: %q", gotDest2)
	}
}

func TestTemplateBaseNameDoesNotCollapseOCISeparators(t *testing.T) {
	a := templateBaseName("registry.example/team_api/web:latest")
	b := templateBaseName("registry.example/team/api/web:latest")
	if a == b {
		t.Fatalf("distinct OCI refs share cache key %q", a)
	}
}
