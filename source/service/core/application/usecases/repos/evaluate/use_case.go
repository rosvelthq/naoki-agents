package evaluate

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/application/usecases/naokifile/build_image"
	"naokiagents/service/core/application/usecases/naokifile/resolve_for_repo"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
)

// resolver is the narrow surface of [resolve_for_repo.UseCase] this
// orchestrator actually consumes. Declaring it locally lets tests
// substitute a fake without building the full resolver graph.
type resolver interface {
	Execute(ctx context.Context, cmd resolve_for_repo.Command) (resolve_for_repo.Response, error)
}

// builder is the narrow surface of [build_image.UseCase] this
// orchestrator consumes.
type builder interface {
	Execute(ctx context.Context, cmd build_image.Command) (build_image.Response, error)
}

// UseCase is the screaming-arch entry point for per-repo evaluation. It
// composes the existing usecases — it does not duplicate validation or
// fingerprinting logic, which lives in [naokifile.Validate] and
// [naokifile.Fingerprint] respectively and is enforced by [build_image].
//
// Lifecycle:
//
//  1. Resolve the NAOKIFILE bytes for the repo (blob vs. database).
//  2. Parse them through [output.NaokifileParser].
//  3. Hand the parsed value to [build_image] for validate / fingerprint /
//     exists / build / verify / publish.
//
// A future runtime-adapter ticket will extend this flow to enqueue a Job
// (carrying the digest) for actual workload execution; this step stops
// at the digest.
type UseCase struct {
	resolver resolver
	parser   output.NaokifileParser
	builder  builder
	logger   output.Logger
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase wires the three collaborators. The resolver and builder are
// concrete usecases at production wiring; tests pass fakes that match
// the local interfaces. log may be nil (falls back to slog.Default).
func NewUseCase(r resolver, p output.NaokifileParser, b builder, log output.Logger) *UseCase {
	if log == nil {
		log = output.Discard
	}
	return &UseCase{resolver: r, parser: p, builder: b, logger: log}
}

func (u *UseCase) log(cmd *Command) output.Logger {
	if cmd != nil && cmd.Log != nil {
		return cmd.Log
	}
	return u.logger
}

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	lg := u.log(&cmd).With(domainlog.Field("pipeline_phase", "evaluate"))
	t0 := time.Now()

	lg.Log(domainlog.NewDebug("evaluate: resolve start"))
	tRes := time.Now()
	res, err := u.resolver.Execute(ctx, resolve_for_repo.Command{RepoID: cmd.RepoID})
	if err != nil {
		lg.Log(domainlog.NewDebug("evaluate: resolve failed", domainlog.Fields("err", errStr(err), "duration_ms", msSince(tRes))))
		return Response{}, fmt.Errorf("resolve naokifile: %w", err)
	}
	lg.Log(domainlog.NewDebug("evaluate: resolved",
		domainlog.Fields("origin", string(res.Origin), "duration_ms", msSince(tRes), "duration_total_ms", msSince(t0)),
	))

	lg.Log(domainlog.NewDebug("evaluate: parse start"))
	tParse := time.Now()
	parsed, err := u.parser.Parse(ctx, res.Content)
	if err != nil {
		lg.Log(domainlog.NewDebug("evaluate: parse failed", domainlog.Fields("err", errStr(err), "duration_ms", msSince(tParse))))
		return Response{}, fmt.Errorf("parse naokifile: %w", err)
	}
	lg.Log(domainlog.NewDebug("evaluate: parse ok", domainlog.Field("duration_ms", msSince(tParse))))

	// build_image performs Validate before Fingerprint, so an invalid
	// committed blob fails here with the blob's error — we do not fall
	// back to a draft. This matches the strict-precedence rule in the
	// step plan: once committed, the blob is the source of truth.
	tBuild := time.Now()
	built, err := u.builder.Execute(ctx, build_image.Command{
		Naokifile: parsed.Naokifile,
		Log:       cmd.Log,
	})
	if err != nil {
		lg.Log(domainlog.NewInfo("evaluate: build pipeline failed",
			domainlog.Fields("origin", string(res.Origin), "err", errStr(err), "duration_ms", msSince(tBuild), "duration_total_ms", msSince(t0)),
		))
		lg.Log(domainlog.NewDebug("evaluate: build pipeline error detail", domainlog.Field("err", err)))
		return Response{}, fmt.Errorf("build image: %w", err)
	}

	lg.Log(domainlog.NewInfo("evaluate: ok",
		domainlog.Fields("origin", string(res.Origin), "digest", string(built.Digest), "cached", built.Cached,
			"fingerprint_short", shortenFP(built.Fingerprint), "duration_build_ms", msSince(tBuild), "duration_total_ms", msSince(t0)),
	))

	return Response{
		Digest:      built.Digest,
		ImageRef:    built.ImageRef,
		Fingerprint: built.Fingerprint,
		Cached:      built.Cached,
		Origin:      res.Origin,
		Naokifile:   parsed.Naokifile,
	}, nil
}

func msSince(start time.Time) int64 {
	if start.IsZero() {
		return 0
	}
	d := time.Since(start)
	if d < 0 {
		return 0
	}
	return d.Milliseconds()
}

func errStr(err error) string {
	if err == nil {
		return ""
	}
	s := err.Error()
	if len([]rune(s)) > 300 {
		r := []rune(s)
		return string(r[:300]) + "…"
	}
	return s
}

func shortenFP(fp string) string {
	if fp == "" {
		return ""
	}
	r := []rune(fp)
	if len(r) <= 24 {
		return fp
	}
	return string(r[:24]) + "…"
}
