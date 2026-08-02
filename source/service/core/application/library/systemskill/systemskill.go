// Package systemskill holds the prompt units that ship with the product.
//
// The codebase already had two ways to put text in a system prompt, and neither
// fit a capability like NAOKIFILE authoring:
//
//   - Org skills and directives are rows in the database. They are conditional
//     (directives match on agent/project/repo/job kind) but they are content the
//     customer writes and maintains, and they cannot know which tools a given
//     turn actually mounted.
//   - Job frames are Go constants picked by job kind in promptresolver. They
//     ship with the product but are all-or-nothing per job kind: no name, no
//     conditions, and nothing lists them.
//
// A system skill is the missing third thing: defined in code, named, listable,
// and attached only when the turn can actually act on it.
//
// The rule that matters is Tools. A skill declares the tools it teaches, and it
// attaches only when every one of them is mounted. Because those names come from
// the tool packages' own Name constants, a skill cannot describe a tool that
// does not exist — that is a compile error, not a prompt that lies to the agent.
//
// A skill may declare no tools when it carries a fact rather than a procedure —
// something true about the repository whether or not the turn can act on it,
// which is what a planner needs. Such a skill must scope itself by JobKinds
// instead: every skill answers to one or the other, because a skill that
// answers to neither attaches to every turn forever. [Skill.Scoped] is the
// invariant, and the tests enforce it.
package systemskill

// Ctx is what a skill gets to decide whether it applies and what to say.
type Ctx struct {
	JobKind   string
	ProjectID string

	// ToolNames is the set of tools actually mounted for this turn, which is the
	// only honest source for what the agent can do.
	ToolNames map[string]bool
}

// NewCtx builds a Ctx from the tool names a turn resolved.
func NewCtx(jobKind, projectID string, toolNames []string) Ctx {
	set := make(map[string]bool, len(toolNames))
	for _, name := range toolNames {
		set[name] = true
	}
	return Ctx{JobKind: jobKind, ProjectID: projectID, ToolNames: set}
}

// HasTools reports whether every named tool is mounted.
func (c Ctx) HasTools(names ...string) bool {
	for _, name := range names {
		if !c.ToolNames[name] {
			return false
		}
	}
	return true
}

// Skill is one built-in prompt unit.
type Skill struct {
	// Slug is the stable identity, used by the API and by any future opt-out.
	Slug string
	// Name titles the section in the prompt.
	Name string
	// Description explains the skill in listings. Not sent to the model.
	Description string

	// Tools must all be mounted for the skill to attach. Populate from the tool
	// packages' Name constants so a rename or removal breaks the build.
	Tools []string
	// Mentions are tools the body may reference without requiring them, for
	// paragraphs that render only when the tool happens to be present. Same rule:
	// use the packages' Name constants. A skill may name nothing outside
	// Tools ∪ Mentions.
	Mentions []string
	// JobKinds narrows the skill to specific job kinds. Empty means any.
	JobKinds []string

	// Render produces the body. Ctx is passed so a skill can adapt to what is
	// actually available rather than describing a fixed world.
	Render func(Ctx) string
}

// Scoped reports whether the skill limits itself to some turns. A skill with
// neither tools nor job kinds would attach everywhere, forever — always a
// mistake, never a decision.
func (s Skill) Scoped() bool {
	return len(s.Tools) > 0 || len(s.JobKinds) > 0
}

// AppliesTo reports whether the skill attaches to this turn.
func (s Skill) AppliesTo(c Ctx) bool {
	if s.Render == nil {
		return false
	}
	if !c.HasTools(s.Tools...) {
		return false
	}
	if len(s.JobKinds) == 0 {
		return true
	}
	for _, kind := range s.JobKinds {
		if kind == c.JobKind {
			return true
		}
	}
	return false
}
