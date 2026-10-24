package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"testing"

	"naokiagents/services/ecosystem"
)

func TestOwnersStartupAPIOrderingHolds(t *testing.T) {
	// Structural guard, not a mock daemon boot: runServe calls log.Fatal and
	// privileged startup commands, and exposes no injectable listener seam.
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "main.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	positions := map[string]token.Pos{}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "runServe" {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			switch fun := call.Fun.(type) {
			case *ast.SelectorExpr:
				positions[fun.Sel.Name] = call.Pos()
			case *ast.Ident:
				positions[fun.Name] = call.Pos()
			}
			return true
		})
	}
	order := []string{"ensureDockerConfigHome", "acquireServeLock", "reconcileRuntime", "restoreImageBuilds", "expireImageBuildsLoop", "ListenAndServe"}
	var previous token.Pos
	for _, name := range order {
		if positions[name] == token.NoPos || positions[name] <= previous {
			t.Fatalf("startup ordering changed at %s", name)
		}
		previous = positions[name]
	}
	t.Log("holds: source ordering puts reconciliation and build restoration before expiry loop and API listening; TTL callbacks are a separate finding")
}

func TestOwnersEnvironmentInitializedHomeHolds(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DOCKER_CONFIG", "")
	want := os.Getenv("HOME")
	ensureDockerConfigHome(func() (string, error) {
		t.Error("runtime fallback should not look up or mutate initialized HOME")
		return "/unexpected", nil
	})
	if os.Getenv("HOME") != want {
		t.Fatal("runtime fallback changed initialized HOME")
	}
	t.Log("holds: after successful startup HOME initialization, OCI fallbacks are no-ops; disk-worker mutations are in a separate CLI process")
}

func TestOwnersAdmissionReservationsAndStatfsHolds(t *testing.T) {
	ownersSandbox(t)
	s := limitsServer()
	t.Setenv("NAOKI_NODE_MAX_VMS", "1")
	one, two := &project{vms: map[string]*vm{}}, &project{vms: map[string]*vm{}}
	units := []ecosystem.WireUnitSpec{{Name: "api", Memory: 1 << 30}}
	if err := s.reserveResources(one, units); err != nil {
		t.Fatal(err)
	}
	if err := s.reserveResources(two, units); err == nil {
		t.Fatal("second reservation ignored the first")
	}
	s.releaseResources(one)
	// vmResources' allocation summary is not added to statfs a second time.
	path := filepath.Join(dataDir, "pending", "template.ext4")
	ownersWrite(t, path, "already physically counted")
	s.imageBuilds["build"] = &pendingImageBuild{ext4Path: path, diskBytes: 60}
	s.statFilesystem = func(string) (nodeFilesystem, error) {
		return nodeFilesystem{total: 100, free: 40, inodes: 100, freeInodes: 100}, nil
	}
	s.mu.Lock()
	err := s.checkResourcesLocked(resourceCommitment{disk: 10})
	s.mu.Unlock()
	if err != nil {
		t.Fatal("pending physical bytes were counted twice", err)
	}
	t.Log("holds: reservations serialize admission in one server; statfs owns physical usage, separate allocated-block totals are not added again")
}

func TestOwnersServeLockAndOCIBlobLeaseHolds(t *testing.T) {
	ownersSandbox(t)
	one, err := acquireServeLock()
	if err != nil {
		t.Fatal(err)
	}
	defer one.Close()
	if two, err := acquireServeLock(); err == nil {
		two.Close()
		t.Fatal("same state path admitted a second serve")
	}
	cache := t.TempDir()
	hash := "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	path := filepath.Join(cache, hash)
	ownersWrite(t, path, "blob")
	release, err := lockOCILayers(cache, map[string]struct{}{hash: {}})
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if removed, err := removeOCICacheEntry(cache, path); err != nil || removed {
		t.Fatalf("active blob eviction: removed=%v err=%v", removed, err)
	}
	t.Log("holds: same-path serve flock excludes peers; OCI shared blob lease excludes exclusive eviction")
}
