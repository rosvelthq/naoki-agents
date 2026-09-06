package build

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/domain/naokifile"
	"naokiagents/service/core/ports/output"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	lg := u.log(&cmd).With(domainlog.Field("pipeline_phase", "build_image"))
	t0 := time.Now()

	if err := naokifile.Validate(cmd.Naokifile); err != nil {
		lg.Log(domainlog.NewInfo("build_image: validate failed", domainlog.Fields("err", truncateErr(err), "duration_ms", msSince(t0))))
		return Response{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	fp := naokifile.Fingerprint(cmd.Naokifile)
	lg.Log(domainlog.NewDebug("build_image: validate+fingerprint ok", domainlog.Fields("fingerprint_short", shorten(fp), "duration_ms", msSince(t0))))

	tEx := time.Now()
	if d, imageRef, found, err := u.builder.Exists(ctx, fp); err != nil {
		lg.Log(domainlog.NewDebug("build_image: exists check failed", domainlog.Fields("err", truncateErr(err), "duration_ms", msSince(tEx))))
		return Response{}, fmt.Errorf("%w: %w", ErrExists, err)
	} else if found {
		lg.Log(domainlog.NewInfo("build_image: cache hit", domainlog.Fields("digest", string(d), "duration_ms", msSince(tEx), "duration_total_ms", msSince(t0))))
		lg.Log(domainlog.NewDebug("build_image: skipped build/verify/publish", domainlog.Field("reason", "cached")))
		return Response{Digest: d, ImageRef: imageRef, Fingerprint: fp, Cached: true}, nil
	}
	lg.Log(domainlog.NewDebug("build_image: cache miss — building", domainlog.Field("duration_exists_ms", msSince(tEx))))

	tB := time.Now()
	buildImg := cmd.Naokifile.Image
	buildImg.Environment = cmd.Naokifile.MergedImageEnvironment()
	d, err := u.builder.Build(ctx, buildImg, fp)
	if err != nil {
		lg.Log(domainlog.NewInfo("build_image: build failed", domainlog.Fields("err", truncateErr(err), "duration_ms", msSince(tB), "duration_total_ms", msSince(t0))))
		return Response{}, fmt.Errorf("%w: %w", ErrBuild, err)
	}
	lg.Log(domainlog.NewDebug("build_image: build ok", domainlog.Fields("digest", string(d), "duration_ms", msSince(tB))))

	verify := cmd.Naokifile.Image.Verify
	lg.Log(domainlog.NewDebug("build_image: verify start", domainlog.Fields("verify_runs", len(naokifile.RunsSequential(verify)), "verify_cmds", verifyRunSummaries(verify))))
	tV := time.Now()
	if err := u.builder.Verify(ctx, d, verify); err != nil {
		lg.Log(domainlog.NewInfo("build_image: verify failed", domainlog.Fields("err", truncateErr(err), "verify_runs", len(naokifile.RunsSequential(verify)), "duration_ms", msSince(tV), "duration_total_ms", msSince(t0))))
		return Response{}, fmt.Errorf("%w: %w", ErrVerify, err)
	}
	lg.Log(domainlog.NewDebug("build_image: verify ok", domainlog.Field("duration_ms", msSince(tV))))

	tP := time.Now()
	imageRef, err := u.builder.Publish(ctx, d, fp, cmd.Naokifile.Tag)
	if err != nil {
		lg.Log(domainlog.NewInfo("build_image: publish failed", domainlog.Fields("err", truncateErr(err), "duration_ms", msSince(tP), "duration_total_ms", msSince(t0))))
		return Response{}, fmt.Errorf("%w: %w", ErrPublish, err)
	}
	lg.Log(domainlog.NewDebug("build_image: publish ok", domainlog.Field("duration_ms", msSince(tP))))

	// Publish must return a registry manifest digest in imageRef. Never persist
	// the Build()-time local Image.Id (same sha256: shape, not pullable from ECR).
	digestOut := ociDigestFromImageRef(imageRef)
	if digestOut == "" {
		lg.Log(domainlog.NewInfo("build_image: publish missing registry digest",
			domainlog.Fields("image_ref", imageRef, "duration_total_ms", msSince(t0))))
		return Response{}, fmt.Errorf("%w: publish imageRef missing registry manifest digest", ErrPublish)
	}
	if digestOut == d {
		lg.Log(domainlog.NewInfo("build_image: publish returned build-local digest",
			domainlog.Fields("digest", string(d), "duration_total_ms", msSince(t0))))
		return Response{}, fmt.Errorf("%w: publish returned build-local Image.Id, not registry digest", ErrPublish)
	}
	lg.Log(domainlog.NewInfo("build_image: image ready",
		domainlog.Fields("digest", string(digestOut), "fingerprint_short", shorten(fp), "duration_total_ms", msSince(t0)),
	))
	return Response{Digest: digestOut, ImageRef: imageRef, Fingerprint: fp}, nil
}

// ociDigestFromImageRef parses a canonical sha256 suffix from refs like
// host/ns/repo@sha256:… Used when the publisher returns manifest digests only
// in the combined reference string.
func ociDigestFromImageRef(imageRef string) output.Digest {
	i := strings.LastIndex(strings.TrimSpace(imageRef), "@")
	if i < 0 {
		return ""
	}
	d := strings.TrimSpace(imageRef[i+1:])
	if !strings.HasPrefix(d, "sha256:") {
		return ""
	}
	body := strings.TrimPrefix(d, "sha256:")
	if len(body) != 64 {
		return ""
	}
	for _, r := range body {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'f':
		default:
			return ""
		}
	}
	return output.Digest(d)
}

func verifyRunSummaries(script naokifile.Script) string {
	runs := naokifile.RunsSequential(script)
	if len(runs) == 0 {
		return ""
	}
	parts := make([]string, 0, len(runs))
	for i, s := range runs {
		if utf8.RuneCountInString(s) > 80 {
			r := []rune(s)
			s = string(r[:80]) + "…"
		}
		parts = append(parts, fmt.Sprintf("[%d]%s", i, s))
	}
	out := strings.Join(parts, "; ")
	if utf8.RuneCountInString(out) > 500 {
		r := []rune(out)
		return string(r[:500]) + "…"
	}
	return out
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

func shorten(s string) string {
	if s == "" {
		return ""
	}
	r := []rune(s)
	if len(r) <= 24 {
		return s
	}
	return string(r[:24]) + "…"
}

func truncateErr(err error) string {
	if err == nil {
		return ""
	}
	s := err.Error()
	if utf8.RuneCountInString(s) > 350 {
		r := []rune(s)
		return string(r[:350]) + "…"
	}
	return s
}
