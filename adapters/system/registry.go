package system

import (
	"fmt"
	"sort"
	"strings"

	"codara/adapters/system/impl/agent"
	"codara/adapters/system/impl/fs"
	"codara/adapters/system/impl/shell"
	"codara/core/domain"
	"codara/core/ports"
)

// Ensure Registry implements the tool ports.
var (
	_ ports.ToolRegistry = (*Registry)(nil)
	_ ports.ToolExecutor = (*Registry)(nil)
)

// Registry holds named tools and dispatches by name (implements ports.ToolRegistry).
type Registry struct {
	tools map[string]*domain.Tool
}

// NewRegistry creates a registry and registers all built-in tools from adapters/system/impl.
func NewRegistry() *Registry {
	r := &Registry{tools: make(map[string]*domain.Tool)}
	fs.RegisterFilesystem(r)
	shell.RegisterShell(r)
	agent.RegisterAgent(r)
	return r
}

// Register adds a tool to the registry (implements ports.ToolRegistry).
func (r *Registry) Register(t domain.Tool) {
	r.tools[t.Spec.Name] = &t
}

// Execute runs the tool for the given call and returns the result.
func (r *Registry) Execute(call domain.ToolCall) domain.ToolResult {
	t, ok := r.tools[call.Tool]
	if !ok {
		return domain.ToolResult{
			Tool:    call.Tool,
			Success: false,
			Output:  fmt.Sprintf("unknown tool %q — respond with a valid tool name and params", call.Tool),
		}
	}
	return t.Execute(call.Params)
}

// Specs returns all tool specs, sorted by category then name.
func (r *Registry) Specs() []domain.ToolSpec {
	out := make([]domain.ToolSpec, 0, len(r.tools))
	for _, t := range r.tools {
		out = append(out, t.Spec)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Category != out[j].Category {
			return out[i].Category < out[j].Category
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// SystemPrompt returns markdown documentation for all tools, for use in the agent system prompt.
func (r *Registry) SystemPrompt() string {
	specs := r.Specs()
	grouped := make(map[string][]domain.ToolSpec)
	seenCat := make(map[string]bool)
	var categories []string
	for _, s := range specs {
		grouped[s.Category] = append(grouped[s.Category], s)
		if !seenCat[s.Category] {
			seenCat[s.Category] = true
			categories = append(categories, s.Category)
		}
	}
	sort.Strings(categories)

	var b strings.Builder
	b.WriteString("## Available Tools\n\n")
	b.WriteString("Respond with a single JSON object per turn:\n\n")
	b.WriteString("```json\n{\"tool\": \"<name>\", \"params\": {<parameters>}}\n```\n\n")

	for _, cat := range categories {
		specsInCat := grouped[cat]
		if len(specsInCat) == 0 {
			continue
		}
		b.WriteString("### " + titleCase(cat) + "\n\n")
		for _, s := range specsInCat {
			b.WriteString(fmt.Sprintf("**%s** — %s\n", s.Name, s.Description))
			for _, p := range s.Parameters {
				req := ""
				if p.Required {
					req = ", required"
				}
				b.WriteString(fmt.Sprintf("  - `%s` (%s%s): %s\n", p.Name, p.Type, req, p.Description))
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// titleCase returns the string with first letter uppercase, rest unchanged.
func titleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
