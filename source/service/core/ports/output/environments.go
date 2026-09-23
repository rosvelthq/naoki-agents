package output

import "errors"

// This package keeps product-facing ports such as EnvironmentRepository.
//
// Runtime isolation is not described here: the contract is
// naokiagents/services/ecosystem, and the drivers behind it live with it.

// Shared infrastructure sentinels.
//
// They used to alias the in-process driver port's, from when a driver's failure
// reached a use case as that driver's own error. It does not any more: a driver
// answers the contract, which carries a Code across a process boundary, and the
// one place holding both translates. What is left is what this layer produces on
// its own account — a repository that would not answer, a transaction that would
// not begin — and that is why these are declared here rather than borrowed.
//
// Matched by interfaces.IsWorkerCrashClass, which reads all three side by side.
var (
	ErrInfrastructure     = errors.New("infrastructure failure")
	ErrRuntimeUnavailable = errors.New("runtime unavailable")
	ErrResourceExhausted  = errors.New("host resources exhausted")
)
