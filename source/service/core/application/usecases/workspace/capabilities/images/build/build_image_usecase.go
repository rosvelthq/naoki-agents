package build

import (
	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase orchestrates lifecycle steps 3–7 of the NAOKIFILE spec
// (validate → fingerprint → exists → build → verify → publish). Steps
// 1–2 (read & parse) are the caller's responsibility — see [Command].
type UseCase struct {
	builder output.ImageBuilder
	logger  output.Logger
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// log may be nil (falls back to slog.Default).
func NewUseCase(builder output.ImageBuilder, log output.Logger) *UseCase {
	if log == nil {
		log = output.Discard
	}
	return &UseCase{builder: builder, logger: log}
}

func (u *UseCase) log(cmd *Command) output.Logger {
	if cmd != nil && cmd.Log != nil {
		return cmd.Log
	}
	return u.logger
}
