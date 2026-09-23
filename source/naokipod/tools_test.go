package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"naokiagents/services/ecosystem"
	"time"
)

func TestListDirTool_TOONAndGitignore(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "package.json"), "{}")
	mustWrite(t, filepath.Join(dir, "TODO.md"), "x")
	mustMkdir(t, filepath.Join(dir, "src"))
	mustWrite(t, filepath.Join(dir, "src", "index.ts"), "")
	mustMkdir(t, filepath.Join(dir, "node_modules"))
	mustWrite(t, filepath.Join(dir, "node_modules", "x"), "")
	mustWrite(t, filepath.Join(dir, ".gitignore"), "node_modules/\nTODO.md\n")
	run(t, dir, "git", "init")
	run(t, dir, "git", "config", "user.email", "t@t")
	run(t, dir, "git", "config", "user.name", "t")
	run(t, dir, "git", "add", ".gitignore")
	run(t, dir, "git", "commit", "-m", "init")

	res := postListDir(t, map[string]any{
		"path":           dir,
		"omitted_fields": []string{"path", "reason"},
	})
	if !res.OK {
		t.Fatalf("ok=false error=%q", res.Error)
	}
	if !strings.Contains(res.Content, "package.json") || !strings.Contains(res.Content, "src/") {
		t.Fatalf("content=%s", res.Content)
	}
	if !strings.Contains(res.Content, "gitignored") {
		t.Fatalf("expected omitted gitignored:\n%s", res.Content)
	}
	if !strings.Contains(res.Content, "chunk{offset,limit,has_more,child_limit}:") {
		t.Fatalf("expected chunk meta:\n%s", res.Content)
	}
	if !strings.Contains(res.Content, "listed[") || !strings.Contains(res.Content, "{path}:") {
		t.Fatalf("default fields should be path-only:\n%s", res.Content)
	}
}

func TestListDirTool_NoGitStillWorks(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "a.txt"), "1")
	mustMkdir(t, filepath.Join(dir, ".git"))

	res := postListDir(t, map[string]any{
		"path":           dir,
		"omitted_fields": []string{"path", "reason"},
	})
	if !res.OK || !strings.Contains(res.Content, "a.txt") {
		t.Fatalf("%+v", res)
	}
	if !strings.Contains(res.Content, "vcs") {
		t.Fatalf("expected .git omitted as vcs:\n%s", res.Content)
	}
}

func TestListDir_EmptyDir(t *testing.T) {
	dir := t.TempDir()
	res := postListDir(t, map[string]any{"path": dir})
	if !res.OK || !strings.Contains(res.Content, "listed[0,]{path}:") {
		t.Fatalf("%+v", res)
	}
}

func TestListDir_PathIsFile(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "f.txt")
	mustWrite(t, f, "x")
	res := postListDir(t, map[string]any{"path": f})
	if res.OK || !strings.Contains(res.Error, "not a directory") {
		t.Fatalf("%+v", res)
	}
}

func TestListDir_RelativePathRejected(t *testing.T) {
	res := postListDir(t, map[string]any{"path": "relative"})
	if res.OK || !strings.Contains(res.Error, "absolute") {
		t.Fatalf("%+v", res)
	}
}

func TestListDir_MissingPath(t *testing.T) {
	dir := t.TempDir()
	res := postListDir(t, map[string]any{"path": filepath.Join(dir, "nope")})
	if res.OK {
		t.Fatalf("expected error, got %+v", res)
	}
}

func TestListDir_DepthTwoExpandsPagedChildrenOnly(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a", "b", "c"} {
		mustMkdir(t, filepath.Join(dir, name))
		mustWrite(t, filepath.Join(dir, name, "inner.txt"), "1")
	}
	mustWrite(t, filepath.Join(dir, "root.txt"), "1")

	res := postListDir(t, map[string]any{"path": dir, "depth": 2, "limit": 2, "offset": 0})
	if !res.OK {
		t.Fatal(res.Error)
	}
	if !strings.Contains(res.Content, "a/") || !strings.Contains(res.Content, "a/inner.txt") {
		t.Fatalf("expected a expanded:\n%s", res.Content)
	}
	if !strings.Contains(res.Content, "b/") || !strings.Contains(res.Content, "b/inner.txt") {
		t.Fatalf("expected b expanded:\n%s", res.Content)
	}
	if strings.Contains(res.Content, "c/") || strings.Contains(res.Content, "c/inner.txt") {
		t.Fatalf("c must be on next page, not listed:\n%s", res.Content)
	}
	if !strings.Contains(res.Content, "0,2,true,5") {
		t.Fatalf("expected has_more on base page:\n%s", res.Content)
	}
}

