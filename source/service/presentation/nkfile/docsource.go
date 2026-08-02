package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// document is one input the CLI resolved to text before handing it to a use case.
//
// label is what the user sees in diagnostics ("the file at ./x", "stdin"). path
// is set only when the document came from a real file and can therefore be
// written back — --text and stdin leave it empty.
type document struct {
	label string
	path  string
	text  string
}

// parseDocuments reads the shared `--path <p> | --text <s> | -` document flags,
// preserving the order the user wrote them so findings map back correctly.
//
// Unrecognized arguments are handed back for the caller's own flag parsing;
// every command that takes documents also takes command-specific flags.
func parseDocuments(args []string) (docs []document, rest []string, err error) {
	stdinUsed := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--path" && i+1 < len(args):
			doc, err := documentFromPath(args[i+1])
			if err != nil {
				return nil, nil, err
			}
			docs = append(docs, doc)
			i++
		case strings.HasPrefix(a, "--path="):
			doc, err := documentFromPath(strings.TrimPrefix(a, "--path="))
			if err != nil {
				return nil, nil, err
			}
			docs = append(docs, doc)
		case a == "--text" && i+1 < len(args):
			docs = append(docs, document{label: fmt.Sprintf("<text %d>", len(docs)), text: args[i+1]})
			i++
		case strings.HasPrefix(a, "--text="):
			docs = append(docs, document{label: fmt.Sprintf("<text %d>", len(docs)), text: strings.TrimPrefix(a, "--text=")})
		case a == "-":
			if stdinUsed {
				return nil, nil, usageError{msg: "stdin can only be read once"}
			}
			stdinUsed = true
			text, _, err := readInput("-")
			if err != nil {
				return nil, nil, err
			}
			docs = append(docs, document{label: "<stdin>", text: string(text)})
		case strings.HasPrefix(a, "-"):
			rest = append(rest, a)
		default:
			// A bare argument is a path. Keeps `nkfile lint .naoki/NAOKIFILE`
			// working without forcing --path on every invocation.
			doc, err := documentFromPath(a)
			if err != nil {
				return nil, nil, err
			}
			docs = append(docs, doc)
		}
	}
	return docs, rest, nil
}

func documentFromPath(raw string) (document, error) {
	path := strings.TrimSpace(raw)
	if path == "" {
		return document{}, usageError{msg: "empty --path"}
	}
	// A directory means "the service rooted here": resolve it to its NAOKIFILE.
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		path = filepath.Join(path, ".naoki", "NAOKIFILE")
	}
	text, _, err := readInput(path)
	if err != nil {
		return document{}, err
	}
	return document{label: path, path: path, text: string(text)}, nil
}

// texts projects docs to the plain content slice the use cases accept.
func texts(docs []document) []string {
	out := make([]string, len(docs))
	for i, d := range docs {
		out[i] = d.text
	}
	return out
}

// labelOf names the document a finding came from, tolerating an out-of-range
// index rather than panicking on a malformed use-case response.
func labelOf(docs []document, index int) string {
	if index < 0 || index >= len(docs) {
		return "<unknown>"
	}
	return docs[index].label
}
