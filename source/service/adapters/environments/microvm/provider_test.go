package microvm

import (
	"context"
	"testing"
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
	_, err = provider.ExecContainer(context.Background(), "bad-ref", []string{"echo"}, "/")
	if err == nil {
		t.Fatal("expected error")
	}
}
