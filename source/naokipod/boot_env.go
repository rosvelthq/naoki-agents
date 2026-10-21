package main

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"naokiagents/services/ecosystem"
)

// Only the host can reach the production vsock control listener. Keep the store
// on tmpfs, independently of whether init successfully mounted /run.
var guestBootEnv = &bootEnvStore{dir: "/run/naoki", prepare: prepareBootEnvDir}

type bootEnvStore struct {
	mu      sync.Mutex
	dir     string
	prepare func(string) error
}

func (s *bootEnvStore) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var env map[string]string
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&env); err != nil || env == nil {
		http.Error(w, "boot environment must be a JSON map", http.StatusBadRequest)
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		http.Error(w, "unexpected boot environment data", http.StatusBadRequest)
		return
	}
	keys := make([]string, 0, len(env))
	for key := range env {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	contents, err := ecosystem.RuntimeEnvContents(keys, env)
	if err != nil {
		http.Error(w, "invalid boot environment", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.write(contents); err != nil {
		// Do not include request data or filesystem contents in diagnostics.
		http.Error(w, "cannot store boot environment on tmpfs", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *bootEnvStore) write(contents []byte) error {
	if err := s.prepare(s.dir); err != nil {
		return err
	}
	if err := s.replace("runtime.env", contents); err != nil {
		return err
	}
	return s.replace("runtime.env.ready", nil)
}

func (s *bootEnvStore) replace(name string, contents []byte) error {
	// CreateTemp is 0600 and inherits root ownership from nkpod. Preparation
	// refuses non-root production writes; rename never follows the final link.
	file, err := os.CreateTemp(s.dir, ".boot-env-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return err
	}
	if _, err := file.Write(contents); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(s.dir, name))
}

func (s *bootEnvStore) merge(overrides map[string]string) (map[string]string, error) {
	contents, err := os.ReadFile(filepath.Join(s.dir, "runtime.env"))
	if errors.Is(err, os.ErrNotExist) {
		return overrides, nil // Local development or a guest awaiting its first PUT.
	}
	if err != nil {
		return nil, err
	}
	env, err := ecosystem.ParseRuntimeEnv(contents)
	if err != nil {
		return nil, err
	}
	for key, value := range overrides {
		env[key] = value
	}
	return env, nil
}

func bootCommandEnviron(overrides map[string]string) ([]string, error) {
	env, err := guestBootEnv.merge(overrides)
	if err != nil {
		return nil, err
	}
	return commandEnviron(env), nil
}
