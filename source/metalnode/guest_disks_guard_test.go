package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Complement the runtime boot guard: a direct syscall or exec bypass must not
// quietly evade the injectable disk runner. Network-only execs remain allowed.
func TestGuestDiskToolsCannotBypassRunner(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		tree, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(tree, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			object, ok := selector.X.(*ast.Ident)
			if !ok {
				return true
			}
			if (object.Name == "unix" || object.Name == "syscall") && selector.Sel.Name == "Mount" {
				t.Errorf("host mount syscall in %s", name)
			}
			if object.Name != "exec" || (selector.Sel.Name != "Command" && selector.Sel.Name != "CommandContext") {
				return true
			}
			for _, arg := range call.Args {
				literal, ok := arg.(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					continue
				}
				value, err := strconv.Unquote(literal.Value)
				if err != nil {
					t.Fatal(err)
				}
				for _, forbidden := range []string{"mkfs", "mke2fs", "e2fsck", "fsck", "resize2fs", "debugfs", "mount", "losetup", "tar", "rsync", "du", "rootfs-apply"} {
					if strings.HasPrefix(filepath.Base(value), forbidden) {
						t.Errorf("%s bypasses disk runner in %s", value, name)
					}
				}
			}
			return true
		})
	}
}

// New-path entrypoints must not acquire a layer through constructors that sniff
// compression, or fall back to any legacy disk parser/helper pipeline.
func TestGuestImagePathIsOpaqueOnHost(t *testing.T) {
	for _, name := range []string{"guest_image_import.go", "guest_image_export.go"} {
		tree, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(tree, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			method := ""
			switch fn := call.Fun.(type) {
			case *ast.SelectorExpr:
				method = fn.Sel.Name
			case *ast.Ident:
				method = fn.Name
			}
			for _, forbidden := range []string{"Uncompressed", "Extract", "LayerFromFile", "ConfigFile", "cacheOCIImage", "buildGuestTemplate", "checkBuildDisks", "exportRootfsToOCI", "diskExportRootfs", "runScript", "runScriptWithEnv", "prepareRootfs", "createEmptyExt4", "Mount"} {
				if method == forbidden {
					t.Errorf("forbidden host image operation %s in %s", method, name)
				}
			}
			return true
		})
		for _, imp := range tree.Imports {
			imported, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			if imported == "archive/tar" || imported == "github.com/klauspost/compress/zstd" {
				t.Errorf("host image parser in %s", name)
			}
		}
	}
}
