# 02. Each machine prepares its own disk

- **Status:** adopted. In production since late October 2026, with the previous path available to roll back.
- **Period:** October 2026

## Context

Each environment ran in a Firecracker microVM on a shared node. The node prepared the disks: it extracted images, repaired filesystems and mounted volumes with user data. That meant the node's kernel was reading structures a user could tamper with.

The first fix moved that work to a disposable helper machine. The node was isolated, but every operation paid for starting another machine, copying data and waiting for a turn. On the node, a start with everything already downloaded took 28 seconds.

## Decision

With `NAOKI_GUEST_DISKS=1`, only the guest kernel interprets user filesystems. The node treats the disks as opaque files. With guest-owned disks disabled, `NAOKI_DISK_HELPER=1` selects the disposable helper. With both options disabled, the node prepares the disks.

The machine that imports an image prepares its own disk and leaves a reusable template. The one that builds an image exports it. Both start from a small initramfs and talk to the node over vsock.

## Alternatives

- **Keep the helper machine.** The same isolation, with more parts and a high cost per start.
- **Prepare the templates in a confined process on the node.** This is what the design review recommended. It was discarded because the node's kernel would still be reading user files.

## Outcome

Measured on the x86 node, on an isolated instance, with a real Vite project. The build includes verifying and publishing.

| Version | Full build | Start with everything downloaded |
|---|---|---|
| Helper machine | 290 to 580 s | 28 s |
| First version | 20.3 s | 1.8 to 2.9 s |
| Final version | 7.6 to 9.2 s | 0.5 s |

These are node times, not what a person waits. Through the API, two starts of a real project took 42 and 47 seconds until it was ready to use.

## Consequences

- The stronger boundary was also the faster one, because it removed work.
- The complexity moved to the initramfs, the vsock protocol and the life cycle of the templates.
- Image layers are unpacked and validated inside the guest.
