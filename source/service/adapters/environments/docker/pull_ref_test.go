package docker

import "testing"

func TestResolvePullRef_QualifiesDigest(t *testing.T) {
	got := ResolvePullRef("127.0.0.1:11032", "naoki/naoki-build", "sha256:abc")
	want := "127.0.0.1:11032/naoki/naoki-build@sha256:abc"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestResolvePullRef_MissingHostOrRepo(t *testing.T) {
	digest := "sha256:abc"
	if ResolvePullRef("", "naoki/naoki-build", digest) != digest {
		t.Fatal("expected digest passthrough without host")
	}
	if ResolvePullRef("127.0.0.1:11032", "", digest) != digest {
		t.Fatal("expected digest passthrough without repo")
	}
}

func TestResolvePullRef_AlreadyQualified(t *testing.T) {
	qualified := "127.0.0.1:11032/custom/repo@sha256:abc"
	if ResolvePullRef("127.0.0.1:11032", "naoki/naoki-build", qualified) != qualified {
		t.Fatal("expected qualified ref unchanged")
	}
}

func TestResolvePullRef_TagBasedRef(t *testing.T) {
	tag := "127.0.0.1:11032/naoki/naoki-build:latest"
	if ResolvePullRef("127.0.0.1:11032", "naoki/naoki-build", tag) != tag {
		t.Fatal("expected tag ref unchanged")
	}
}
