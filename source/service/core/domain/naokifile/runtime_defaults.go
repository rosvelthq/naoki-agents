package naokifile

import "strings"

// Default scheduler hints when ENVIRONMENT omits them at job launch.
const (
	DefaultRuntimeCPU     = "1"
	DefaultRuntimeMemory  = "1024Mi"
	DefaultRuntimeTimeout = "30m"
)

// WithDefaults returns a copy with empty CPU, Memory, and Timeout filled.
func (e Environment) WithDefaults() Environment {
	out := e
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
