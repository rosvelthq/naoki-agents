package system

import (
	"fmt"
	"io"
	"sort"
	"strings"

	"codara/adapters/system/tools/agent"
	"codara/adapters/system/tools/fs"
	"codara/adapters/system/tools/git"
	"codara/adapters/system/tools/project"
	"codara/adapters/system/tools/shell"
	"codara/adapters/system/tools/user"
	"codara/adapters/system/tools/web"
	"codara/core/lib/tools"
)

// Ensure Registry implements the tool ports.
var (
	_ tools.Provider = (*Registry)(nil)
	_ tools.Sink     = (*Registry)(nil)
)

// Registry holds named tools and dispatches by name (implements ToolProvider and ToolSink).
type Registry struct {
	tools map[string]*tools.Tool
}

// NewRegistry creates a registry and registers all built-in tools from adapters/system/tools.
// stdin and stderr are used by the interactive user tools (ask_user, present_plan).
// Pass os.Stdin and os.Stderr from the presentation layer.
func NewRegistry(stdin io.Reader, stderr io.Writer) *Registry {
	r := &Registry{tools: make(map[string]*tools.Tool)}
	fs.RegisterFilesystem(r)
	shell.RegisterShell(r)
	git.RegisterGit(r)
	project.RegisterProject(r)
	agent.RegisterAgent(r)
	user.RegisterUser(r, stdin, stderr)
	web.RegisterWeb(r)
	return r
}

// Add implements ToolSink: collect a tool from a contributor (fs, shell, agent, etc.).
func (r *Registry) Add(t tools.Tool) {
	r.tools[t.Spec.Name] = &t
}

// Execute runs the tool for the given call and returns the result.
func (r *Registry) Execute(call tools.Call) tools.Result {
	t, ok := r.tools[call.Tool]
	if !ok {
		return tools.Result{
			Tool:    call.Tool,
			Success: false,
			Output:  fmt.Sprintf("unknown tool %q — respond with a valid tool name and params", call.Tool),
		}
	}
	return t.Execute(call.Params)
}

// Specs returns all tool specs, sorted by category then name.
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

// SystemPrompt returns markdown documentation for all tools, for use in the agent system prompt.
func (r *Registry) SystemPrompt() string {
	specs := r.Specs()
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
