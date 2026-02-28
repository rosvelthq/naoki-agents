package ports

import "codara/core/domain"

// ToolRegistry is the port for registering and looking up tools (implemented by adapters/system).
type ToolRegistry interface {
	Register(t domain.Tool)
}
