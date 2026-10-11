package evaluate

import (
	"context"
	"errors"
	"fmt"
	"time"

	"naokiagents/service/core/application/library/naokifilepipeline"
	"naokiagents/service/core/application/usecases/workspace/capabilities/images/build"
	domainlog "naokiagents/service/core/domain/log"
)

// ErrParseNaokifile marks a NAOKIFILE parse failure from the evaluate pipeline.
var ErrParseNaokifile = naokifilepipeline.ErrParse

// ErrBuildImage marks an image build/verify/publish failure from evaluate.
// Underlying phase (verify vs build vs publish) remains inspectable via errors.Is
// on [naokifilepipeline] sentinels wrapped by the build use case.
var ErrBuildImage = errors.New("build image")

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	lg := u.log(&cmd).With(domainlog.Field("pipeline_phase", "evaluate"))
	t0 := time.Now()

	lg.Log(domainlog.NewDebug("evaluate: resolve start"))
	tRes := time.Now()
	res, err := u.resolve(ctx, cmd.RepoID, cmd.PreferDraft)
	if err != nil {
		lg.Log(domainlog.NewDebug("evaluate: resolve failed", domainlog.Fields("err", errStr(err), "duration_ms", msSince(tRes))))
		return Response{}, fmt.Errorf("resolve naokifile: %w", err)
	}
	lg.Log(domainlog.NewDebug("evaluate: resolved",
		domainlog.Fields("origin", string(res.Origin), "prefer_draft", cmd.PreferDraft,
			"duration_ms", msSince(tRes), "duration_total_ms", msSince(t0)),
	))

	lg.Log(domainlog.NewDebug("evaluate: parse start"))
	tParse := time.Now()
	parsed, err := u.parser.Parse(ctx, res.Content)
	if err != nil {
		lg.Log(domainlog.NewDebug("evaluate: parse failed", domainlog.Fields("err", errStr(err), "duration_ms", msSince(tParse))))
		return Response{}, fmt.Errorf("%w: %w", ErrParseNaokifile, err)
	}
	lg.Log(domainlog.NewDebug("evaluate: parse ok", domainlog.Field("duration_ms", msSince(tParse))))

	// When PreferDraft is set we intentionally evaluate the draft even if a
	// committed blob exists. Otherwise a bad blob remains source of truth.
	tBuild := time.Now()
	built, err := u.builder.Execute(ctx, build.Command{
		Naokifile: parsed.Naokifile,
		Log:       cmd.Log,
	})
	if err != nil {
		lg.Log(domainlog.NewInfo("evaluate: build pipeline failed",
			domainlog.Fields("origin", string(res.Origin), "err", errStr(err), "duration_ms", msSince(tBuild), "duration_total_ms", msSince(t0)),
		))
		lg.Log(domainlog.NewDebug("evaluate: build pipeline error detail", domainlog.Field("err", err)))
		return Response{}, fmt.Errorf("%w: %w", ErrBuildImage, err)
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
