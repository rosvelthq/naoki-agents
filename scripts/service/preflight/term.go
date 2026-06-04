package main

import (
	"io"
	"os"

	"golang.org/x/term"
)

func termIsTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	return term.IsTerminal(int(f.Fd()))
}
