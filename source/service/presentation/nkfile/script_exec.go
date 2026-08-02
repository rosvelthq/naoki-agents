package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	envlib "naokiagents/service/core/application/library/environments"
	"naokiagents/service/core/domain/naokifile"
)

// runner is where a script's RUN lines land. The two implementations are the
// whole of the difference between `script run` with and without -t: the actions,
// their order and their interpolation are identical either way.
type runner interface {
	// where names the execution site for diagnostics.
	where() string
	run(ctx context.Context, body string) error
}

// execTagVar marks every process a containerRunner starts. Docker has no signal
// proxy for `exec`: killing the client leaves the process alive inside the
// container, so a Ctrl-C'd RUN would go on holding its port with nothing on the
// host aware of it. The tag is how those processes are found again.
const execTagVar = "NKFILE_EXEC"

type containerRunner struct {
	containerID string
	workdir     string
	slug        string
	tag         string

	// out is where the container's own output goes. Nil means this process's
	// stdio, stdin included, which is what a single attached target wants. A
	// fan-out sets it so lines arrive attributed instead of shuffled together.
	out io.Writer
}

func (r containerRunner) where() string { return r.slug }

func (r containerRunner) run(ctx context.Context, body string) error {
	args := []string{"exec", "-w", r.workdir}
	if r.tag != "" {
		args = append(args, "-e", execTagVar+"="+r.tag)
	}
	args = append(args, r.containerID, "/bin/sh", "-c", body)
	cmd := exec.CommandContext(ctx, "docker", args...)
	if r.out != nil {
		cmd.Stdout, cmd.Stderr = r.out, r.out
	} else {
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("docker %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

// stop terminates whatever this runner still has alive inside the container.
// /proc is the only registry available: `docker exec` never reports the PID it
// created, and children inherit the tag, so scanning environ reaches the whole
// tree a script left running.
func (r containerRunner) stop() {
	if r.tag == "" {
		return
	}
	script := fmt.Sprintf(
		`for d in /proc/[0-9]*; do tr '\0' '\n' < "$d/environ" 2>/dev/null | grep -qxF '%s=%s' && kill "${d#/proc/}" 2>/dev/null; done; exit 0`,
		execTagVar, r.tag)
	_ = exec.Command("docker", "exec", r.containerID, "/bin/sh", "-c", script).Run()
}

// hostRunner executes on the developer's machine. It is the only place nkfile
// runs a NAOKIFILE action outside an environment, and it exists because a
// scripting tool that cannot run locally is not much of a scripting tool.
type hostRunner struct{ dir string }

func (r hostRunner) where() string { return "local" }

func (r hostRunner) run(ctx context.Context, body string) error {
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", body)
	cmd.Dir = r.dir
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// executeScript flattens a script and runs it line by line, verbosely: the
// developer is watching an environment come up, not reading a CI log.
func executeScript(ctx context.Context, r runner, name string, script naokifile.Script, variables map[string]string) error {
	if hasParallel(script) {
		fmt.Fprintln(os.Stderr, "warning: PARALLEL executed sequentially")
	}
	var scopes []map[string]string
	if len(variables) > 0 {
		scopes = []map[string]string{variables}
	}
	runs, gaps := naokifile.FlattenRuns(script, scopes)
	if len(gaps) > 0 {
		fmt.Fprintf(os.Stderr, "warning: unresolved variable(s): %s\n", strings.Join(gaps, ", "))
	}
	for i, line := range runs {
		body := envlib.FlattenNkiSugar(line)
		fmt.Fprintf(os.Stderr, "%s %s [%d/%d] %s\n", r.where(), name, i+1, len(runs), body)
		if err := r.run(ctx, body); err != nil {
			return checkError{msg: fmt.Sprintf("%s[%d] failed: %v", name, i+1, err)}
		}
	}
	return nil
}

// serviceScript reads one WORKFLOWS.SCRIPTS entry off a running service. The
// NAOKIFILE comes from the container label, so this works for every --service
// form, including the ones that never had a file on disk.
func serviceScript(svc sessionService, name string) (naokifile.Script, bool, error) {
	n, err := svc.naoki()
	if err != nil {
		return nil, false, err
	}
	script, ok := n.Workflows.Scripts[name]
	if !ok {
		return nil, false, nil
	}
	if err := naokifile.ValidateScript("WORKFLOWS.SCRIPTS."+name, script); err != nil {
		return nil, false, fmt.Errorf("%s: %w", svc.Slug, err)
	}
	return script, true, nil
}

// serviceRunner binds a script to a running container. The script resolves
// against that container's own environment — the same scope the platform gives
// it — so a ${VAR} the service declared is substituted rather than blanked.
func serviceRunner(svc sessionService, tag string, out io.Writer) containerRunner {
	return containerRunner{
		containerID: svc.ContainerID,
		workdir:     svc.Workdir,
		slug:        svc.Slug,
		tag:         tag,
		out:         out,
	}
}

// newExecTag identifies one nkfile invocation's processes. It only has to be
// unique among the invocations that could be sharing a container right now.
func newExecTag() string {
	return fmt.Sprintf("%d-%d", os.Getpid(), time.Now().UnixNano())
}

// prefixWriter attributes each line to the service that produced it and holds a
// lock across the whole line. Several services writing into one terminal is
// unreadable otherwise, and worse, sliced mid-line.
type prefixWriter struct {
	mu     *sync.Mutex
	dst    io.Writer
	prefix string
	buf    []byte
}

func (w *prefixWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		fmt.Fprintf(w.dst, "%s%s\n", w.prefix, w.buf[:i])
		w.buf = w.buf[i+1:]
	}
	return len(p), nil
}

// flush emits a trailing line the process never terminated — a prompt, or
// output cut short by an interrupt.
func (w *prefixWriter) flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.buf) > 0 {
		fmt.Fprintf(w.dst, "%s%s\n", w.prefix, w.buf)
		w.buf = nil
	}
}

func hasParallel(script naokifile.Script) bool {
	for _, a := range script {
		switch a.Kind {
		case naokifile.ActionParallel:
			return true
		case naokifile.ActionStep:
			if hasParallel(a.Actions) {
				return true
			}
		}
	}
	return false
}
