package memorytools

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"

	"naokiagents/service/core/application/library/memory/repoprofile"
	agentlooptools "naokiagents/service/core/application/library/tools"
	"naokiagents/service/core/application/library/tools/definition"
	"naokiagents/service/core/domain/memory"
	"naokiagents/service/core/ports/output"
)

const SetRepoProfileName = "set_repo_profile"

// RepoProfileBuffer is owned by one profile run. Each call fills the sections
// it carries; a later value for a section replaces the earlier one. The runner
// persists it only after the loop has ended.
type RepoProfileBuffer struct {
	Overview string
	// Sections maps a section title to its text.
	Sections map[string]string
}

// Empty reports whether nothing was saved.
func (b *RepoProfileBuffer) Empty() bool {
	return b == nil || (strings.TrimSpace(b.Overview) == "" && len(b.Sections) == 0)
}

// SetRepoProfile is set_repo_profile.
type SetRepoProfile struct {
	buffer *RepoProfileBuffer
}

var _ agentlooptools.Tool = (*SetRepoProfile)(nil)

func NewSetRepoProfile(buffer *RepoProfileBuffer) *SetRepoProfile {
	return &SetRepoProfile{buffer: buffer}
}

func (*SetRepoProfile) Schema() output.ToolSchema {
	props := map[string]*definition.ToolSchema{
		repoprofile.OverviewKey: {Type: definition.SchemaString, MaxLength: definition.Ptr(repoprofile.OverviewMax),
			Description: "Repository map: what this repository is, its main parts and entry points."},
	}
	for _, s := range repoprofile.Sections {
		props[s.Key] = &definition.ToolSchema{Type: definition.SchemaString, MaxLength: definition.Ptr(repoprofile.SectionMax),
			Description: s.Title + ": " + s.Hint + ". Short facts with concrete paths."}
	}
	return definition.MustOutput(definition.ToolDefinition{
		Name: SetRepoProfileName,
		Description: "Save one or more sections of the repository profile. Pass only the sections you have; " +
			"a later call replaces a section saved earlier. Everything is stored when the run ends.",
		Parameters: definition.ToolSchema{Type: definition.SchemaObject, Properties: props, AdditionalProperties: definition.Ptr(false)},
	})
}

func (t *SetRepoProfile) Execute(_ context.Context, call output.LLMToolCall) (agentlooptools.ToolOutput, error) {
	var args map[string]string
	if err := json.Unmarshal(call.Arguments, &args); err != nil {
		return text(fmt.Sprintf("invalid arguments: %v", err)), nil
	}
	var saved, problems []string
	for _, key := range sortedKeys(args) {
		value := strings.TrimSpace(args[key])
		if value == "" {
			continue
		}
		title, max, known := field(key)
		if !known {
			problems = append(problems, fmt.Sprintf("%s is not a profile section", key))
			continue
		}
		if utf8.RuneCountInString(value) > max {
			problems = append(problems, fmt.Sprintf("%s must be at most %d characters", key, max))
			continue
		}
		if _, found := memory.Scrub(value); found {
			problems = append(problems, fmt.Sprintf("%s looks like it contains a secret; rewrite it without the value", key))
			continue
		}
		if key == repoprofile.OverviewKey {
			t.buffer.Overview = value
		} else {
			if t.buffer.Sections == nil {
				t.buffer.Sections = map[string]string{}
			}
			t.buffer.Sections[title] = value
		}
		saved = append(saved, key)
	}
	if len(saved) == 0 && len(problems) == 0 {
		return text("nothing to save: pass at least one section"), nil
	}
	var b strings.Builder
	if len(saved) > 0 {
		fmt.Fprintf(&b, "saved: %s", strings.Join(saved, ", "))
	}
	if len(problems) > 0 {
		if b.Len() > 0 {
			b.WriteString("; ")
		}
		fmt.Fprintf(&b, "not saved: %s", strings.Join(problems, "; "))
	}
	if missing := t.missing(); len(missing) > 0 {
		fmt.Fprintf(&b, ". Not yet saved: %s (skip any that do not apply)", strings.Join(missing, ", "))
	}
	return text(b.String()), nil
}

func (*SetRepoProfile) ToHumanString(call output.LLMToolCall) string {
	var args map[string]json.RawMessage
	if json.Unmarshal(call.Arguments, &args) != nil || len(args) == 0 {
		return SetRepoProfileName
	}
	return SetRepoProfileName + ": " + clip(strings.Join(sortedKeys(args), ", "), humanMax)
}

func (t *SetRepoProfile) missing() []string {
	var out []string
	if strings.TrimSpace(t.buffer.Overview) == "" {
		out = append(out, repoprofile.OverviewKey)
	}
	for _, s := range repoprofile.Sections {
		if _, ok := t.buffer.Sections[s.Title]; !ok {
			out = append(out, s.Key)
		}
	}
	return out
}

// field resolves a tool argument to the note title it fills and its cap.
func field(key string) (title string, max int, ok bool) {
	if key == repoprofile.OverviewKey {
		return "", repoprofile.OverviewMax, true
	}
	s, ok := repoprofile.ByKey(key)
	return s.Title, repoprofile.SectionMax, ok
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