func TestListDir_LimitDoesNotPageNestedEntries(t *testing.T) {
	dir := t.TempDir()
	mustMkdir(t, filepath.Join(dir, "pkg"))
	for _, name := range []string{"fa.go", "fb.go", "fc.go", "fd.go", "fe.go"} {
		mustWrite(t, filepath.Join(dir, "pkg", name), "")
	}
	res := postListDir(t, map[string]any{"path": dir, "depth": 2, "limit": 1, "offset": 0, "child_limit": 50})
	if !res.OK {
		t.Fatal(res.Error)
	}
	nested := 0
	for _, line := range strings.Split(res.Content, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "pkg/f") {
			nested++
		}
	}
	if nested != 5 {
		t.Fatalf("base limit must not truncate nested listing, got %d nested:\n%s", nested, res.Content)
	}
	if !strings.Contains(res.Content, "0,1,false,50") {
		t.Fatalf("chunk meta:\n%s", res.Content)
	}
}

func TestListDir_ChildLimitCapsNestedUsesChildCount(t *testing.T) {
	dir := t.TempDir()
	mustMkdir(t, filepath.Join(dir, "pkg"))
	for _, name := range []string{"a.go", "b.go", "c.go", "d.go", "e.go"} {
		mustWrite(t, filepath.Join(dir, "pkg", name), "")
	}
	res := postListDir(t, map[string]any{
		"path": dir, "depth": 2, "child_limit": 2,
		"fields":         []string{"path", "kind", "child_count"},
		"omitted_fields": []string{"path", "reason"},
	})
	if !res.OK {
		t.Fatal(res.Error)
	}
	nested := 0
	for _, line := range strings.Split(res.Content, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "pkg/") && strings.Contains(trim, ".go,file,") {
			nested++
		}
	}
	if nested != 2 {
		t.Fatalf("expected 2 nested files, got %d:\n%s", nested, res.Content)
	}
	if strings.Contains(res.Content, "omitted[") && strings.Contains(res.Content, ",child_limit") {
		t.Fatalf("must not put child_limit in omitted:\n%s", res.Content)
	}
	if !strings.Contains(res.Content, "pkg/,dir,5") {
		t.Fatalf("expected child_count=5 on pkg/:\n%s", res.Content)
	}
}

func TestListDir_FullFields(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "a.txt"), "")
	mustMkdir(t, filepath.Join(dir, "src"))
	res := postListDir(t, map[string]any{
		"path":           dir,
		"fields":         []string{"path", "kind", "child_count"},
		"omitted_fields": []string{"path", "reason"},
	})
	if !res.OK {
		t.Fatal(res.Error)
	}
	if !strings.Contains(res.Content, "listed[2,]{path,kind,child_count}:") {
		t.Fatalf("expected full columns:\n%s", res.Content)
	}
	if !strings.Contains(res.Content, "a.txt,file,0") || !strings.Contains(res.Content, "src/,dir,0") {
		t.Fatalf("expected kind/child_count values:\n%s", res.Content)
	}
}

func TestListDir_KindsDirTree(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "a.txt"), "")
	mustMkdir(t, filepath.Join(dir, "src"))
	mustMkdir(t, filepath.Join(dir, "src", "lib"))
	mustWrite(t, filepath.Join(dir, "src", "x.go"), "")
	res := postListDir(t, map[string]any{
		"path": dir, "depth": 2, "kinds": []string{"dir"},
		"fields": []string{"path", "kind"},
	})
	if !res.OK {
		t.Fatal(res.Error)
	}
	if !strings.Contains(res.Content, "src/,dir") || !strings.Contains(res.Content, "src/lib/,dir") {
		t.Fatalf("expected dir tree:\n%s", res.Content)
	}
	if strings.Contains(res.Content, "a.txt") || strings.Contains(res.Content, "x.go") {
		t.Fatalf("files must be filtered by kinds:\n%s", res.Content)
	}
}

func TestListDir_PatternFiltersBeforeChunk(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "keep.go"), "")
	mustWrite(t, filepath.Join(dir, "skip.txt"), "")
	mustMkdir(t, filepath.Join(dir, "keep_dir"))
	res := postListDir(t, map[string]any{
		"path": dir, "pattern": `\.go$|keep_dir`,
		"fields": []string{"path", "kind"},
	})
	if !res.OK {
		t.Fatal(res.Error)
	}
	if !strings.Contains(res.Content, "keep.go,file") || !strings.Contains(res.Content, "keep_dir/,dir") {
		t.Fatalf("expected pattern matches:\n%s", res.Content)
	}
	if strings.Contains(res.Content, "skip.txt") {
		t.Fatalf("skip.txt should be filtered:\n%s", res.Content)
	}
}

func TestListDir_SortMtimeNewestFirst(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "old.txt")
	newf := filepath.Join(dir, "new.txt")
	mustWrite(t, old, "1")
	mustWrite(t, newf, "2")
	past := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	res := postListDir(t, map[string]any{"path": dir, "sort": "mtime"})
	if !res.OK {
		t.Fatal(res.Error)
	}
	idxNew := strings.Index(res.Content, "new.txt")
	idxOld := strings.Index(res.Content, "old.txt")
	if idxNew < 0 || idxOld < 0 || idxNew > idxOld {
		t.Fatalf("mtime sort should list new before old:\n%s", res.Content)
	}
}

