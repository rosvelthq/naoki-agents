// nkpod runs inside a Pod and serves exec over HTTP.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"

	"naokiagents/services/ecosystem"
)

func main() {
	if os.Args[0] == "/init" || (len(os.Args) > 1 && (os.Args[1] == "init" || os.Args[1] == "pid1")) {
		mode := "init"
		if os.Args[0] != "/init" {
			mode = os.Args[1]
		}
		log.Fatal(runGuestMode(mode))
	}
	tcpListen := flag.String("tcp-listen", "", "explicit TCP listen address for local development (default: AF_VSOCK port 9090)")
	diskHelper := flag.Bool("disk-helper", false, "single-use disk worker over vsock (trusted helper image only)")
	flag.Parse()
	if *diskHelper {
		if *tcpListen != "" {
			log.Fatal("disk helper requires vsock")
		}
		listener, err := listenControl("")
		if err != nil {
			log.Fatal(err)
		}
		defer listener.Close()
		server := &http.Server{Handler: diskHelperMux(), ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Minute, WriteTimeout: 30 * time.Minute, MaxHeaderBytes: 8192}
		log.Fatal(server.Serve(listener))
		return
	}

	http.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		if trustedInitAgent() {
			_ = json.NewEncoder(w).Encode(map[string]string{"init": ecosystem.TrustedInitIdentity})
			return
		}
		_, _ = w.Write([]byte("ok"))
	})
	http.HandleFunc("/boot-env", guestBootEnv.serveHTTP)
	http.HandleFunc("/boot-spec", guestBootEnv.serveSpecHTTP)
	http.HandleFunc("/export", handleImageExport)
	http.HandleFunc("/exec", handleExec)
	http.HandleFunc("/pty", handlePTY)
	// Allowlisted in-guest tools (snake_case). Shell stays on /exec — not /tools/run.
	http.HandleFunc("/tools/", handleTool)

	listener, err := listenControl(*tcpListen)
	if err != nil {
		log.Fatal(err)
	}
	defer listener.Close()
	log.Printf("nkpod listening on %s %s", listener.Addr().Network(), listener.Addr())
	if err := http.Serve(listener, nil); err != nil {
		log.Fatal(err)
	}
}

func handleExec(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req ecosystem.WirePodExecRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(req.Argv) == 0 {
		http.Error(w, "command required", http.StatusBadRequest)
		return
	}
	workdir := strings.TrimSpace(req.WorkDir)
	if workdir == "" {
		workdir = "/"
	}
	// A non-existent cmd.Dir makes exec fail with "fork/exec <argv0>: no such file
	// or directory" — the child's chdir fails and the error names argv0, not the
	// missing directory. Surface the real cause so callers don't chase a phantom
	// missing /bin/sh. Callers that want the dir created (image WORKDIR) create it first.
	if workdir != "/" {
		if fi, statErr := os.Stat(workdir); statErr != nil || !fi.IsDir() {
			http.Error(w, fmt.Sprintf("workdir %q does not exist in the image", workdir), http.StatusBadRequest)
			return
		}
	}
	cmd := exec.CommandContext(r.Context(), req.Argv[0], req.Argv[1:]...)
	configureExecCancel(cmd)
	cmd.Dir = workdir
	// Always set Env so LookPath sees PATH even when Firecracker init left
	// nkpod with an empty process environment.
	env, err := bootCommandEnviron(req.Env)
	if err != nil {
		http.Error(w, "cannot read boot environment", http.StatusInternalServerError)
		return
	}
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err = cmd.Run()
	if r.Context().Err() != nil {
		return
	}
	exitCode := 0
	// A command that exited 0 but left a background child holding its output
	// open is done; WaitDelay just stopped waiting for that child.
	if errors.Is(err, exec.ErrWaitDelay) {
		err = nil
	}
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
	_ = json.NewEncoder(w).Encode(ecosystem.WireExecResult{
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
