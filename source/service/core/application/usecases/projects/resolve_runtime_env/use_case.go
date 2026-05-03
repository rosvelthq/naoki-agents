package resolve_runtime_env

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

// UseCase is the SCRIPTS-scope resolver. It consumes the vault for
// secret resolution; per-job overrides are passed in by the caller.
type UseCase struct {
	vault output.ProjectSecretVault
}

var _ interfaces.UseCase[Command, Response] = (*UseCase)(nil)

// NewUseCase constructs the resolver with its single collaborator.
func NewUseCase(vault output.ProjectSecretVault) *UseCase {
	return &UseCase{vault: vault}
}

// Execute runs the resolver. It proceeds in three phases:
//
//  1. Resolve all RUNTIME.SECRETS references in one vault batch — gaps
//     come back in UnresolvedRefs.
//  2. Build the resolution scopes per the SCRIPTS scope order
//     (per-job overrides → RUNTIME.ENVS → IMAGE.ENVS → resolved
//     SECRETS) and interpolate every RUNTIME.ENVS value against them.
//     Tokens with no value and no default land in UnboundEnvVars.
//  3. Compose EnvValues — RUNTIME.ENVS resolved values plus any
//     per-job override keys not already shadowed.
//
// Resolution gaps are reported as data, not errors. Errors are reserved
// for vault-transport / I/O failures.
func (u *UseCase) Execute(ctx context.Context, cmd Command) (Response, error) {
	if cmd.ProjectID == "" {
		return Response{}, fmt.Errorf("resolve_runtime_env: project_id is required")
	}

	// Phase 1: secrets.
	refs := uniqueSortedValues(cmd.Runtime.Secrets)
	var (
		resolved map[string]string
		missing  []string
	)
	if len(refs) > 0 {
		if u.vault == nil {
			// No vault wired (NAOKI_PROJECT_SECRETS_KEY unset). Treat
			// every declared reference as missing so the caller can
			// surface "awaiting_configuration" instead of erroring.
			missing = refs
		} else {
			res, err := u.vault.Resolve(ctx, cmd.ProjectID, refs)
			if err != nil {
				return Response{}, fmt.Errorf("resolve_runtime_env: vault: %w", err)
			}
			resolved = res.Values
			missing = res.Missing
		}
	}

	// secretValues maps SCRIPTS-visible name → cleartext (after a
	// reference's value comes back from the vault). Missing references
	// are not present here; their names land in UnresolvedRefs below.
	secretValues := make(map[string]string, len(cmd.Runtime.Secrets))
	missingSet := make(map[string]struct{}, len(missing))
	for _, ref := range missing {
		missingSet[ref] = struct{}{}
	}
	var unresolvedNames []string
	for name, ref := range cmd.Runtime.Secrets {
		if _, gone := missingSet[ref]; gone {
			unresolvedNames = append(unresolvedNames, name)
			continue
		}
		if v, ok := resolved[ref]; ok {
			secretValues[name] = v
		}
	}
	sort.Strings(unresolvedNames)

	// Phase 2: interpolation. RUNTIME.ENVS values resolve against a
	// strict subset of the SCRIPTS scope: per-job overrides, IMAGE.ENVS,
	// and resolved secrets. RUNTIME.ENVS keys explicitly do NOT see
	// each other — that keeps the shell-style `${X:-default}` idiom
	// working when `X` is also the key being defined (otherwise the
	// raw value would self-reference). Cross-key dependency inside
	// RUNTIME.ENVS is intentionally out of scope; if a project needs
	// `B=${A}` it should set both via per-job overrides.
	envValues := make(map[string]string, len(cmd.Runtime.Envs))
	var unbound []string
	unboundSet := map[string]struct{}{}
	for _, name := range sortedKeys(cmd.Runtime.Envs) {
		raw := cmd.Runtime.Envs[name]
		val, gaps := interpolate(raw, []map[string]string{
			cmd.PerJobOverrides,
			cmd.Image.Envs,
			secretValues,
		})
		// Per-job override of a RUNTIME.ENVS key wins outright (scope 1).
		if v, ok := cmd.PerJobOverrides[name]; ok {
			val = v
			gaps = nil
		}
		envValues[name] = val
		for _, g := range gaps {
			if _, dup := unboundSet[g]; !dup {
				unboundSet[g] = struct{}{}
				unbound = append(unbound, g)
			}
		}
	}
	// Phase 3: pull in per-job overrides that did not shadow a
	// RUNTIME.ENVS key — the spec puts overrides in the topmost scope,
	// so they're visible at runtime even if the NAOKIFILE didn't
	// declare them.
	for k, v := range cmd.PerJobOverrides {
		if _, declared := envValues[k]; !declared {
			envValues[k] = v
		}
	}
	sort.Strings(unbound)

	return Response{
		EnvValues:      envValues,
		SecretValues:   secretValues,
		UnboundEnvVars: unbound,
		UnresolvedRefs: unresolvedNames,
	}, nil
}

