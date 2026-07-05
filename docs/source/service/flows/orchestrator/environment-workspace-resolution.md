# Environment workspace resolution — placement decision

Status: accepted (2026-07). Owner: orchestrator/environments.

## What resolves where

| Flow | Resolves workspaces? | Why |
| ---- | -------------------- | --- |
| `create` use case (HTTP) | Yes | Fail fast at request time on gates (missing repo image, naokifile errors, awaiting configuration) and snapshot `repository_id`/`branch`/`image_digest` on the row. |
| `boot` use case (worker) | Yes — authoritative | The boot job always re-resolves fresh (latest image build, naokifile, runtime env) before booting containers. |
| `reboot` use case | No | Hard reboot tears down and re-provisions from the **existing row's blueprint** (`EnvironmentProvisionRequest`); the boot job then re-resolves fresh, exactly as for a create. Gate failures surface as `ERROR` status + `last_error` via the boot job instead of an HTTP 400. |

Lifecycle orchestration (insert + boot enqueue, teardown) lives in
`core/application/services/environments/environmentlifecycle/` behind
`interfaces.EnvironmentLifecycleService`; `create`, `destroy`, and `reboot`
delegate to it, so no environment use case imports another use case.

## Known duplication (accepted for now)

`create.resolveWorkspaces` and `boot.resolveWorkspaces` are mirrors (same
lookups: ticket → tracker → repo links → installation → image build →
naokifile → runtime env; same gate handling). Keep them in sync — each carries
a comment pointing here.

**Why not a shared service today.** The resolution pipeline needs ports *and*
returns `proclib.WorkspaceEnv` (a `tickets/…/ticketsexecution/process/library`
type whose fields include the package-local `Resolution` type of the legacy
`services/projects` service):

- `{subject}/library/` may not hold ports ([RUC-01], [RAP-01]).
- A service contract must live in `core/application/interfaces/` ([RSC-03]),
  which must not import use case libraries or concrete service packages
  ([RAP-03]) — and both `proclib.WorkspaceEnv` and `services/projects.Resolution`
  are exactly that today.

**Unblock path** (separate migration, in order):

1. Move the `services/projects` (runtime env resolution) and
   `services/workspace` (naokifile resolve) contracts to `interfaces.*`
   per [RSC-03], including their result types.
2. Re-home `WorkspaceEnv`/gate mechanics from
   `usecases/tickets/capabilities/ticketsexecution/process/library/` into
   `core/application/library/` (they are consumed by tickets execution *and*
   orchestrator environments).
3. Extract `services/environments/workspaceresolution/` and delete both
   mirrors.
