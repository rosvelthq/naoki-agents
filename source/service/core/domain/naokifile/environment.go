package naokifile

import "strings"

// Environment is scoped configuration under $root, IMAGE, or WORKFLOWS.
type Environment struct {
	Arguments map[string]string `json:"arguments,omitempty"`
	Variables map[string]string `json:"variables,omitempty"`
	CPU       string            `json:"cpu,omitempty"`
	Memory    string            `json:"memory,omitempty"`
	Timeout   string            `json:"timeout,omitempty"`
}

// IsZero reports whether the block carries no keys.
func (e Environment) IsZero() bool {
	return len(e.Arguments) == 0 && len(e.Variables) == 0 &&
		strings.TrimSpace(e.CPU) == "" &&
		strings.TrimSpace(e.Memory) == "" &&
		strings.TrimSpace(e.Timeout) == ""
}

// Merge returns base with override applied per key (child wins).
func (e Environment) Merge(override Environment) Environment {
	out := e
	if len(override.Arguments) > 0 {
		if out.Arguments == nil {
			out.Arguments = make(map[string]string, len(override.Arguments))
		}
		for k, v := range override.Arguments {
			out.Arguments[k] = v
		}
	}
	if len(override.Variables) > 0 {
		if out.Variables == nil {
			out.Variables = make(map[string]string, len(override.Variables))
		}
		for k, v := range override.Variables {
			out.Variables[k] = v
		}
	}
	if s := strings.TrimSpace(override.CPU); s != "" {
		out.CPU = override.CPU
	}
	if s := strings.TrimSpace(override.Memory); s != "" {
		out.Memory = override.Memory
	}
	if s := strings.TrimSpace(override.Timeout); s != "" {
		out.Timeout = override.Timeout
	}
	return out
}

// MergedImageEnvironment merges $root then IMAGE scopes.
func (n Naokifile) MergedImageEnvironment() Environment {
	return n.Environment.Merge(n.Image.Environment)
}

// MergedWorkflowsEnvironment merges $root then WORKFLOWS scopes.
func (n Naokifile) MergedWorkflowsEnvironment() Environment {
	return n.Environment.Merge(n.Workflows.Environment)
}
