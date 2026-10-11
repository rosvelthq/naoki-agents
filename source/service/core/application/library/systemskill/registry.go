package systemskill

import (
	"fmt"
	"strings"
)

// All returns every built-in skill, in prompt order.
//
// Order is deliberate and stable: it is the order sections appear in the system
// prompt, so adding a skill in the middle rewrites prompts for existing agents.
// Append.
func All() []Skill {
	return []Skill{
		naokifileAuthoring(),
	}
}

// Applicable filters All() down to the skills that attach to this turn.
func Applicable(c Ctx) []Skill {
	all := All()
	out := make([]Skill, 0, len(all))
	for _, s := range all {
		if s.AppliesTo(c) {
			out = append(out, s)
		}
	}
	return out
}

// Preview renders a skill as it appears when it does apply, so an operator can
// read what agents are actually told without reproducing a job's tool surface.
func Preview(s Skill) string {
	if s.Render == nil {
		return ""
	}
	jobKind := ""
	if len(s.JobKinds) > 0 {
		jobKind = s.JobKinds[0]
	}
	return strings.TrimSpace(s.Render(NewCtx(jobKind, "", s.Tools)))
}

// Render writes the applicable skills as prompt sections. Empty when none apply,
// so callers can concatenate without checking.
func Render(c Ctx) string {
	skills := Applicable(c)
	if len(skills) == 0 {
		return ""
	}
	var b strings.Builder
	for _, s := range skills {
		body := strings.TrimSpace(s.Render(c))
		if body == "" {
			continue
		}
		fmt.Fprintf(&b, "\n## Skill: %s\n\n%s\n", s.Name, body)
	}
	return b.String()
}
