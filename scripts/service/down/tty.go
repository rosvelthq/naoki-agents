package main

import (
	"fmt"
	"io"
	"os"
)

const (
	altScreenEnter = "\033[?1049h"
	altScreenLeave = "\033[?1049l"
)

var devTTY *os.File

func ttyControlWriter() io.Writer {
	if devTTY == nil {
		f, err := os.OpenFile("/dev/tty", os.O_WRONLY, 0)
		if err == nil {
			devTTY = f
		}
	}
	if devTTY != nil {
		return devTTY
	}
	if stderrIsTTY() {
		return os.Stderr
	}
	if stdoutIsTTY() {
		return os.Stdout
	}
	return nil
}

func canUseAltScreen() bool {
	if os.Getenv("NAOKI_PREFLIGHT_NO_ALT") != "" {
		return false
	}
	return ttyControlWriter() != nil
}

func enterAltScreen() {
	if w := ttyControlWriter(); w != nil {
		fmt.Fprint(w, altScreenEnter)
	}
}

func leaveAltScreen() {
	if w := ttyControlWriter(); w != nil {
		fmt.Fprint(w, altScreenLeave)
	}
}
