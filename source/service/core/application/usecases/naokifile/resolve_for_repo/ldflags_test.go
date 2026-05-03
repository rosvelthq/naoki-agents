package resolve_for_repo

import "testing"

func TestDevSkipRepoBlob_ldflags(t *testing.T) {
	if DevSkipRepoBlob == "" {
		t.Skip("run with: go test -ldflags '-X naokiagents/service/core/application/usecases/naokifile/resolve_for_repo.DevSkipRepoBlob=1'")
	}
	if DevSkipRepoBlob != "1" {
		t.Fatalf("unexpected DevSkipRepoBlob=%q", DevSkipRepoBlob)
	}
}
