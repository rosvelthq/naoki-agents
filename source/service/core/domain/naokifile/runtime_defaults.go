package naokifile

import "strings"

// Default WORKFLOWS.RUNTIME hints when the NAOKIFILE omits them.
const (
	DefaultRuntimeCPU     = "1"
	DefaultRuntimeMemory  = "1024Mi"
	DefaultRuntimeTimeout = "30m"
)

// WithDefaults returns a copy of r with empty CPU, Memory, and Timeout
// filled from the platform defaults above.
func (r Runtime) WithDefaults() Runtime {
	out := r
	if strings.TrimSpace(out.CPU) == "" {
		out.CPU = DefaultRuntimeCPU
	}
	if strings.TrimSpace(out.Memory) == "" {
		out.Memory = DefaultRuntimeMemory
	}
	if strings.TrimSpace(out.Timeout) == "" {
		out.Timeout = DefaultRuntimeTimeout
	}
	return out
}
