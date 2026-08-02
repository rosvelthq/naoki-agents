package lint

import (
	"context"
	"fmt"

	"naokiagents/service/core/application/library/findings"
	"naokiagents/service/core/domain/naokifile"
)

func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if len(cmd.Naokifiles) == 0 {
		return Response{}, fmt.Errorf("lint naokifile: at least one NAOKIFILE is required")
	}

	out := make([]findings.Finding, 0, len(cmd.Naokifiles))
	fingerprints := make(map[int]string, len(cmd.Naokifiles))

	for i, text := range cmd.Naokifiles {
		res, err := u.parser.Parse(ctx, []byte(text))
		if err != nil {
			// Unparseable: nothing further to say about this document, but the
			// remaining ones still get linted.
			out = append(out, findings.Finding{
				Index:    i,
				Message:  err.Error(),
				Severity: findings.SeverityError,
			})
			continue
		}
		fingerprints[i] = naokifile.Fingerprint(res.Naokifile)

		// Validate is all-or-nothing and returns the first violation, so a
		// document yields at most one error finding per run.
		if err := naokifile.Validate(res.Naokifile); err != nil {
			out = append(out, findings.Finding{
				Index:    i,
				Message:  err.Error(),
				Severity: findings.SeverityError,
			})
		}
		for _, w := range naokifile.Lint(res.Naokifile) {
			out = append(out, findings.Finding{
				Index:    i,
				Path:     w.Path,
				Message:  w.Message,
				Severity: findings.SeverityWarning,
			})
		}
	}

	return Response{
		OK:           !findings.HasErrors(out),
		Findings:     out,
		Fingerprints: fingerprints,
	}, nil
}
