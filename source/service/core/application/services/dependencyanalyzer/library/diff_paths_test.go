package library_test

import (
	"testing"

	"naokiagents/service/core/application/services/dependencyanalyzer/library"
)

func TestPathsFromUnifiedDiff(t *testing.T) {
	diff := `diff --git a/internal/a.go b/internal/a.go
index 111..222 100644
--- a/internal/a.go
+++ b/internal/a.go
@@ -1 +1 @@
-old
+new
diff --git a/pkg/b.go b/pkg/b.go
index 333..444 100644
--- a/pkg/b.go
+++ b/pkg/b.go
`
	paths := library.PathsFromUnifiedDiff(diff)
	if len(paths) != 2 {
		t.Fatalf("paths = %v, want 2", paths)
	}
	if paths[0] != "internal/a.go" || paths[1] != "pkg/b.go" {
		t.Fatalf("paths = %v", paths)
	}
}

func TestSupplementCandidatesFromCorpus(t *testing.T) {
	corpus := "Update internal/auth middleware"
	peer := []string{"internal/auth/session.go", "pkg/other/main.go"}
	got := library.SupplementCandidatesFromCorpus(corpus, peer)
	if len(got) != 1 || got[0] != "internal/auth/session.go" {
		t.Fatalf("got = %v", got)
	}
}
