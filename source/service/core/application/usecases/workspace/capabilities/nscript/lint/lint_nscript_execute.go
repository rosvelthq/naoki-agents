package lint

import (
	"context"
	"fmt"
	"strings"

	"naokiagents/service/core/application/library/findings"
	"naokiagents/service/core/domain/naokifile"
)

func (u *UseCase) Execute(_ context.Context, cmd Command) (Response, error) {
	if len(cmd.Scripts) == 0 {
		return Response{}, fmt.Errorf("lint nscript: at least one script is required")
	}

	out := make([]findings.Finding, 0, len(cmd.Scripts))
	for i, text := range cmd.Scripts {
		where := fmt.Sprintf("script[%d]", i)
		script, err := u.codec.ParseScript([]byte(text), where)
		if err != nil {
			out = append(out, findings.Finding{
				Index:    i,
				Message:  err.Error(),
				Severity: findings.SeverityError,
			})
			continue
		}
		if err := naokifile.ValidateScript(where, script); err != nil {
			out = append(out, findings.Finding{
				Index:    i,
				Message:  err.Error(),
				Severity: findings.SeverityError,
			})
			continue
		}
		out = append(out, unresolved(i, script, cmd.Variables)...)
	}

	return Response{
		OK:       !findings.HasErrors(out),
		Findings: out,
	}, nil
}

// unresolved walks script and reports every ${VAR} that no scope can satisfy.
//
// SET actions contribute to the scope for the actions that follow them, which
// mirrors how the shell-steps runner resolves a script at run time: a RUN may
// legitimately depend on a variable an earlier SET introduced.
func unresolved(index int, script naokifile.Script, variables map[string]string) []findings.Finding {
	local := make(map[string]string, len(variables))

	var out []findings.Finding
	var walk func(prefix string, actions []naokifile.Action)
	walk = func(prefix string, actions []naokifile.Action) {
		for i, a := range actions {
			scopes := []map[string]string{local, variables}
			switch a.Kind {
			case naokifile.ActionRun:
				path := fmt.Sprintf("%s[%d].RUN", prefix, i)
				if _, gaps := naokifile.Interpolate(a.Run, scopes); len(gaps) > 0 {
					out = append(out, findings.Finding{
						Index:    index,
						Path:     path,
						Message:  "unresolved variable(s): " + strings.Join(gaps, ", "),
						Severity: findings.SeverityWarning,
					})
				}
			case naokifile.ActionSet:
				resolved, gaps := naokifile.Interpolate(a.Set, scopes)
				if len(gaps) > 0 {
					out = append(out, findings.Finding{
						Index:    index,
						Path:     fmt.Sprintf("%s[%d].SET", prefix, i),
						Message:  "unresolved variable(s): " + strings.Join(gaps, ", "),
						Severity: findings.SeverityWarning,
					})
				}
				if k, v, ok := strings.Cut(resolved, "="); ok {
					local[strings.TrimSpace(k)] = v
				}
			case naokifile.ActionStep:
				walk(fmt.Sprintf("%s[%d].STEP.%s", prefix, i, a.Label), a.Actions)
			case naokifile.ActionParallel:
				// Branches run concurrently, so a SET in one branch must not be
				// assumed visible in another. Scoping that precisely would need
				// per-branch copies; reporting against the shared scope only
				// risks a missed warning, never a false one.
				walk(fmt.Sprintf("%s[%d].PARALLEL.%s", prefix, i, a.Label), a.Actions)
			}
		}
	}
	walk("", script)
	return out
}
