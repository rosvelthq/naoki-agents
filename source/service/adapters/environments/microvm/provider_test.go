package microvm

import (
	"context"
	"testing"

	ecosystemwire "naokiagents/services/ecosystem"
)

func TestParseContainerRef(t *testing.T) {
	t.Parallel()
	projectID, name, err := parseContainerRef("4cacb56b-ddb3-42f9-a624-636cd01d45ff:api")
	if err != nil {
		t.Fatal(err)
	}
	if projectID != "4cacb56b-ddb3-42f9-a624-636cd01d45ff" || name != "api" {
		t.Fatalf("got %q:%q", projectID, name)
	}
}

func TestPublishedHostPort(t *testing.T) {
	t.Parallel()
	host, port, ok := publishedHostPort(ecosystemwire.WireUnit{
		PublishedHost:  "127.0.0.1",
		ContainerPorts: []int{3000, 8080},
		PublishedPorts: []int{18001, 18002},
	}, 8080)
	if !ok || host != "127.0.0.1" || port != 18002 {
		t.Fatalf("got %q:%d ok=%v", host, port, ok)
	}
}

func TestResolvePullRef_QualifiesDigest(t *testing.T) {
	t.Parallel()
	got := resolvePullRef("127.0.0.1:11032", "naoki/dev/naoki-build", "sha256:abc")
	want := "127.0.0.1:11032/naoki/dev/naoki-build@sha256:abc"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if resolvePullRef("", "naoki/dev/naoki-build", "sha256:abc") != "sha256:abc" {
		t.Fatal("expected passthrough without host")
	}
	qualified := "127.0.0.1:11032/naoki/dev/naoki-build@sha256:abc"
	if resolvePullRef("127.0.0.1:11032", "naoki/dev/naoki-build", qualified) != qualified {
		t.Fatal("expected qualified ref unchanged")
	}
}

func TestParseContainerRef_Invalid(t *testing.T) {
	t.Parallel()
	if _, _, err := parseContainerRef("no-colon"); err == nil {
		t.Fatal("expected error")
	}
}

func TestExecContainer_InvalidRef(t *testing.T) {
	t.Parallel()
	provider, err := NewProvider(Config{NodeURL: "http://127.0.0.1:8090"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = provider.Exec(context.Background(), "bad-ref", []string{"echo"}, "/")
	if err == nil {
		t.Fatal("expected error")
	}
}
