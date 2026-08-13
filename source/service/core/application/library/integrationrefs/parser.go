package integrationrefs

import (
	"fmt"
	"regexp"
	"strings"

	"naokiagents/service/core/domain/integration"
	"naokiagents/service/core/domain/naokifile"
)

var (
	bracedPattern = regexp.MustCompile(`\$\{int\.([a-z0-9]+(?:-[a-z0-9]+)*)\.([a-z0-9]+(?:-[a-z0-9]+)*)(:-[^}]*)?\}`)
	plainPattern  = regexp.MustCompile(`\$int\.([a-z0-9]+(?:-[a-z0-9]+)*)\.([a-z0-9]+(?:-[a-z0-9]+)*)`)
	anyIntToken   = regexp.MustCompile(`\$\{?int\.[^\s;,)]+`)
)

type ParsedReference struct {
	Ordinal   int
	Slug      string
	OutputKey string
	Fallback  string
	Start     int
	End       int
}

func ParseTemplate(value string) ([]ParsedReference, error) {
	type match struct {
		start, end             int
		slug, output, fallback string
	}
	matches := make([]match, 0)
	for _, indices := range bracedPattern.FindAllStringSubmatchIndex(value, -1) {
		fallback := ""
		if indices[6] >= 0 {
			fallback = value[indices[6]+2 : indices[7]]
		}
		matches = append(matches, match{indices[0], indices[1], value[indices[2]:indices[3]], value[indices[4]:indices[5]], fallback})
	}
	for _, indices := range plainPattern.FindAllStringSubmatchIndex(value, -1) {
		overlaps := false
		for _, existing := range matches {
			if indices[0] >= existing.start && indices[0] < existing.end {
				overlaps = true
				break
			}
		}
		if !overlaps {
			matches = append(matches, match{start: indices[0], end: indices[1], slug: value[indices[2]:indices[3]], output: value[indices[4]:indices[5]]})
		}
	}
	for _, indices := range anyIntToken.FindAllStringIndex(value, -1) {
		token := value[indices[0]:indices[1]]
		covered := false
		for _, existing := range matches {
			if indices[0] >= existing.start && indices[0] < existing.end {
				covered = true
				break
			}
		}
		if !covered && !bracedPattern.MatchString(token) && !plainPattern.MatchString(token) {
			return nil, fmt.Errorf("invalid integration reference %q", token)
		}
	}
	for i := 0; i < len(matches); i++ {
		for j := i + 1; j < len(matches); j++ {
			if matches[j].start < matches[i].start {
				matches[i], matches[j] = matches[j], matches[i]
			}
		}
	}
	out := make([]ParsedReference, len(matches))
	for i, item := range matches {
		out[i] = ParsedReference{Ordinal: i, Slug: item.slug, OutputKey: item.output, Fallback: item.fallback, Start: item.start, End: item.end}
	}
	return out, nil
}

func Flatten(value string) (string, error) {
	refs, err := ParseTemplate(value)
	if err != nil {
		return "", err
	}
	if len(refs) == 0 {
		return value, nil
	}
	var out strings.Builder
	last := 0
	for _, ref := range refs {
		canonical, err := integration.CanonicalName(ref.Slug, ref.OutputKey)
		if err != nil {
			return "", err
		}
		out.WriteString(value[last:ref.Start])
		raw := value[ref.Start:ref.End]
		switch {
		case strings.HasPrefix(raw, "${"):
			out.WriteString("${" + canonical)
			if ref.Fallback != "" {
				out.WriteString(":-" + ref.Fallback)
			}
			out.WriteByte('}')
		default:
			out.WriteByte('$')
			out.WriteString(canonical)
		}
		last = ref.End
	}
	out.WriteString(value[last:])
	return out.String(), nil
}

// InterpolateScript flattens int.* sugar while keeping canonical INT__* tokens
// for the container shell. In particular, a sensitive value never becomes part
// of the command string passed to Exec or command-oriented logs.
func InterpolateScript(value string, scopes []map[string]string) (string, []string, error) {
	flattened, err := Flatten(value)
	if err != nil {
		return "", nil, err
	}
	type protectedToken struct {
		placeholder string
		value       string
	}
	var protected []protectedToken
	canonical := regexp.MustCompile(`\$\{INT__[A-Z0-9_]+(?::-[^}]*)?\}`)
	masked := canonical.ReplaceAllStringFunc(flattened, func(token string) string {
		placeholder := fmt.Sprintf("__NAOKI_INT_REF_%d__", len(protected))
		protected = append(protected, protectedToken{placeholder: placeholder, value: token})
		return placeholder
	})
	resolved, gaps := naokifile.Interpolate(masked, scopes)
	for _, token := range protected {
		resolved = strings.ReplaceAll(resolved, token.placeholder, token.value)
	}
	return resolved, gaps, nil
}

// RuntimeTemplates returns the RUN and SET bodies that can request integration
// outputs at runtime. It intentionally excludes IMAGE BUILD/VERIFY: those are
// immutable image-build inputs and have no ticket scope.
func RuntimeTemplates(n naokifile.Naokifile) []string {
	var out []string
	var walk func(naokifile.Script)
	walk = func(script naokifile.Script) {
		for _, action := range script {
			switch action.Kind {
			case naokifile.ActionRun:
				out = append(out, action.Run)
			case naokifile.ActionSet:
				out = append(out, action.Set)
			case naokifile.ActionStep, naokifile.ActionParallel:
				walk(action.Actions)
			}
		}
	}
	for _, script := range n.Workflows.Scripts {
		walk(script)
	}
	return out
}
