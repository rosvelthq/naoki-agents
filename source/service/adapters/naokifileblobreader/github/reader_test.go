package github

import (
	"context"
	"errors"
	"testing"

	"naokiagents/service/core/domain/vcs"
	"naokiagents/service/core/ports/output"
)

func TestReader_Get_NAOKI_SKIP_REPO_BLOB(t *testing.T) {
	t.Setenv("NAOKI_SKIP_REPO_BLOB", "1")
	r := NewReader(nil)
	_, err := r.Get(context.Background(), vcs.Repository{InstallationRID: "1", FullName: "o/r"})
	if !errors.Is(err, output.ErrNaokifileBlobNotFound) {
		t.Fatalf("got %v want ErrNaokifileBlobNotFound", err)
	}
}
