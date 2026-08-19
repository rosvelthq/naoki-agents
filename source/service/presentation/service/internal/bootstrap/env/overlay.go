package env

import (
	"sync/atomic"

	"naokiagents/service/core/domain/appvars"
)

type OverlayEntry = appvars.Entry

var activeRegistry atomic.Pointer[appvars.Registry]

func init() {
	activeRegistry.Store(appvars.NewRegistry())
}

// SetRegistry installs the process registry used by the GetString facade.
func SetRegistry(registry *appvars.Registry) {
	if registry == nil {
		panic("env: appvars registry is required")
	}
	activeRegistry.Store(registry)
}

func registry() *appvars.Registry {
	return activeRegistry.Load()
}

// OverlaySnapshot returns a copy for tests.
func OverlaySnapshot() map[string]OverlayEntry {
	return registry().Entries()
}
