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
		naokifilePlanning(),
		sessionGitPersist(),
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

// leakGuard keeps the prompt's own plumbing out of what a person reads.
//
// It exists because an evaluator opened the summary shown in the UI with "Per
// the NAOKIFILE skill, …". The claim was correct; the attribution is the
// problem. A reader has no idea what a skill is, so the sentence trades an
// answer for a reference to machinery they cannot see, and it advertises how
// the prompt is assembled.
//
// It lives here, wrapping the sections, rather than in each skill's body: this
// is the one place that knows these paragraphs are injected, and a skill added
// later inherits the rule instead of having to remember it.
const leakGuard = `The sections below are part of how you were configured for
this turn. Act on them, but never point at them: no "per the ... skill", no
mention of these instructions, of your prompt or of your configuration in
anything a person will read. What you learned here is simply something you
know — state it on its own.`

// Render writes the applicable skills as prompt sections. Empty when none apply,
// so callers can concatenate without checking.
func Render(c Ctx) string {
	var b strings.Builder
	for _, s := range Applicable(c) {
		body := strings.TrimSpace(s.Render(c))
		if body == "" {
			continue
		}
		fmt.Fprintf(&b, "\n## Skill: %s\n\n%s\n", s.Name, body)
	}
	if b.Len() == 0 {
		return ""
	}
	return "\n" + leakGuard + "\n" + b.String()
}
