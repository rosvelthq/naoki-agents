# Agent prompt: isolated workspace (no host bind mounts)

## Problem

Evaluation and execution today clone repos under a host path (e.g. `NAOKI_WORKSPACE_ROOT`) and bind-mount that tree into the container. That couples runs to the operator’s filesystem, Docker Desktop file sharing, and does not match ECS/Fargate, where there is no developer laptop checkout.

## Rule

Workspace data for the job must live **inside the container (or orchestrator-managed ephemeral storage)**. **No** bind mounts from the developer’s host (or from arbitrary host paths) into the container for the repo/workspace tree.

## Scope

- Execution and evaluation pipelines, shared workspace bootstrap, `GitWorkspace`, `ContainerRuntime` / Docker adapter, env bootstrap in `presentation/service`, tests, and runbook docs that mention host paths or file sharing.

## Goals

1. Remove the requirement that `NAOKI_WORKSPACE_ROOT` (or equivalent) point at a persistent checkout on the host for normal operation.
2. Clone/checkout in a container-only (or task-local volume) model suitable for ECS.
3. Adjust `output.ContainerConfig` / mount modeling if it only supports host bind for the primary workspace.
4. Keep CI/local tests viable without mounting the developer’s home directory.
5. Add or extend tests so reintroducing host-path bind mounts for the main workspace fails.

## Constraints

- Touch only what is needed for workspace/runtime/eval/execution wiring and docs.
- Preserve pipeline semantics (image, NAOKIFILE, SETUP, loop, etc.) except where they conflict with the rule above.

## Done when

- Default path does not use host `HostPath` for the job workspace on laptop or in docs as a hard requirement.
- PR includes a short summary of the new model and passing tests.