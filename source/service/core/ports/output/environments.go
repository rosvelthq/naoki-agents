package output

import "naokiagents/service/core/ports/output/pod"

// This package keeps product-facing ports such as EnvironmentRepository.
//
// Runtime isolation is not described here any more: the contract is
// naokiagents/services/ecosystem. Package pod is the legacy in-process port
// that still declares the sentinels below, and it dies when the drivers move
// under the service.

// Shared infra sentinels, re-exported for the application code that matches on
// them outside the drivers (see interfaces.IsWorkerCrashClass, which matches on
// all three side by side). Drivers match on pod directly; a sentinel with no
// call site outside them does not belong here.
var (
	ErrInfrastructure     = pod.ErrInfrastructure
	ErrRuntimeUnavailable = pod.ErrDriverUnavailable
	ErrResourceExhausted  = pod.ErrResourceExhausted
)
