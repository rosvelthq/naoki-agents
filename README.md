Naoki is a platform for coding agents. You ask for a change, and an agent works on your GitHub repository, in its own environment and with a live preview next to it. The result comes out as a pull request.

This is the backend, written in Go. It started out solving tickets on its own and ended up with sessions, where a person and the agent work together. It works end to end and it ran in production.

It is no longer developed. We are publishing it as it is: what went well, what was left half done, and what we would do differently today.

The repository contains about 340,000 lines of Go across 129 modules. More than a third of those lines are in test files.

- [The history, by chapters](history/README.md)
- [The decisions](history/README.md#decisions)
- [How to run it](docs/running.md)

## The best parts

- **The nodes.** [`nknode`](source/metalnode/) creates the virtual machines and [`nkpod`](source/naokipod/) works inside each one. When every machine started [preparing its own disk](source/metalnode/guest_disks.go), the node's part of a start, with everything already downloaded, went from 28 seconds to 0.5. Through the API, two full starts took 42 and 47 seconds.
- **The previews.** The [proxy](source/service/adapters/httpapi/platform/handlers/environments/proxy_upstream.go) is transparent: the application believes it runs on `localhost`, and its configuration almost never has to change. Every framework has its quirks, and Next, Nuxt, Express, Django, Laravel, Spring Boot and .NET all ran here, among others. The agent itself writes the file that starts them, with [internal recipes for the common cases](source/service/core/application/library/memory/knowledge/platform/) to avoid repeating common mistakes.
- **Not only web pages.** A [desktop application](source/service/core/application/library/memory/knowledge/platform/desktop-gui-novnc.md) can also be seen and used from the browser, and it even ran a full desktop. Every service comes with its own [terminal](source/naokipod/pty.go), with nothing to configure.
- **Pointing at the page.** You pick an element in the preview and [comment right there](source/services/previewagent/). The agent gets [hints about where it lives in the code](source/service/core/application/library/referencehints/resolve.go). The development UI included here does not turn this on.
- **The agent loop.** [A single one](source/service/core/application/services/agentloop/engines/hatsu/loop.go) for chat, sessions and tickets. In a session you can interrupt it, and also write to it while it works.
- **The jobs.** Each worker takes a job with [its own lease](source/services/jobmachine/). If it hangs and the job moves to another worker, the first one can no longer close it.

Several ideas come from elsewhere: enterprise frameworks, other coding agents and cloud platforms.

## Where to start

| If you want to know | Start here |
|---|---|
| How a ticket runs and its result is published | [Execution worker](source/service/adapters/workers/execution/handler.go) |
| How two workers are kept from taking the same job | [Job claim](source/services/jobmachine/postgres/claim.go) |
| What happens if a machine starts but the response is lost | [Runtime contract](source/services/ecosystem/ecosystem.go) |
| How a wiring error is caught at startup | [Startup check](source/service/presentation/service/internal/bootstrap/composition/smoke.go) |
| How an account is checked against its organization | [Organization middleware](source/service/adapters/httpapi/platform/internal/middleware/organization.go) |
| How the architecture rules became a program | [Rule checker](scripts/service/rulecheck/main.go) |

## Rough edges

- Two architectures live side by side: hexagonal in [`source/service`](source/service/) and slices in [`source/services`](source/services/). The move from one to the other was never finished. [The plan](history/decisions/03-from-layers-to-services.md) had nine pieces and three were extracted: runtime environments, jobs and conversations. The preview agent used the new structure from the start.
- If evaluating a ticket needs an environment, it waits for it to start. It should be decoupled with events.
- Ten use cases still depend directly on others, against the project's own rule. Three of them are about tickets.
- The architecture checker keeps a list of [510 violations](scripts/service/rulecheck/baseline.txt). New ones are blocked; those are still there.
- With several pull requests and automatic merging turned on, the first one to merge can close the ticket while the others are still open. It is off by default.
- The autonomous flows are still in the code, off by default.
