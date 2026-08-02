package build

import (
	"context"

	nfworkspace "naokiagents/service/core/application/library/tools/namespaces/naokifile/workspace"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

// ToolBuildFunc adapts this usecase to the build hook the NAOKIFILE workspace
// tools call.
//
// The adapter lives here so every agent that can test a NAOKIFILE goes through
// the same path the platform uses to build an environment for real. A check
// that ran anything else would prove nothing about the environment the agent's
// change will actually produce, which is the whole reason the tool exists.
//
// A nil usecase yields a nil hook, and the tool reports BUILD as unavailable
// rather than letting an unverified toolchain change pass.
func (u *UseCase) ToolBuildFunc(log output.Logger) nfworkspace.BuildFunc {
	if u == nil {
		return nil
	}
	return func(ctx context.Context, nf naokifile.Naokifile) (nfworkspace.BuildOutcome, error) {
		res, err := u.Execute(ctx, Command{Naokifile: nf, Log: log})
		if err != nil {
			return nfworkspace.BuildOutcome{}, err
		}
		return nfworkspace.BuildOutcome{
			Fingerprint: res.Fingerprint,
			ImageRef:    res.ImageRef,
			Cached:      res.Cached,
		}, nil
	}
}