func TestListDir_OffsetBaseOnly(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "a.txt"), "")
	mustWrite(t, filepath.Join(dir, "b.txt"), "")
	mustWrite(t, filepath.Join(dir, "c.txt"), "")
	res := postListDir(t, map[string]any{"path": dir, "limit": 1, "offset": 1})
	if !res.OK {
		t.Fatal(res.Error)
	}
	if !strings.Contains(res.Content, "b.txt") {
		t.Fatalf("offset=1 should yield b.txt:\n%s", res.Content)
	}
	if strings.Contains(res.Content, "a.txt") || strings.Contains(res.Content, "c.txt") {
		t.Fatalf("only b.txt expected:\n%s", res.Content)
	}
	if !strings.Contains(res.Content, "1,1,true,5") {
		t.Fatalf("chunk meta:\n%s", res.Content)
	}
}

func TestListDir_CommaInNameQuoted(t *testing.T) {
	dir := t.TempDir()
	mustWrite(t, filepath.Join(dir, "a,b.txt"), "")
	res := postListDir(t, map[string]any{"path": dir})
	if !res.OK || !strings.Contains(res.Content, `"a,b.txt"`) {
		t.Fatalf("%+v", res)
	}
}

func TestListDir_SymlinkIgnoredOutsideRepo(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	mustWrite(t, filepath.Join(outside, "secret.txt"), "x")
	mustWrite(t, filepath.Join(dir, ".gitignore"), ".context\n")
	if err := os.Symlink(outside, filepath.Join(dir, ".context")); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(dir, "ok.txt"), "1")
	run(t, dir, "git", "init")
	run(t, dir, "git", "config", "user.email", "t@t")
	run(t, dir, "git", "config", "user.name", "t")
	run(t, dir, "git", "add", ".gitignore")
	run(t, dir, "git", "commit", "-m", "init")

	res := postListDir(t, map[string]any{
		"path":           dir,
		"depth":          2,
		"omitted_fields": []string{"path", "reason"},
	})
	if !res.OK {
		t.Fatal(res.Error)
	}
	if !strings.Contains(res.Content, ".context") || !strings.Contains(res.Content, "gitignored") {
		t.Fatalf("expected .context omitted as gitignored:\n%s", res.Content)
	}
	if strings.Contains(res.Content, "secret.txt") {
		t.Fatalf("must not descend into ignored symlink target:\n%s", res.Content)
	}
	if !strings.Contains(res.Content, "ok.txt") {
		t.Fatalf("expected ok.txt listed:\n%s", res.Content)
	}
}

func TestListDir_NoDescendIntoSymlinkDir(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	mustWrite(t, filepath.Join(outside, "secret.txt"), "x")
	if err := os.Symlink(outside, filepath.Join(dir, "linkdir")); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(dir, "ok.txt"), "1")

	res := postListDir(t, map[string]any{
		"path":   dir,
		"depth":  2,
		"fields": []string{"path", "kind"},
	})
	if !res.OK {
		t.Fatal(res.Error)
	}
	if !strings.Contains(res.Content, "linkdir/,dir") {
		t.Fatalf("expected symlink dir listed:\n%s", res.Content)
	}
	if strings.Contains(res.Content, "secret.txt") {
		t.Fatalf("must not descend into symlink dir:\n%s", res.Content)
	}
}

func TestListDir_BrokenSymlinkListed(t *testing.T) {
	dir := t.TempDir()
	if err := os.Symlink(filepath.Join(dir, "missing"), filepath.Join(dir, "broken")); err != nil {
		t.Fatal(err)
	}
	res := postListDir(t, map[string]any{"path": dir})
	if !res.OK || !strings.Contains(res.Content, "broken") {
		t.Fatalf("%+v", res)
	}
}

func TestTools_RunNotRegistered(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/tools/run", bytes.NewReader([]byte(`{}`)))
	rr := httptest.NewRecorder()
	handleTool(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("status=%d", rr.Code)
	}
}

func TestTools_Unknown(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/tools/nope", bytes.NewReader([]byte(`{}`)))
	rr := httptest.NewRecorder()
	handleTool(rr, req)
	if rr.Code != http.StatusNotFound {
		t.Fatalf("status=%d", rr.Code)
	}
}

func postListDir(t *testing.T, args map[string]any) ecosystem.ToolResult {
	t.Helper()
	body, _ := json.Marshal(args)
	req := httptest.NewRequest(http.MethodPost, "/tools/list_dir", bytes.NewReader(body))
	rr := httptest.NewRecorder()
	handleTool(rr, req)
	if rr.Code != http.StatusOK && rr.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	var res ecosystem.ToolResult
	if err := json.Unmarshal(rr.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	return res
}

func mustWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, dir string, name string, args ...string) {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s %v: %v: %s", name, args, err, out)
	}
}
