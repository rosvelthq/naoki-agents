package codebuild

import "testing"

func TestRepositoryNamePreservesNamespacedECRPath(t *testing.T) {
	got, err := repositoryName(
		"111111111111.dkr.ecr.us-east-1.amazonaws.com/naoki-dev/environments",
	)
	if err != nil {
		t.Fatalf("repositoryName: %v", err)
	}
	if got != "naoki-dev/environments" {
		t.Fatalf("repositoryName = %q, want %q", got, "naoki-dev/environments")
	}
}

func TestRepositoryNameAcceptsHTTPSURL(t *testing.T) {
	got, err := repositoryName(
		"https://111111111111.dkr.ecr.us-east-1.amazonaws.com/naoki-dev/environments/",
	)
	if err != nil {
		t.Fatalf("repositoryName: %v", err)
	}
	if got != "naoki-dev/environments" {
		t.Fatalf("repositoryName = %q, want %q", got, "naoki-dev/environments")
	}
}

func TestRepositoryNameRejectsMissingPath(t *testing.T) {
	if _, err := repositoryName("111111111111.dkr.ecr.us-east-1.amazonaws.com"); err == nil {
		t.Fatal("repositoryName should reject a URL without a repository path")
	}
}
