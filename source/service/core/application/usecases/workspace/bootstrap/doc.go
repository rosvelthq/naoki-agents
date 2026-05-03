// Package bootstrap implements [interfaces.UseCase] for starting a POSIX workspace workload:
// bind-mount a populated host checkout into the container at
// workspace/helpers.PlatformWorkspaceMount by default ([Command.WorkspaceContainerMount] overrides when set),
// replace the primary process with an idle /bin/sh loop so callers can Exec into the tree.
//
// Preconditions (clone/unpack, RUNTIME env) live in each queue process; bootstrap only touches the runtime.
package bootstrap
