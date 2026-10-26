package wire

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Keep expectations tied to consumers, never to the set that happened to be
// registered: deriving roots from AddScoped would hide a deleted registration.
func TestGraphRootInventory(t *testing.T) {
	expected := map[string]bool{}
	for _, root := range expectedGraphRoots() {
		if expected[root.name] {
			t.Errorf("duplicate expected root %s", root.name)
		}
		expected[root.name] = true
	}
	consumed := map[string]bool{}
	visitGraphSource(t, "../../../../../adapters/httpapi/platform", func(file string, f *ast.File, imports map[string]string) {
		// This non-_test.go helper builds fake request scopes for adapter tests.
		if strings.Contains(filepath.ToSlash(file), "/internal/testorgscope/") {
			return
		}
		collectGraphRoots(f, imports, consumed)
	})
	visitGraphSource(t, ".", func(_ string, f *ast.File, imports map[string]string) {
		collectGraphRoots(f, imports, consumed)
	})
	visitGraphSource(t, "../mux.go", func(_ string, f *ast.File, imports map[string]string) {
		collectGraphRoots(f, imports, consumed)
	})
	for name := range consumed {
		if !expected[name] {
			t.Errorf("HTTP/worker root %s missing from expectedGraphRoots; add its feature gate", name)
		}
	}
	for name := range expected {
		if !consumed[name] {
			t.Errorf("expected root %s no longer has an HTTP/worker consumer; review the inventory", name)
		}
	}
}

func collectGraphRoots(f *ast.File, imports map[string]string, roots map[string]bool) {
	ast.Inspect(f, func(n ast.Node) bool {
		index, ok := n.(*ast.IndexExpr)
		if !ok {
			return true
		}
		// mux.go's memoryService[T] wraps di.Get[T] for optional singletons.
		if helper, ok := index.X.(*ast.Ident); ok && helper.Name == "memoryService" {
			if name := graphSourceType(index.Index, imports); name != "" {
				roots[name] = true
			}
			return true
		}
		sel, ok := index.X.(*ast.SelectorExpr)
		if !ok || (sel.Sel.Name != "Get" && sel.Sel.Name != "MustGet") {
			return true
		}
		pkg, ok := sel.X.(*ast.Ident)
		if !ok || imports[pkg.Name] != "naokiagents/service/infrastructure/di" {
			return true
		}
		if name := graphSourceType(index.Index, imports); name != "" {
			roots[name] = true
		}
		return true
	})
}

func graphSourceType(expr ast.Expr, imports map[string]string) string {
	if ptr, ok := expr.(*ast.StarExpr); ok {
		return "*" + graphSourceType(ptr.X, imports)
	}
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return ""
	} // generic helper's T, not a concrete root
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || imports[pkg.Name] == "" {
		return ""
	}
	return imports[pkg.Name] + "." + sel.Sel.Name
}

// Builder is public for composition, but production registrations must pass
// through the smoke-tracking wrappers. Check source instead of changing runtime
// behavior or relying on goxdi's private container representation.
func TestBootstrapRegistrationsUseSmokeTracking(t *testing.T) {
	visitGraphSource(t, "..", func(file string, f *ast.File, imports map[string]string) {
		wrapperFile := filepath.Clean(file) == filepath.FromSlash("../composition/app.go")
		if p := imports["."]; p == "naokiagents/service/infrastructure/di" || p == "github.com/MY-RV/goxdi" {
			t.Errorf("%s: dot-imported DI can bypass the smoke-tracking source check", file)
		}
		for _, decl := range f.Decls {
			name := "package initializer"
			fn, ok := decl.(*ast.FuncDecl)
			if ok {
				name = fn.Name.Name
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				// App's type declaration names *di.Builder; the methods below
				// own its lifecycle and the two tracking wrappers own additions.
				_, typeDeclaration := decl.(*ast.GenDecl)
				ownsBuilder := wrapperFile && (typeDeclaration || name == "Builder" || name == "Build" || name == "AddScoped" || name == "AddSingleton")
				if !ownsBuilder && (sel.Sel.Name == "Builder" || sel.Sel.Name == "builder") {
					t.Errorf("%s: %s accesses raw Builder; use composition.AddScoped/AddSingleton so SmokeResolve tracks registrations", file, name)
				}
				pkg, ok := sel.X.(*ast.Ident)
				if !ok {
					return true
				}
				p := imports[pkg.Name]
				if p != "naokiagents/service/infrastructure/di" && p != "github.com/MY-RV/goxdi" {
					return true
				}
				if sel.Sel.Name == "NewBuilder" && !(wrapperFile && name == "NewApp") {
					t.Errorf("%s: %s creates a raw Builder outside App", file, name)
				}
				if !strings.HasPrefix(sel.Sel.Name, "Add") {
					return true
				}
				if wrapperFile && sel.Sel.Name == name && (name == "AddScoped" || name == "AddSingleton") {
					return true
				}
				t.Errorf("%s: %s bypasses smoke tracking via %s.%s", file, name, pkg.Name, sel.Sel.Name)
				return true
			})
		}
	})
}

func visitGraphSource(t *testing.T, dir string, visit func(string, *ast.File, map[string]string)) {
	t.Helper()
	err := filepath.WalkDir(dir, func(file string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
		if err != nil {
			return err
		}
		imports := map[string]string{}
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			name := path.Base(p)
			if imp.Name != nil {
				name = imp.Name.Name
			}
			imports[name] = p
		}
		visit(file, f, imports)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
