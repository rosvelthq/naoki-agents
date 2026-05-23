// Package posix_shell_steps implements [interfaces.UseCase] for running NAOKIFILE-style
// RUN strings as POSIX shell inside an already-bootstrapped Linux environment ([bootstrap.UseCase]).
//
// Unsupported: Windows/non-POSIX OCI images without /bin/sh — those would require a sibling
// use case (PowerShell/cmd) wired from the orchestrator instead of silently reusing this path.
package posix_shell_steps