// interpolate evaluates `${VAR}` / `${VAR:-default}` substrings in raw
// against the supplied scopes (first match wins). Tokens with no value
// in any scope and no default are returned in `gaps` and are replaced
// in the output with the empty string. Other shell forms (`$VAR`,
// `${VAR:?msg}`, command substitution) pass through verbatim per spec.
func interpolate(raw string, scopes []map[string]string) (string, []string) {
	var b strings.Builder
	var gaps []string
	for i := 0; i < len(raw); {
		if raw[i] == '$' && i+1 < len(raw) && raw[i+1] == '{' {
			end := strings.IndexByte(raw[i+2:], '}')
			if end < 0 {
				// Unterminated `${...` — emit verbatim and stop scanning.
				b.WriteString(raw[i:])
				break
			}
			expr := raw[i+2 : i+2+end]
			i = i + 2 + end + 1

			name, def, hasDef := parseToken(expr)
			if name == "" {
				// `${}` / `${:-default}` — not a known form; emit literally.
				b.WriteString("${")
				b.WriteString(expr)
				b.WriteString("}")
				continue
			}
			if v, ok := lookup(scopes, name); ok {
				b.WriteString(v)
				continue
			}
			if hasDef {
				b.WriteString(def)
				continue
			}
			gaps = append(gaps, name)
			// unbound: emit empty (the spec treats this as a runtime
			// error surfaced before the step executes; the resolver
			// just records the gap and lets the caller decide).
		} else {
			b.WriteByte(raw[i])
			i++
		}
	}
	return b.String(), gaps
}

// parseToken splits a `${...}` body into name and optional default.
// Recognises `VAR` and `VAR:-default`; anything else returns ("", "", false).
func parseToken(expr string) (name, def string, hasDef bool) {
	if idx := strings.Index(expr, ":-"); idx >= 0 {
		return expr[:idx], expr[idx+2:], true
	}
	// Plain `VAR`. Validate it looks like an identifier so something
	// like `${VAR:?msg}` falls through to verbatim emission.
	if !isIdentifier(expr) {
		return "", "", false
	}
	return expr, "", false
}

func isIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if r == '_' || (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
			continue
		}
		if i > 0 && r >= '0' && r <= '9' {
			continue
		}
		return false
	}
	return true
}

func lookup(scopes []map[string]string, name string) (string, bool) {
	for _, s := range scopes {
		if v, ok := s[name]; ok {
			return v, true
		}
	}
	return "", false
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// uniqueSortedValues returns the de-duplicated, lexically sorted set of
// values from a string-string map. Used to de-dupe secret references
// before sending to the vault.
func uniqueSortedValues(m map[string]string) []string {
	seen := make(map[string]struct{}, len(m))
	out := make([]string, 0, len(m))
	for _, v := range m {
		if _, dup := seen[v]; dup {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}
