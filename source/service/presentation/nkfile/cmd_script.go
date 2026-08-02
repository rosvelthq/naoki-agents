package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"naokiagents/service/core/domain/naokifile"
)

func runScript(inv invocation, args []string) error {
	if len(args) < 1 {
		return usageError{msg: "usage: nkfile script <lint|run> …"}
	}
	switch args[0] {
	case "lint":
		return runScriptLint(args[1:])
	case "run":
		return runScriptRun(inv, args[1:])
	default:
		return usageError{msg: fmt.Sprintf("unknown script subcommand %q (want: lint|run)", args[0])}
	}
}

// runScriptRun executes one ad-hoc NSCRIPT. Without -t it runs on this machine;
// with -t it runs inside that service of the project. Both paths flatten and
// interpolate the same way — see executeScript.
func runScriptRun(inv invocation, args []string) error {
	variables, rest, err := parseVariableFlags(args)
	if err != nil {
		return err
	}
	docs, rest, err := parseDocuments(rest)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return usageError{msg: fmt.Sprintf("unknown flag %q", rest[0])}
	}
	if len(docs) != 1 {
		return usageError{msg: "usage: nkfile [-t <service>] script run [--path <f>|<f>] [--text <s>] [-] [--dotenv f] [--envvar K=V]"}
	}
	doc := docs[0]

	script, err := scriptCodec.ParseScript([]byte(doc.text), doc.label)
	if err != nil {
		return fmt.Errorf("%s: %w", doc.label, err)
	}
	if err := naokifile.ValidateScript(doc.label, script); err != nil {
		return fmt.Errorf("%s: %w", doc.label, err)
	}

	// An ad-hoc script can be long-running too, so the interrupt has to reach the
	// process it started — inside a container that takes the same cleanup `exec`
	// does, because the docker client dying does not stop what it launched.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	name := scriptName(doc)
	where := "local"
	tag := newExecTag()
	var r runner = hostRunner{dir: cwdOrEmpty()}
	// The script resolves against the environment it will actually run in, with
	// --dotenv/--envvar layered on top. Without that base, a ${VAR} the shell
	// would have expanded gets blanked before the shell ever sees it.
	scope := envMap(os.Environ())
	if inv.target != "" {
		sess, err := loadProject(projectName(inv.project))
		if err != nil {
			return err
		}
		svc, err := sessionServiceBySlug(sess, inv.target)
		if err != nil {
			return err
		}
		r = serviceRunner(svc, tag, nil)
		scope = svc.Env
		where = "target"
	}
	for k, v := range variables {
		scope[k] = v
	}

	runErr := executeScript(ctx, r, name, script, scope)
	// Ctrl-C is a deliberate stop, not a failed script. Inside a container it
	// also needs cleaning up after: killing the docker client leaves what the
	// script started alive with nothing on the host aware of it.
	if ctx.Err() != nil {
		if cr, ok := r.(containerRunner); ok {
			fmt.Fprintln(os.Stderr, "interrupted — stopping what the script started inside the container")
			cr.stop()
		}
		runErr = interruptError{}
	}
	exit := 0
	if runErr != nil {
		exit = exitCode(runErr)
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(map[string]any{"where": where, "exitCode": exit}); err != nil {
		return err
	}
	return runErr
}

func scriptName(doc document) string {
	if doc.path == "" {
		return "script"
	}
	return filepath.Base(doc.path)
}

func cwdOrEmpty() string {
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}
	return wd
}
