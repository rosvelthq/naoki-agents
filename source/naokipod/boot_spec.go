package main

import (
	"encoding/json"
	"io"
	"net/http"
	"sort"

	"naokiagents/services/ecosystem"
)

func (s *bootEnvStore) serveSpecHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var spec ecosystem.BootSpec
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, ecosystem.BootSpecMaxBytes))
	if err := decoder.Decode(&spec); err != nil || spec.Env == nil {
		http.Error(w, "invalid boot spec", http.StatusBadRequest)
		return
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		http.Error(w, "unexpected boot spec data", http.StatusBadRequest)
		return
	}
	if _, _, _, err := workloadCommand(spec.OCI, spec.Env); err != nil {
		http.Error(w, "invalid OCI spec", http.StatusBadRequest)
		return
	}
	keys := make([]string, 0, len(spec.Env))
	for key := range spec.Env {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	contents, err := ecosystem.RuntimeEnvContents(keys, spec.Env)
	if err != nil {
		http.Error(w, "invalid boot environment", http.StatusBadRequest)
		return
	}
	raw, err := json.Marshal(spec.OCI)
	if err != nil {
		http.Error(w, "invalid OCI spec", http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.prepare(s.dir); err != nil {
		http.Error(w, "cannot store boot spec on tmpfs", http.StatusInternalServerError)
		return
	}
	// Publish the spec before the existing ready marker, so PID1 cannot start a
	// workload with a partial first delivery.
	if err := s.replace("oci.json", raw); err != nil {
		http.Error(w, "cannot store boot spec", http.StatusInternalServerError)
		return
	}
	if err := s.write(contents); err != nil {
		http.Error(w, "cannot store boot environment on tmpfs", http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
