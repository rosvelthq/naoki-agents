package main

import (
	yamlparser "naokiagents/service/adapters/naokifileparser/yaml"
	envplan "naokiagents/service/core/application/usecases/workspace/capabilities/environments/plan"
	nklint "naokiagents/service/core/application/usecases/workspace/capabilities/naokifile/lint"
	nslint "naokiagents/service/core/application/usecases/workspace/capabilities/nscript/lint"
	yamlformat "naokiagents/service/core/application/usecases/workspace/capabilities/yaml/format"
	"naokiagents/service/core/ports/output"
)

// The CLI is the composition root: it picks the adapters and hands them to the
// use cases. Everything below this line is application logic the CLI only calls.
var (
	naokifileParser output.NaokifileParser      = yamlparser.New()
	scriptCodec     output.NaokifileScriptCodec = yamlparser.New()
)

func lintUseCase() *nklint.UseCase { return nklint.NewUseCase(naokifileParser) }

func yamlFmtUseCase() *yamlformat.UseCase {
	return yamlformat.NewUseCase(naokifileParser, scriptCodec)
}

func planUseCase() *envplan.UseCase { return envplan.NewUseCase(naokifileParser) }

func scriptLintUseCase() *nslint.UseCase {
	return nslint.NewUseCase(scriptCodec)
}
