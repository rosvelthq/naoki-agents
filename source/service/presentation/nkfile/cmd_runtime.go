package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"

	"naokiagents/service/core/domain/naokifile"
)

// execResult reports the script per service. A fan-out has no single exit code
// worth printing alone: which of the five failed is the whole question.
type execResult struct {
	Script   string         `json:"script"`
	ExitCode int            `json:"exitCode"`
	Services map[string]int `json:"services"`
}

// runExec runs one named script of WORKFLOWS.SCRIPTS inside running services.
// Only scripts: free argv and interactive shells are what `docker exec` is for,
// and nkfile is not trying to replace it.
//
// With -t the script runs in that one service, attached to this terminal. Without
// it, it runs in every service of the project that declares it, in parallel, each
// line attributed to its service. That is what makes `up` then `exec RUN` two
// commands rather than one plus a terminal per service — a group is the unit a
// developer works with, and RUN never returns, so serial fan-out would only ever
// start the first one.
//
// Services that do not declare the script are skipped rather than fatal: a group
// legitimately mixes a web server with a worker that has no RUN. Naming one
// explicitly with -t is a different claim, and there the omission is an error.
func runExec(inv invocation, args []string) error {
	if len(args) != 1 || strings.HasPrefix(args[0], "-") {
		return usageError{msg: "usage: nkfile [-p <project>] [-t <service>] exec <SCRIPT>"}
	}
	name := strings.TrimSpace(args[0])
	sess, err := loadProject(projectName(inv.project))
	if err != nil {
		return err
	}

	targets := sess.Services
	if inv.target != "" {
		svc, err := sessionServiceBySlug(sess, inv.target)
		if err != nil {
			return err
		}
		targets = []sessionService{svc}
	}

	scripts := make([]naokifile.Script, 0, len(targets))
	selected := make([]sessionService, 0, len(targets))
	for _, svc := range targets {
		script, ok, err := serviceScript(svc, name)
		if err != nil {
			return err
		}
		if !ok {
			if inv.target != "" {
				return fmt.Errorf("WORKFLOWS.SCRIPTS.%s not declared by %s", name, svc.Slug)
			}
			fmt.Fprintf(os.Stderr, "skip %s — no WORKFLOWS.SCRIPTS.%s\n", svc.Slug, name)
			continue
		}
		scripts = append(scripts, script)
		selected = append(selected, svc)
	}
	if len(selected) == 0 {
		return fmt.Errorf("no service in project %q declares WORKFLOWS.SCRIPTS.%s", sess.Project, name)
	}

	// A long-running script is the normal case here, so the interrupt is part of
	// the command, not an edge: it has to reach into the containers, because the
	// docker client dying leaves what it started behind.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	tag := newExecTag()
	fanOut := len(selected) > 1
	var lines sync.Mutex
	runners := make([]containerRunner, len(selected))
	writers := make([]*prefixWriter, len(selected))
	for i, svc := range selected {
		var out io.Writer
		if fanOut {
			writers[i] = &prefixWriter{mu: &lines, dst: os.Stderr, prefix: fmt.Sprintf("%-16s | ", svc.Slug)}
			out = writers[i]
		}
		runners[i] = serviceRunner(svc, tag, out)
	}
	errs := make([]error, len(selected))
	var wg sync.WaitGroup
	for i := range selected {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = executeScript(ctx, runners[i], name, scripts[i], selected[i].Env)
			if writers[i] != nil {
				writers[i].flush()
			}
		}(i)
	}
	wg.Wait()

	out := execResult{Script: name, Services: map[string]int{}}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")

	// Ctrl-C is how a developer ends a RUN, not a way for it to fail. Every
	// script died of the same interrupt, so reporting five failures would be
	// five lies; what does need saying is that the containers were cleaned up.
	if ctx.Err() != nil {
		fmt.Fprintln(os.Stderr, "interrupted — stopping what the script started inside the containers")
		for _, r := range runners {
			r.stop()
		}
		out.ExitCode = interruptExit
		for _, svc := range selected {
			out.Services[svc.Slug] = interruptExit
		}
		if err := enc.Encode(out); err != nil {
			return err
		}
		return interruptError{}
	}

	var failed []string
	for i, err := range errs {
		if err == nil {
			continue
		}
		out.Services[selected[i].Slug] = 1
		out.ExitCode = 1
		failed = append(failed, selected[i].Slug)
		fmt.Fprintf(os.Stderr, "%s: %v\n", selected[i].Slug, err)
	}
	for _, svc := range selected {
		if _, ok := out.Services[svc.Slug]; !ok {
			out.Services[svc.Slug] = 0
		}
	}
	if err := enc.Encode(out); err != nil {
		return err
	}
	if len(failed) > 0 {
		return checkError{msg: fmt.Sprintf("%s failed in %s", name, strings.Join(failed, ", "))}
	}
	return nil
}

// runDown destroys the whole project. There is no selective down on purpose: a
// group's services are wired to each other, so tearing one out leaves the rest
// pointing at something that is gone.
func runDown(inv invocation, args []string) error {
	if len(args) != 0 {
		return usageError{msg: "usage: nkfile [-p <project>] down"}
	}
	if inv.target != "" {
		return usageError{msg: "-t selects one service; down is a project operation"}
	}
	project := projectName(inv.project)
	sess, err := loadProject(project)
	if err != nil {
		return err
	}
	if len(sess.ResourceIDs) > 0 {
		if err := runDocker(append([]string{"container", "rm", "-f"}, sess.ResourceIDs...)...); err != nil {
			return err
		}
	}
	out, _ := dockerOutput("network", "ls", "--filter", "label=com.docker.compose.project="+project, "--format", "{{.ID}}")
	if networks := strings.Fields(out); len(networks) > 0 {
		if err := runDocker(append([]string{"network", "rm"}, networks...)...); err != nil {
			return err
		}
	}
	fmt.Fprintf(os.Stderr, "down ok — %s destroyed\n", project)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(map[string]any{"ok": true})
}
