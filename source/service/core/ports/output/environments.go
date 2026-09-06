package output

import "naokiagents/service/core/ports/output/pod"

// Runtime isolation ports live in package pod
// (naokiagents/service/core/ports/output/pod):
// EcosystemFactory, Ecosystem, Pod, Reaper, Operator, Tools, Driver.
//
// This package keeps product-facing ports such as EnvironmentRepository
// and shared infrastructure sentinel errors used outside the pod driver.

// Shared infra sentinels (also defined on pod for driver call sites).
var (
	ErrInfrastructure     = pod.ErrInfrastructure
	ErrRuntimeUnavailable = pod.ErrDriverUnavailable
	ErrResourceExhausted  = pod.ErrResourceExhausted
	ErrImageNotFound      = pod.ErrImageNotFound
)
