package env_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"naokiagents/service/presentation/service/internal/bootstrap/env"
)

func TestGetBytes_UnsetUsesDefault(t *testing.T) {
	t.Setenv("NAOKI_TEST_BYTES", "")

	got, err := env.GetBytes("NAOKI_TEST_BYTES").BytesDefault([]byte("fallback"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "fallback" {
		t.Fatalf("got %q", got)
	}
}

func TestGetBytes_InlineLiteral(t *testing.T) {
	// Opaque fixture bytes (not PEM armor — check-secrets scans tracked sources).
	payload := "inline-secret-bytes\nline-two\n"
	t.Setenv("NAOKI_TEST_BYTES", payload)

	got, err := env.GetBytes("NAOKI_TEST_BYTES").BytesDefault(nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != payload {
		t.Fatalf("got %q", got)
	}
}

func TestGetBytes_FilePrefix(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "secret.bin")
	want := []byte("file-secret-bytes\n")
	if err := os.WriteFile(path, want, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NAOKI_TEST_BYTES", "file:"+path)

	got, err := env.GetBytes("NAOKI_TEST_BYTES").BytesDefault(nil)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("got %q", got)
	}
}

func TestGetBytes_FilePrefixMissing(t *testing.T) {
	t.Setenv("NAOKI_TEST_BYTES", "file:/no/such/naoki-key.pem")

	_, err := env.GetBytes("NAOKI_TEST_BYTES").BytesDefault(nil)
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "NAOKI_TEST_BYTES") {
		t.Fatalf("error = %v", err)
	}
}

func TestGetBytes_FilePrefixEmptyPath(t *testing.T) {
	t.Setenv("NAOKI_TEST_BYTES", "file:")

	_, err := env.GetBytes("NAOKI_TEST_BYTES").BytesDefault(nil)
	if err == nil {
		t.Fatal("expected error")
	}
}
