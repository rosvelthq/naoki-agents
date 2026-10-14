package naokifile

import (
	"maps"
	"sort"
	"strings"
)

// Interpolate replaces ${VAR} and ${VAR:-default} using scopes in order
// (first match wins).
func Interpolate(raw string, scopes []map[string]string) (string, []string) {
	var b strings.Builder
	var gaps []string
	for i := 0; i < len(raw); {
		if raw[i] == '$' && i+1 < len(raw) && raw[i+1] == '{' {
			end := strings.IndexByte(raw[i+2:], '}')
			if end < 0 {
				b.WriteString(raw[i:])
				break
			}
			expr := raw[i+2 : i+2+end]
			i = i + 2 + end + 1

			name, def, hasDef := parseInterpToken(expr)
			if name == "" {
				b.WriteString("${")
				b.WriteString(expr)
				b.WriteString("}")
				continue
			}
			if v, ok := lookupScopes(scopes, name); ok {
				b.WriteString(v)
				continue
			}
			// Platform wiring the scopes don't carry (${nki.service.api.url},
			// ${NKI__SERVICE__API__URL}) only exists once the environment boots: the
			// boot-time NKI resolver fills it and honors the :-default there. Applying
			// the default here would always pick it.
			if isNkiReference(name) {
				b.WriteString("${")
				b.WriteString(expr)
				b.WriteString("}")
				continue
			}
			if hasDef {
				b.WriteString(def)
				continue
			}
			gaps = append(gaps, name)
		} else {
			b.WriteByte(raw[i])
			i++
		}
	}
	return b.String(), gaps
}

// ImageInterpScopes is the precedence chain for BUILD/VERIFY bodies and
// IMAGE ENVIRONMENT values.
func ImageInterpScopes(env Environment) []map[string]string {
	return []map[string]string{env.Arguments, env.Variables}
}

// ScriptInterpScopes is the precedence chain for WORKFLOWS SCRIPTS at runtime.
func ScriptInterpScopes(perJob, workflowsVars, imageVars, secrets map[string]string) []map[string]string {
	return []map[string]string{perJob, workflowsVars, imageVars, secrets}
}

// ResolveVariables interpolates every VARIABLES entry in order (sorted keys).
func ResolveVariables(env Environment, extraScopes []map[string]string) (map[string]string, []string) {
	if len(env.Variables) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(env.Variables))
	gapSet := map[string]struct{}{}
	resolved := map[string]string{}
	argScope := env.Arguments
	if len(extraScopes) > 0 {
		merged := map[string]string{}
		for k, v := range argScope {
			merged[k] = v
		}
		for _, s := range extraScopes {
			for k, v := range s {
				merged[k] = v
			}
		}
		argScope = merged
	}
	for _, k := range sortedMapKeys(env.Variables) {
		raw := env.Variables[k]
		val, gaps := Interpolate(raw, []map[string]string{resolved, argScope})
		out[k] = val
		resolved[k] = val
		for _, g := range gaps {
			gapSet[g] = struct{}{}
		}
	}
	return out, sortedGapKeys(gapSet)
}

// FlattenRuns expands a script to interpolated shell commands in order.
// PARALLEL children are emitted sequentially (build-time). SET bindings
// apply to following siblings and nested actions in the same container.
func FlattenRuns(script Script, scopes []map[string]string) ([]string, []string) {
	var runs []string
	gapSet := map[string]struct{}{}
	var walk func([]Action, map[string]string)
	walk = func(actions []Action, locals map[string]string) {
		for _, a := range actions {
			switch a.Kind {
			case ActionRun:
				merged := append([]map[string]string{locals}, scopes...)
				run, gaps := Interpolate(a.Run, merged)
				runs = append(runs, run)
				for _, g := range gaps {
					gapSet[g] = struct{}{}
				}
			case ActionSet:
				name, rawVal, ok := ParseSetBinding(a.Set)
				if !ok {
					continue
				}
				merged := append([]map[string]string{locals}, scopes...)
				val, gaps := Interpolate(rawVal, merged)
				locals[name] = val
				for _, g := range gaps {
					gapSet[g] = struct{}{}
				}
			case ActionStep, ActionParallel:
				childLocals := maps.Clone(locals)
				if childLocals == nil {
					childLocals = map[string]string{}
				}
				walk(a.Actions, childLocals)
			}
		}
	}
	walk(script, map[string]string{})
	return runs, sortedGapKeys(gapSet)
}

// isNkiReference reports a platform NKI reference in sugar (nki.…) or canonical (NKI__…) form.
func isNkiReference(name string) bool {
	return strings.HasPrefix(name, "nki.") || strings.HasPrefix(name, "NKI__")
}

func parseInterpToken(expr string) (name, def string, hasDef bool) {
	if idx := strings.Index(expr, ":-"); idx >= 0 {
		return expr[:idx], expr[idx+2:], true
	}
	if !isInterpIdentifier(expr) {
		return "", "", false
	}
	return expr, "", false
}

func isInterpIdentifier(s string) bool {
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

func lookupScopes(scopes []map[string]string, name string) (string, bool) {
	for _, s := range scopes {
		if v, ok := s[name]; ok {
			return v, true
		}
	}
	return "", false
}

func parseSetBinding(set string) (name, value string, ok bool) {
	set = strings.TrimSpace(set)
	i := strings.IndexByte(set, '=')
	if i <= 0 {
		return "", "", false
	}
	name = strings.TrimSpace(set[:i])
	value = set[i+1:]
	if name == "" {
		return "", "", false
	}
	return name, value, true
}

// ParseSetBinding parses SET action values (NAME=value).
func ParseSetBinding(set string) (name, value string, ok bool) {
	return parseSetBinding(set)
}

func sortedGapKeys(gapSet map[string]struct{}) []string {
	if len(gapSet) == 0 {
		return nil
	}
	out := make([]string, 0, len(gapSet))
	for k := range gapSet {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
