package evaluate

import (
	"context"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/services/workspace"
	"naokiagents/service/core/application/usecases/workspace/capabilities/images/build"
	"naokiagents/service/core/ports/output"
)

type resolver interface {
	ResolveWith(ctx context.Context, repoID string, pin workspace.SourcePin) (*workspace.ResolvedFile, error)
}

type builder interface {
	Execute(ctx context.Context, cmd build.Command) (build.Response, error)
}

type UseCase struct {
	resolver resolver
	parser   output.NaokifileParser
	builder  builder
	logger   output.Logger
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

func NewUseCase(r resolver, p output.NaokifileParser, b builder, log output.Logger) *UseCase {
	if log == nil {
		log = output.Discard
	}
	return &UseCase{resolver: r, parser: p, builder: b, logger: log}
}

func (u *UseCase) resolve(ctx context.Context, repoID string, preferDraft bool) (*workspace.ResolvedFile, error) {
	return u.resolver.ResolveWith(ctx, repoID, workspace.SourcePin{PreferDraft: preferDraft})
}

func (u *UseCase) log(cmd *Command) output.Logger {
	if cmd != nil && cmd.Log != nil {
		return cmd.Log
	}
	return u.logger
}
