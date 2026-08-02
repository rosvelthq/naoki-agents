package main

import (
	"context"
	"fmt"
	"os"

	"naokiagents/service/core/application/library/findings"
	nklint "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/lint"
)

func runLint(args []string) error {
	docs, rest, err := parseDocuments(args)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return usageError{msg: fmt.Sprintf("unknown flag %q", rest[0])}
	}
	if len(docs) == 0 {
		// No explicit input: lint the service rooted at the current directory.
		doc, err := documentFromPath(".")
		if err != nil {
			return usageError{msg: "usage: nkfile lint [--path <f>] [--text <s>] [-]"}
		}
		docs = append(docs, doc)
	}

	res, err := lintUseCase().Execute(context.Background(), lintCommand(docs))
	if err != nil {
		return err
	}
	reportFindings(docs, res.Findings)

	if !res.OK {
		return checkError{msg: fmt.Sprintf("%d document(s) failed lint", countFailed(res.Findings))}
	}
	for i, doc := range docs {
		fmt.Fprintf(os.Stdout, "ok %s fingerprint=%s\n", doc.label, res.Fingerprints[i])
	}
	return nil
}

// reportFindings prints diagnostics to stderr, resolving each finding's input
// index back to the label the user typed.
func reportFindings(docs []document, list []findings.Finding) {
	for _, f := range list {
		where := labelOf(docs, f.Index)
		if f.Path != "" {
			where += ": " + f.Path
		}
		fmt.Fprintf(os.Stderr, "%s: %s: %s\n", f.Severity, where, f.Message)
	}
}

func countFailed(list []findings.Finding) int {
	seen := map[int]bool{}
	for _, f := range list {
		if f.Severity == findings.SeverityError {
			seen[f.Index] = true
		}
	}
	return len(seen)
}

func lintCommand(docs []document) nklint.Command {
	return nklint.Command{Naokifiles: texts(docs)}
}
