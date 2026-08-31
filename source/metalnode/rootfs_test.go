package main

import (
	"os"
	"path/filepath"
	"testing"
)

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
