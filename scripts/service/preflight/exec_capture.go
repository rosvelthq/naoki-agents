package main

import (
	"fmt"
	"os"
	"os/exec"
)

var progressLineOpen bool

func stderrIsTTY() bool {
	return termIsTerminal(os.Stderr)
}

func stdoutIsTTY() bool {
	return termIsTerminal(os.Stdout)
}

// sealProgressLine ends the in-progress line so subprocess output starts on a new row.
func sealProgressLine() {
	if progressLineOpen {
		fmt.Fprint(os.Stderr, "\n")
		progressLineOpen = false
	}
}

func clearProgressLine() {
	if !progressLineOpen {
		return
	}
	w := ttyControlWriter()
	if w == nil {
		w = os.Stderr
	}
	fmt.Fprint(w, "\033[2K\r")
	progressLineOpen = false
}

// runQuiet captures combined output (no live stream).
func runQuiet(cmd *exec.Cmd) ([]byte, error) {
	return cmd.CombinedOutput()
}

// runStreaming shows subprocess logs live on the terminal.
func runStreaming(cmd *exec.Cmd) error {
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// runManaged runs a subprocess on the terminal alternate screen when available:
// the checklist stays on the main screen; subprocess logs are discarded on success.
func runManaged(cmd *exec.Cmd, progress, op string) error {
	hadProgress := progress != ""
	if hadProgress {
		logProgressEphemeral(progress)
		sealProgressLine()
	}

	useAlt := canUseAltScreen()
	if useAlt {
		enterAltScreen()
	}

	err := runStreaming(cmd)

	if useAlt {
		leaveAltScreen()
	}

	if err != nil {
		return commandFailed(op, err)
	}

	if hadProgress {
		clearProgressLine()
	}
	return nil
}

func commandFailed(op string, err error) error {
	clearProgressLine()
	return fmt.Errorf("%s: %w", op, err)
}
