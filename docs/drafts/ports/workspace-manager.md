# Workspace Manager Port

## Overview

The Workspace Manager port abstracts all git workspace operations that agents need to do their work. Each job is assigned an isolated git worktree so that multiple agents can operate in parallel on the same repository without conflicting with one another. The port handles the full lifecycle of those worktrees — provisioning them before an agent starts, making them available during execution, and cleaning them up when a job completes or is abandoned. Branch creation, remote pushes, and recovery from unexpected crashes are all responsibilities of this port.

## Responsibilities

- Create and destroy git worktrees on demand per job
- Provision feature branches for issues and push them to the remote
- Track which worktrees belong to which jobs
- Detect and reclaim orphaned (stale) worktrees left by crashed workers
- Enforce path isolation so agents cannot access files outside their assigned workspace root
- Support heterogeneous repository configurations within a single project

## Workspace Lifecycle

```
create worktree  →  agent works in worktree  →  cleanup worktree
```

1. **Create** — Before a job begins, the workspace manager provisions a git worktree at a deterministic path derived from the job identifier. A feature branch is created (and optionally pushed to the remote) so the agent's commits are isolated from the main branch.

2. **Use** — The agent receives the worktree root path. All file-system and git tool calls are scoped to that path. Path validation at the tool layer prevents the agent from escaping the workspace root.

3. **Cleanup** — After the job completes (successfully or with an error), the workspace manager removes the worktree and, if appropriate, the associated local branch. Cleanup must be idempotent so it can be retried safely.

### Worktree Isolation

Each job's worktree is a separate on-disk directory backed by git's worktree mechanism. Agents share the same object store but have independent index and working-tree state, which means concurrent agents cannot observe or corrupt each other's in-progress changes.

## Contract Requirements

### Worktree Management

- `CreateWorktree(jobID, branchName) → worktreePath` — provision an isolated worktree and return its absolute path.
- `RemoveWorktree(jobID)` — remove the worktree from disk and deregister it; must be idempotent.
- The implementation must guarantee that two concurrent calls for different job IDs never share a worktree path.

### Branch Operations

- Create a feature branch scoped to the job before the agent begins work.
- Push the branch to the configured remote when requested.
- Branch names must be derived deterministically from the issue or job identifier to allow recovery after a crash.

### Stale Worktree Recovery

- `ListWorktrees() → []WorktreeInfo` — enumerate all worktrees currently registered with git.
- `IsStale(worktreeInfo) → bool` — determine whether a worktree is orphaned (its owning worker is no longer running).
- The worker supervisor calls these on startup and periodically at runtime to reclaim leaked worktrees and free disk space.
- Recovery must not interfere with worktrees that belong to active workers.

### Path Isolation

- The workspace manager supplies the root path; tool-level validation (e.g., `tool.ValidatePath(root, relPath)`) enforces that no file operation escapes it.
- The port itself does not re-implement path validation — it relies on the tool layer — but it must never return a root path that would grant broader access than intended.

## Adapter Guidelines

- **CommandRunner duplication** — the git sub-package inside the workspace adapter defines its own `CommandRunner` interface. This is intentional: it avoids import cycles between sub-packages while still benefiting from Go's structural typing. Do not consolidate these interfaces into a shared package.
- **Heterogeneous repositories** — a project may contain multiple repositories, each with its own workspace manager instance and git configuration. Adapters must not assume a single global repository path.
- **Atomicity** — worktree creation and branch creation should be treated as a single logical unit. If branch creation fails, the worktree must be rolled back before returning an error.
- **Idempotent cleanup** — `RemoveWorktree` will be called in error paths and during stale recovery. Implementations must handle the case where the worktree directory or branch no longer exists without returning an error.
- **No hidden global state** — all state (worktree registry, branch tracking) must be scoped to the adapter instance so that tests can create isolated instances without cross-contamination.
