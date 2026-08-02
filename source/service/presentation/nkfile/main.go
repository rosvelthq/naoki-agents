// Command nkfile is the local presentation of Naoki environments: it
// materializes the same NAOKIFILE cycle the platform does — plan, image,
// environment, scripts — against Docker on the developer's machine.
//
// It is not a Docker wrapper. `ps`, `logs` and free-form argv are deliberately
// absent: Docker already owns those, and owns the runtime state besides.
//
// Usage: go run -C source/service/presentation/nkfile . [-p project] [-t service] <command> …
package main

import (
	"fmt"
	"os"
)

func main() {
	if err := restoreInvocationDir(); err != nil {
		fmt.Fprintf(os.Stderr, "nkfile: restore invocation directory: %v\n", err)
		os.Exit(1)
	}
	inv, rest, err := parseGlobalFlags(os.Args[1:])
	if err != nil {
		fmt.Fprintf(os.Stderr, "nkfile: %v\n", err)
		os.Exit(2)
	}
	if len(rest) == 0 {
		printUsage(os.Stderr)
		os.Exit(2)
	}
	cmd, args := rest[0], rest[1:]

	switch cmd {
	case "help", "-h", "--help":
		printUsage(os.Stdout)
		return
	case "lint":
		err = runLint(args)
	case "yamlfmt":
		err = runYamlFmt(args)
	case "plan":
		err = runPlan(inv, args)
	case "script":
		err = runScript(inv, args)
	case "build":
		err = runBuild(inv, args)
	case "up":
		err = runUp(inv, args)
	case "exec":
		err = runExec(inv, args)
	case "down":
		err = runDown(inv, args)
	case "ps", "logs", "inspect":
		fmt.Fprintf(os.Stderr, "nkfile: %s is Docker's job — try `docker %s` (nkfile keeps no runtime state of its own)\n", cmd, cmd)
		os.Exit(2)
	default:
		fmt.Fprintf(os.Stderr, "nkfile: unknown command %q\n\n", cmd)
		printUsage(os.Stderr)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "nkfile: %v\n", err)
		os.Exit(exitCode(err))
	}
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	switch err.(type) {
	case usageError:
		return 2
	case interruptError:
		return interruptExit
	}
	return 1
}

type usageError struct{ msg string }

func (e usageError) Error() string { return e.msg }

type checkError struct{ msg string }

func (e checkError) Error() string { return e.msg }

// interruptExit is the shell convention for a command ended by SIGINT (128+2).
// Ctrl-C on a long-running script is a deliberate stop, not a failure, and a
// caller reading exit codes should be able to tell the two apart.
const interruptExit = 130

type interruptError struct{}

func (interruptError) Error() string { return "interrupted" }
