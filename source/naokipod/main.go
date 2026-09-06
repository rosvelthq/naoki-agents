// nkpod runs inside a Pod and serves exec over HTTP.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"log"
	"net/http"
	"os/exec"
	"strings"
)

type execRequest struct {
	Command []string `json:"command"`
	Workdir string   `json:"workDir"`
	// Env is applied only to this exec's process (and its children).
	// Never persisted by nkpod.
	Env map[string]string `json:"env,omitempty"`
}

type execResponse struct {
	ExitCode int    `json:"exitCode"`
	Stdout   string `json:"stdout"`
	Stderr   string `json:"stderr"`
}

func main() {
	listen := flag.String("listen", ":9090", "HTTP listen address")
	flag.Parse()

	http.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	http.HandleFunc("/exec", handleExec)
	// Allowlisted in-guest tools (snake_case). Shell stays on /exec — not /tools/run.
	http.HandleFunc("/tools/", handleTool)

	log.Printf("nkpod listening on %s", *listen)
	if err := http.ListenAndServe(*listen, nil); err != nil {
		log.Fatal(err)
	}
}

func handleExec(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req execRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(req.Command) == 0 {
		http.Error(w, "command required", http.StatusBadRequest)
		return
	}
	workdir := strings.TrimSpace(req.Workdir)
	if workdir == "" {
		workdir = "/"
	}
	cmd := exec.Command(req.Command[0], req.Command[1:]...)
	cmd.Dir = workdir
	// Always set Env so LookPath sees PATH even when Firecracker init left
	// nkpod with an empty process environment.
	cmd.Env = commandEnviron(req.Env)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	exitCode := 0
	if err != nil {
		var exitErr *exec.ExitError
		if ok := asExitError(err, &exitErr); ok {
			exitCode = exitErr.ExitCode()
		} else {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(execResponse{
		ExitCode: exitCode,
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
	})
}

func asExitError(err error, target **exec.ExitError) bool {
	exitErr, ok := err.(*exec.ExitError)
	if !ok {
		return false
	}
	*target = exitErr
	return true
}
