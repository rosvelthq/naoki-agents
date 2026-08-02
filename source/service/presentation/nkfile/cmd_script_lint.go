package main

import (
	"context"
	"fmt"

	nslint "naokiagents/service/core/application/usecases/workspace/capabilities/nscript/lint"
)

func runScriptLint(args []string) error {
	// Variable flags first: parseDocuments treats a bare argument as a path, so
	// it would otherwise swallow the value of `--envvar K=V` as a filename.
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
	if len(docs) == 0 {
		return usageError{msg: "usage: nkfile script lint [--path <f>|<f>] [--text <s>] [-] [--dotenv f] [--envvar K=V]"}
	}

	res, err := scriptLintUseCase().Execute(context.Background(), nslint.Command{
		Scripts:   texts(docs),
		Variables: variables,
	})
	if err != nil {
		return err
	}
	reportFindings(docs, res.Findings)
	if !res.OK {
		return checkError{msg: fmt.Sprintf("%d script(s) failed lint", countFailed(res.Findings))}
	}
	for _, doc := range docs {
		fmt.Printf("ok %s\n", doc.label)
	}
	return nil
}
