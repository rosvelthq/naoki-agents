package main

import (
	"context"
	"fmt"
	"os"

	yamlformat "naokiagents/service/core/application/usecases/workspace/capabilities/yaml/format"
)

// runYamlFmt normalizes the documents it was given, and only those. It does not
// walk directories: rewriting files the user did not name is how a formatter
// ends up reformatting an openapi.yaml it had no business touching.
func runYamlFmt(args []string) error {
	var check, write bool
	var kept []string
	for _, a := range args {
		switch a {
		case "--check":
			check = true
		case "--write", "-w":
			write = true
		default:
			kept = append(kept, a)
		}
	}
	if check && write {
		return usageError{msg: "--check and --write are mutually exclusive"}
	}
	docs, rest, err := parseDocuments(kept)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return usageError{msg: fmt.Sprintf("unknown flag %q", rest[0])}
	}
	if len(docs) == 0 {
		return usageError{msg: "usage: nkfile yamlfmt [--path <f>|<f>] [--text <s>] [-] [--check] [--write]"}
	}

	res, err := yamlFmtUseCase().Execute(context.Background(), yamlformat.Command{Records: texts(docs)})
	if err != nil {
		return err
	}

	var dirty []string
	for i, doc := range docs {
		out := res.Formatted[i]
		if out == doc.text {
			continue
		}
		dirty = append(dirty, doc.label)
		switch {
		case check:
			// Reported below; nothing written.
		case write && doc.path != "":
			if err := writeFile(doc.path, []byte(out)); err != nil {
				return err
			}
			fmt.Fprintf(os.Stderr, "rewrote %s\n", doc.path)
		default:
			if _, err := os.Stdout.WriteString(out); err != nil {
				return err
			}
		}
	}
	if check && len(dirty) > 0 {
		for _, p := range dirty {
			fmt.Fprintln(os.Stderr, p)
		}
		return checkError{msg: fmt.Sprintf("%d document(s) need yamlfmt", len(dirty))}
	}
	return nil
}
