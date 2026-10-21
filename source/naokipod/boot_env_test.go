package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"naokiagents/services/ecosystem"
)

func testBootEnvStore(t *testing.T) *bootEnvStore {
	t.Helper()
	store := &bootEnvStore{dir: t.TempDir(), prepare: func(string) error { return nil }}
	old := guestBootEnv
	guestBootEnv = store
	t.Cleanup(func() { guestBootEnv = old })
	return store
}

func putTestBootEnv(t *testing.T, store *bootEnvStore, env map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(env)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	store.serveHTTP(w, httptest.NewRequest(http.MethodPut, "/boot-env", bytes.NewReader(body)))
	return w
}

func TestBootEnvPUTAndLiteralShellRoundTrip(t *testing.T) {
	store := testBootEnvStore(t)
	marker := filepath.Join(store.dir, "executed")
	env := map[string]string{
		"VALUE": "'quotes' $(touch " + marker + ") `touch " + marker + "` $HOME \\ \nnew\nline\n",
		"EMPTY": "", "_NAME2": "two",
	}
	for _, values := range []map[string]string{env, env, {"REPLACED": "yes"}, {}} {
		w := putTestBootEnv(t, store, values)
		if w.Code != http.StatusNoContent {
			t.Fatalf("PUT: %d %s", w.Code, w.Body.String())
		}
		for _, name := range []string{"runtime.env", "runtime.env.ready"} {
			info, err := os.Stat(filepath.Join(store.dir, name))
			if err != nil {
				t.Fatal(err)
			}
			if info.Mode().Perm() != 0o600 {
				t.Fatalf("%s mode=%o", name, info.Mode().Perm())
			}
		}
		// Recreate the store to prove reads depend on the file, not a process cache.
		readStore := &bootEnvStore{dir: store.dir}
		got, err := readStore.merge(nil)
		if err != nil || !reflect.DeepEqual(got, values) {
			t.Fatalf("readback: %v, %v", got, err)
		}
		for key, value := range values {
			cmd := exec.Command("sh", "-c", "set -a; . \"$1\"; set +a; printenv \"$2\"", "sh", filepath.Join(store.dir, "runtime.env"), key)
			out, err := cmd.Output()
			if err != nil || string(out) != value+"\n" {
				t.Fatalf("shell roundtrip %s: %q %v", key, out, err)
			}
		}
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("value executed as shell")
	}
	entries, err := os.ReadDir(store.dir)
	if err != nil || len(entries) != 2 {
		t.Fatalf("temporary files retained: %v %v", entries, err)
	}
}

func TestBootEnvRejectsInvalidInputWithoutWriting(t *testing.T) {
	for _, env := range []map[string]string{
		{"BAD-NAME": "private"}, {"1BAD": "private"}, {"": "private"}, {"A\x00B": "private"}, {"A": "private\x00value"}, nil,
	} {
		store := testBootEnvStore(t)
		w := putTestBootEnv(t, store, env)
		if w.Code != http.StatusBadRequest || strings.Contains(w.Body.String(), "private") {
			t.Fatalf("response: %d %s", w.Code, w.Body.String())
		}
		if entries, _ := os.ReadDir(store.dir); len(entries) != 0 {
			t.Fatal("invalid input wrote files")
		}
	}
	for _, body := range []string{`[]`, `{"A": 1}`, `{"A":"private"} {}`} {
		store := testBootEnvStore(t)
		w := httptest.NewRecorder()
		store.serveHTTP(w, httptest.NewRequest(http.MethodPut, "/boot-env", strings.NewReader(body)))
		if w.Code != http.StatusBadRequest {
			t.Fatalf("accepted %s", body)
		}
	}
}

func TestBootEnvRequiresTmpfsBeforeWriting(t *testing.T) {
	store := testBootEnvStore(t)
	store.prepare = func(string) error { return errors.New("mount denied") }
	w := putTestBootEnv(t, store, map[string]string{"VALUE": "secret"})
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d", w.Code)
	}
	if entries, _ := os.ReadDir(store.dir); len(entries) != 0 {
		t.Fatal("wrote without tmpfs")
	}
}

func TestExecUsesBootEnvWithRequestOverrides(t *testing.T) {
	store := testBootEnvStore(t)
	if w := putTestBootEnv(t, store, map[string]string{"VALUE": "boot", "BOOT_ONLY": "retained"}); w.Code != http.StatusNoContent {
		t.Fatal(w.Body.String())
	}
	for _, overrides := range []map[string]string{nil, {"VALUE": "request"}} {
		req := ecosystem.WirePodExecRequest{Argv: []string{"/bin/sh", "-c", `printf '%s:%s' "$VALUE" "$BOOT_ONLY"`}, Env: overrides}
		raw, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		handleExec(w, httptest.NewRequest(http.MethodPost, "/exec", bytes.NewReader(raw)))
		var result ecosystem.WireExecResult
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatalf("exec: %d %s", w.Code, w.Body.String())
		}
		want := "boot:retained"
		if overrides != nil {
			want = "request:retained"
		}
		if result.ExitCode != 0 || result.Stdout != want {
			t.Fatalf("result=%+v", result)
		}
	}
	// PTY uses this same merge before choosing its shell and starting the session.
	env, err := bootCommandEnviron(map[string]string{"VALUE": "terminal"})
	if err != nil {
		t.Fatal(err)
	}
	lookup := environLookup(env)
	if lookup("VALUE") != "terminal" || lookup("BOOT_ONLY") != "retained" {
		t.Fatal("terminal merge lost boot env or override")
	}
}
