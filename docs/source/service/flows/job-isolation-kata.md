# Flow: job isolation with Kata Containers

Evaluation runs exploration commands against cloned third-party repositories. That is untrusted code on our machine. We want a hardware-level boundary, not just a Linux namespace. Kata Containers gives us that: each evaluation runs in its own lightweight VM, launched through containerd, with the workspace mounted read-only.

This is the current feature branch (`feat/job-isolation-with-kata-containers`). For dev setup steps, see [`../../dev/kata-local.md`](../../dev/kata-local.md).

## Why Kata, not plain containers

- **Hypervisor boundary.** A compromised process inside cannot escape to the host the way a namespaced container potentially can.
- **Compatible surface.** Uses the same OCI spec, same containerd, same image format. The adapter looks like any container runtime would.
- **Cheap enough.** Kata's lightweight VMs boot in hundreds of milliseconds, which is fine for evaluation where the LLM call dominates the budget.

## Port

`core/ports/output/containerruntime.go`:

```go
type ContainerRuntime interface {
    Run(ctx, cfg ContainerConfig) (ContainerResult, error)
    Stop(ctx, containerID, timeout) error
    Logs(ctx, containerID) (io.ReadCloser, error)
}
```

The port knows nothing about Kata. It could be Docker, podman, or a no-op mock.

## Kata adapter

`adapters/container/kata/`:

| File | Responsibility |
|---|---|
| `runtime.go` | `Run`, `Stop`, `Logs` — main entry points. |
| `spec.go`, `config.go` | Build the OCI runtime spec. |
| `image.go` | Pull and cache the evaluation image. |
| `exec.go` | Execute a command inside the VM. |
| `copy.go` | Copy files in/out. |
| `cgroup.go` | Apply CPU / memory limits. |
| `cni.go`, `network.go` | Network plumbing (by default no outbound). |
| `logs.go` | Capture stdout / stderr. |
| `wait.go` | Wait for process exit + exit code. |

A `mock/` adapter in `adapters/container/mock/` is used in dev when Kata is not installed. It runs the command on the host — explicitly **not safe** for untrusted code, but fine for testing the pipeline.

## What runs inside the container

For evaluation, the container boots an image configured via `NAOKI_EVAL_IMAGE`. The entrypoint is a small exploration script: list files, grep for imports, sample manifests, summarize directory structure. Output is captured over stdout and returned to the use case.

The LLM call is **not** made from inside the container. It runs on the host in the use case, using the captured exploration output as context. The container stays a narrow surface: "read the workspace, print a summary".

## Boundaries

| Thing | Decision |
|---|---|
| Workspace mount | Bind-mounted read-only at `/workspace`. Writes inside the VM do not propagate. |
| Network | None by default. The CNI config does not attach the container to an outbound bridge. LLM traffic is host-side. |
| Resource limits | `cgroup.go` sets CPU and memory ceilings via the OCI spec. Defaults are conservative. |
| Time limit | Handler-level context deadline per evaluation attempt. Stop escalates SIGTERM → SIGKILL. |
| Secrets | Nothing from the host env leaks in. The image has no credentials. The cloned tree has no tokens (the clone happens on the host with an ephemeral installation token in the URL; the redacted tree is what the VM sees). |

## Cleanup

Two layers:

1. **In-flight cleanup.** The evaluation handler defers container stop and workspace-dir removal, so successful, failed, and cancelled jobs all clean up.
2. **Reaper.** `adapters/workers/evaluation/reaper.go` wakes on a schedule and sweeps any containers older than a threshold plus any `NAOKI_WORKSPACE_ROOT/<id>` directories no worker owns. This catches crashes between "container started" and "defer ran".

## Configuration

Relevant env vars:

| Variable | Purpose |
|---|---|
| `NAOKI_CONTAINER_RUNTIME` | `kata`, `mock`, or empty (disables job isolation; evaluation won't run). |
| `NAOKI_WORKSPACE_ROOT` | Host directory where each job's clone lives before it is mounted into the VM. |
| `NAOKI_EVAL_IMAGE` | OCI image for the evaluation container. |

Bootstrap (`presentation/service/internal/bootstrap/`) reads these, picks the implementation, and passes it to the evaluation handler. If the runtime is nil or the image is missing, the worker pool refuses to register the evaluation handler — the service still starts, but evaluation jobs will sit in `QUEUED` until the config is fixed.

## Adding a new isolated job kind

If we later add execution (apply a patch, run tests) or decomposition (split a ticket into subtickets) and want isolation too:

1. Write the use case under `usecases/tickets/<verb>/`.
2. Register a new `job.Kind` and a corresponding handler in `adapters/workers/<verb>/`.
3. Reuse the `ContainerRuntime` port; pass a different image and command.
4. Decide the serialization discipline (lock key) appropriate to the verb — often `"project:<id>"` to prevent two workers racing on the same tree.

No changes to the runtime adapter required.
