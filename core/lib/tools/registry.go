package tools

import (
	"fmt"
	"sort"
	"strings"
)

// Ensure Registry implements Provider.
var _ Provider = (*Registry)(nil)

// Registry composes multiple Providers into one.
type Registry struct {
	providers []Provider
	specs     []Spec
	byName    map[string]Provider
}

// Specs returns all specs from all providers, merged and sorted by category then name.
func (r *Registry) Specs() []Spec {
	if r.specs != nil {
		return r.specs
	}
	seen := make(map[string]bool)
	var out []Spec
	for _, p := range r.providers {
		for _, s := range p.Specs() {
			if seen[s.Name] {
				continue
			}
			seen[s.Name] = true
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Category != out[j].Category {
			return out[i].Category < out[j].Category
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Execute dispatches to the first provider that has the tool.
func (r *Registry) Execute(call Call) Result {
	if r.byName == nil {
		r.buildByName()
	}
	p, ok := r.byName[call.Tool]
	if !ok {
		return Result{
			Tool:    call.Tool,
			Success: false,
			Output:  fmt.Sprintf("unknown tool %q — respond with a valid tool name and params", call.Tool),
		}
	}
	return p.Execute(call)
}

func (r *Registry) buildByName() {
	r.byName = make(map[string]Provider)
	for _, p := range r.providers {
		for _, s := range p.Specs() {
			if _, exists := r.byName[s.Name]; !exists {
				r.byName[s.Name] = p
			}
		}
	}
}

// SystemPrompt concatenates tool documentation from all providers.
func (r *Registry) SystemPrompt() string {
	var b strings.Builder
	for i, p := range r.providers {
		if s := p.SystemPrompt(); s != "" {
			if i > 0 {
				b.WriteString("\n\n")
			}
			b.WriteString(strings.TrimSuffix(s, "\n"))
		}
	}
	return b.String()
}
