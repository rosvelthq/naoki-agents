package mcp

import (
	"fmt"
	"sort"
	"strings"

	"codara/core/lib/tools"
)

var (
	_ tools.Provider = (*Registry)(nil)
	_ tools.Sink     = (*Registry)(nil)
)

// Registry holds named MCP tools and dispatches by name.
type Registry struct {
	tools map[string]*tools.Tool
}

// NewRegistry creates an empty MCP tool registry.
func NewRegistry() *Registry {
	return &Registry{tools: make(map[string]*tools.Tool)}
}

// Add implements tools.Sink.
func (r *Registry) Add(t tools.Tool) {
	r.tools[t.Spec.Name] = &t
}

// Execute runs a tool by name.
func (r *Registry) Execute(call tools.Call) tools.Result {
	t, ok := r.tools[call.Tool]
	if !ok {
		return tools.Fail(call.Tool, "unknown MCP tool")
	}
	return t.Execute(call.Params)
}

// Specs returns tool specs sorted by category then name.
func (r *Registry) Specs() []tools.Spec {
	out := make([]tools.Spec, 0, len(r.tools))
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

// SystemPrompt returns markdown docs for all MCP tools.
func (r *Registry) SystemPrompt() string {
	specs := r.Specs()
	if len(specs) == 0 {
		return ""
	}
	grouped := make(map[string][]tools.Spec)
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

func titleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
