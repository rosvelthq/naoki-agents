# The history of Naoki

Development ran from February to October 2026. The last 2 changes in December brought the reconstructed history to 465 commits across 75 chapters. We added 4 commits to prepare this public archive.

## About this history

We reconstructed this history from the original private repository.

- We generally combined each feature PR into one commit and retained its original number.
- Some changes arrived through other branches before their PRs were recorded. Commit dates and pull request dates can therefore differ. We kept the day and set the time to noon UTC.
- Each recreated pull request lists its original date.
- We omitted Terraform, workflows and internal documents. Some commits therefore have no public file changes.

## Decisions

Each one says what the problem was, what was decided, what was discarded and what happened next.

- [One loop instead of fixed phases](decisions/01-one-agent-loop.md), March to May 2026
- [Each machine prepares its own disk](decisions/02-guest-owned-disks.md), October 2026
- [From layers to services](decisions/03-from-layers-to-services.md), September and October 2026

## 1. Codara: the origin

A coding agent in the terminal, built as a proof of concept: one loop, a few tools and several model providers. The split between ports and adapters comes from here.

| | Chapter | Days | Commits |
|---|---|---|---:|
| 1.1 | [The minimal loop: model, tools and shell](https://github.com/rosvelthq/naoki-agents/commits/60b20162ffab) | 2026-02-27 to 2026-02-28 | 6 |
| 1.2 | [Ports and adapters; Claude Code as director](https://github.com/rosvelthq/naoki-agents/compare/60b20162ffab...956e5eca26e8) | 2026-02-28 to 2026-03-01 | 5 |
| 1.3 | [An agent that understands git and the project](https://github.com/rosvelthq/naoki-agents/compare/956e5eca26e8...99e59245fe69) | 2026-03-01 | 3 |
| 1.4 | [A hardened loop and safety tools](https://github.com/rosvelthq/naoki-agents/compare/99e59245fe69...474f9c0194fa) | 2026-03-03 | 3 |
| 1.5 | [Local models with Ollama](https://github.com/rosvelthq/naoki-agents/compare/474f9c0194fa...fd2a0c423a95) | 2026-03-04 | 2 |
| 1.6 | [Web tools and LSP-based code navigation](https://github.com/rosvelthq/naoki-agents/compare/fd2a0c423a95...7b74dfc67f7c) | 2026-03-04 | 2 |
| 1.7 | [MCP, plugins and HTTP transport](https://github.com/rosvelthq/naoki-agents/compare/7b74dfc67f7c...590825e80004) | 2026-03-04 to 2026-03-05 | 5 |

## 2. Naoki 1: the worker

Naoki became a worker that took issues from an external board and opened pull requests. We introduced two alternatives to its six-phase pipeline, both built around a [single agent loop](decisions/01-one-agent-loop.md).

| | Chapter | Days | Commits |
|---|---|---|---:|
| 2.1 | [Domain, ports and pipeline](https://github.com/rosvelthq/naoki-agents/compare/590825e80004...39f4af54b614) | 2026-03-07 to 2026-03-09 | 5 |
| 2.2 | [SQLite queue, tools, Notion and PRs](https://github.com/rosvelthq/naoki-agents/compare/39f4af54b614...88d31e0bf288) | 2026-03-09 to 2026-03-11 | 6 |
| 2.3 | [Removing accidental complexity and recovering worktrees](https://github.com/rosvelthq/naoki-agents/compare/88d31e0bf288...03a5432af2a3) | 2026-03-13 to 2026-03-18 | 5 |
| 2.4 | [The muttsu1 pipeline and the first hatsu1 loop](https://github.com/rosvelthq/naoki-agents/compare/03a5432af2a3...0670acb7ac8c) | 2026-03-18 to 2026-03-25 | 3 |
| 2.5 | [Projects, multi-repo and CLI](https://github.com/rosvelthq/naoki-agents/compare/0670acb7ac8c...3dd8a1aab3a7) | 2026-03-29 | 1 |
| 2.6 | [Projects REST API](https://github.com/rosvelthq/naoki-agents/compare/3dd8a1aab3a7...251123911cbe) | 2026-03-30 to 2026-03-31 | 2 |
| 2.7 | [Web tools and the hatsu2 engine](https://github.com/rosvelthq/naoki-agents/compare/251123911cbe...54c0d4078082) | 2026-03-31 to 2026-04-02 | 3 |

## 3. Naoki 2: starting over

We started the new service and archived the worker. Naoki managed its own tickets on a server. A NAOKIFILE described how to build and run each project.

| | Chapter | Days | Commits |
|---|---|---|---:|
| 3.1 | [Starting the service and archiving the worker](https://github.com/rosvelthq/naoki-agents/compare/54c0d4078082...a11515d604d4) | 2026-04-10 | 3 |
| 3.2 | [Our own tickets and the GitHub App](https://github.com/rosvelthq/naoki-agents/compare/a11515d604d4...95a426cbc0d9) | 2026-04-12 to 2026-04-17 | 2 |
| 3.3 | [Isolation with Kata and Workbench changes](https://github.com/rosvelthq/naoki-agents/compare/95a426cbc0d9...fd0a6f488724) | 2026-04-24 to 2026-04-26 | 2 |
| 3.4 | [Our own environment format; from Kata to Docker](https://github.com/rosvelthq/naoki-agents/compare/fd0a6f488724...c59cfb467d07) | 2026-05-03 | 1 |
| 3.5 | [Code review tickets](https://github.com/rosvelthq/naoki-agents/compare/c59cfb467d07...9e03efdab704) | 2026-05-03 to 2026-05-11 | 4 |
| 3.6 | [Organizations, permissions and templates](https://github.com/rosvelthq/naoki-agents/compare/9e03efdab704...f7fd0e7366ec) | 2026-05-14 to 2026-05-17 | 2 |

## 4. Real-time updates and shared job handling

The UI began receiving live updates. We consolidated the agent loops and gave background jobs a common structure.

| | Chapter | Days | Commits |
|---|---|---|---:|
| 4.1 | [RLS, a unified loop and the Environments port](https://github.com/rosvelthq/naoki-agents/compare/f7fd0e7366ec...3d7b8e4fc6de) | 2026-05-18 to 2026-05-23 | 6 |
| 4.2 | [Real-time events](https://github.com/rosvelthq/naoki-agents/compare/3d7b8e4fc6de...009144d644e2) | 2026-05-24 to 2026-05-27 | 4 |
| 4.3 | [Job dispatch](https://github.com/rosvelthq/naoki-agents/compare/009144d644e2...dd62ec6f4b6d) | 2026-05-28 to 2026-05-31 | 15 |
| 4.4 | [Leaner execution and a model per job](https://github.com/rosvelthq/naoki-agents/compare/dd62ec6f4b6d...9a58903cbe94) | 2026-06-01 to 2026-06-02 | 3 |
| 4.5 | [Workbench and use-case layout](https://github.com/rosvelthq/naoki-agents/compare/9a58903cbe94...913518dcdb19) | 2026-06-04 to 2026-06-07 | 9 |

## 5. Working in parallel

Workers could run independent tickets in parallel and wait for their dependencies. We also introduced organization-wide data isolation.

| | Chapter | Days | Commits |
|---|---|---|---:|
| 5.1 | [Backlogs, ticket events and dependency analysis](https://github.com/rosvelthq/naoki-agents/compare/913518dcdb19...659a4adabed9) | 2026-06-11 | 5 |
| 5.2 | [Splitting tickets and parallel workers](https://github.com/rosvelthq/naoki-agents/compare/659a4adabed9...b4e40c426718) | 2026-06-13 to 2026-06-18 | 3 |
| 5.3 | [Dependencies and continuous delivery](https://github.com/rosvelthq/naoki-agents/compare/b4e40c426718...0e860f10e74b) | 2026-06-20 to 2026-06-22 | 6 |
| 5.4 | [The assistant and its tools](https://github.com/rosvelthq/naoki-agents/compare/0e860f10e74b...57b13e597341) | 2026-06-26 to 2026-06-28 | 4 |
| 5.5 | [Isolating organization data](https://github.com/rosvelthq/naoki-agents/compare/57b13e597341...88424a0bc50d) | 2026-06-30 | 1 |

## 6. NAOKIFILE, previews and sessions

Interactive sessions let people work with an agent while previewing the running application. Chats, comments and sessions eventually shared the same thread model.

| | Chapter | Days | Commits |
|---|---|---|---:|
| 6.1 | [NAOKIFILE v2, board and ticket assignment](https://github.com/rosvelthq/naoki-agents/compare/88424a0bc50d...4462741d5981) | 2026-07-01 to 2026-07-02 | 2 |
| 6.2 | [Docker previews and board updates](https://github.com/rosvelthq/naoki-agents/compare/4462741d5981...c2e9e5dd12bb) | 2026-07-05 | 3 |
| 6.3 | [Services pilot](https://github.com/rosvelthq/naoki-agents/compare/c2e9e5dd12bb...e58a558726a8) | 2026-07-06 | 3 |
| 6.4 | [Images and configuration](https://github.com/rosvelthq/naoki-agents/compare/e58a558726a8...771fb37471e4) | 2026-07-06 | 4 |
| 6.5 | [Design choices and manual PR merging](https://github.com/rosvelthq/naoki-agents/compare/771fb37471e4...e0bc5dc0623d) | 2026-07-06 | 2 |
| 6.6 | [Organization MCP servers and repository branches](https://github.com/rosvelthq/naoki-agents/compare/e0bc5dc0623d...56b2cfea421a) | 2026-07-08 to 2026-07-09 | 2 |
| 6.7 | [Authentication, assistant skills and interactive sessions](https://github.com/rosvelthq/naoki-agents/compare/56b2cfea421a...1807d79373fb) | 2026-07-09 to 2026-07-11 | 5 |
| 6.8 | [Variables, goxdi and agentic chat](https://github.com/rosvelthq/naoki-agents/compare/1807d79373fb...b6c5c9ff7068) | 2026-07-15 to 2026-07-16 | 8 |
| 6.9 | [The thread as the source of truth](https://github.com/rosvelthq/naoki-agents/compare/b6c5c9ff7068...5e69a4fcb45c) | 2026-07-18 to 2026-07-20 | 2 |

## 7. To the cloud

We deployed Naoki on AWS. Starting a container on Fargate took too long for interactive sessions.

| | Chapter | Days | Commits |
|---|---|---|---:|
| 7.1 | [Merging pull requests from a session](https://github.com/rosvelthq/naoki-agents/compare/5e69a4fcb45c...e7c68b8f09b6) | 2026-07-20 | 4 |
| 7.2 | [Pins on previews, threads and Slack](https://github.com/rosvelthq/naoki-agents/compare/e7c68b8f09b6...639f6c41b3c9) | 2026-07-26 | 3 |
| 7.3 | [Dockerizing the API](https://github.com/rosvelthq/naoki-agents/compare/639f6c41b3c9...f9499a5d7b08) | 2026-07-27 | 1 |
| 7.4 | [Rebuilt pipelines and CI](https://github.com/rosvelthq/naoki-agents/compare/f9499a5d7b08...03258f8056f8) | 2026-07-27 to 2026-08-02 | 19 |
| 7.5 | [Environments on ECS Fargate](https://github.com/rosvelthq/naoki-agents/compare/03258f8056f8...8091e1c6ad23) | 2026-08-02 to 2026-08-03 | 9 |
| 7.6 | [Session persistence, Supabase branches and billing](https://github.com/rosvelthq/naoki-agents/compare/8091e1c6ad23...8ab087e59fee) | 2026-08-10 to 2026-08-16 | 7 |
| 7.7 | [Interrupts, usage and images in chat](https://github.com/rosvelthq/naoki-agents/compare/8ab087e59fee...345d4dc90079) | 2026-08-19 to 2026-08-26 | 17 |

## 8. Our own microVMs

Environments moved to Firecracker microVMs on a dedicated node. By mid-September, Naoki was in production.

| | Chapter | Days | Commits |
|---|---|---|---:|
| 8.1 | [Firecracker on a dedicated node](https://github.com/rosvelthq/naoki-agents/compare/345d4dc90079...0165590cd434) | 2026-08-29 to 2026-09-03 | 22 |
| 8.2 | [Running tools and jobs inside pods](https://github.com/rosvelthq/naoki-agents/compare/0165590cd434...42aa860e508c) | 2026-09-03 to 2026-09-06 | 9 |
| 8.3 | [Ecosystem, Pod and Driver](https://github.com/rosvelthq/naoki-agents/compare/42aa860e508c...74b2009600bc) | 2026-09-06 to 2026-09-07 | 3 |
| 8.4 | [Build metadata and deployment automation](https://github.com/rosvelthq/naoki-agents/compare/74b2009600bc...2d67a57ab372) | 2026-09-07 | 9 |
| 8.5 | [Node recovery and ticket evaluation](https://github.com/rosvelthq/naoki-agents/compare/2d67a57ab372...3f57b4352a94) | 2026-09-07 to 2026-09-09 | 6 |
| 8.6 | [Production](https://github.com/rosvelthq/naoki-agents/compare/3f57b4352a94...316ff7c1fa99) | 2026-09-09 to 2026-09-13 | 9 |

## 9. Contracts that can be tested

We introduced a shared contract and conformance tests for environment drivers. Ecosystem was the first service extracted into `source/services`, after July’s pilot inside the layered application. We replaced the legacy Metal driver and kept the internal port.

| | Chapter | Days | Commits |
|---|---|---|---:|
| 9.1 | [Model profiles, the job queue and branch sync](https://github.com/rosvelthq/naoki-agents/compare/316ff7c1fa99...a52bdc994863) | 2026-09-14 to 2026-09-15 | 4 |
| 9.2 | [Conflicts solved by the agent, and migrations after the merge](https://github.com/rosvelthq/naoki-agents/compare/a52bdc994863...04b32c46af27) | 2026-09-15 to 2026-09-23 | 10 |
| 9.3 | [The Ecosystem contract and its conformance suite](https://github.com/rosvelthq/naoki-agents/compare/04b32c46af27...e2b40a4a3f43) | 2026-09-23 | 6 |
| 9.4 | [Runtime adapters and MCP authentication](https://github.com/rosvelthq/naoki-agents/compare/e2b40a4a3f43...1c94e2244197) | 2026-09-23 to 2026-09-29 | 5 |

## 10. Conversation history

We changed how conversations were stored and made interactive sessions the main way to work. We disabled autonomous workflows and added agent memory.

| | Chapter | Days | Commits |
|---|---|---|---:|
| 10.1 | [Loading the latest messages](https://github.com/rosvelthq/naoki-agents/compare/1c94e2244197...cbc90035cc44) | 2026-10-03 | 1 |
| 10.2 | [Flat message history and derived conversation state](https://github.com/rosvelthq/naoki-agents/compare/cbc90035cc44...5fd0b1d2b62f) | 2026-10-04 | 2 |
| 10.3 | [Rolling back and restoring the conversations service](https://github.com/rosvelthq/naoki-agents/compare/5fd0b1d2b62f...4f0ca050e348) | 2026-10-04 to 2026-10-05 | 10 |
| 10.4 | [Job leases and the shift to interactive sessions](https://github.com/rosvelthq/naoki-agents/compare/4f0ca050e348...2002aca38420) | 2026-10-05 to 2026-10-06 | 4 |
| 10.5 | [Preview readiness and the first memory tools](https://github.com/rosvelthq/naoki-agents/compare/2002aca38420...a2a20916cea1) | 2026-10-06 to 2026-10-07 | 7 |
| 10.6 | [Agent memory and session rewind](https://github.com/rosvelthq/naoki-agents/compare/a2a20916cea1...0c765e10ceec) | 2026-10-07 | 15 |

## 11. A usable product

You could comment directly on a preview, fork a session and use your own model keys. Organizations could set usage limits.

| | Chapter | Days | Commits |
|---|---|---|---:|
| 11.1 | [Commenting directly on previews](https://github.com/rosvelthq/naoki-agents/compare/0c765e10ceec...1fdccde1cdbe) | 2026-10-07 to 2026-10-08 | 3 |
| 11.2 | [Templates and reliable PRs](https://github.com/rosvelthq/naoki-agents/compare/1fdccde1cdbe...0a4a8bd42227) | 2026-10-08 to 2026-10-09 | 12 |
| 11.3 | [GitHub tokens and organization data keys](https://github.com/rosvelthq/naoki-agents/compare/0a4a8bd42227...19257863a493) | 2026-10-11 | 5 |
| 11.4 | [BYOK, catalog and limits](https://github.com/rosvelthq/naoki-agents/compare/19257863a493...8461f9674969) | 2026-10-11 to 2026-10-13 | 26 |
| 11.5 | [Session forks](https://github.com/rosvelthq/naoki-agents/compare/8461f9674969...190624514fe8) | 2026-10-14 | 9 |
| 11.6 | [Previews that survive app failures, and native file tools](https://github.com/rosvelthq/naoki-agents/compare/190624514fe8...8d4e0f210517) | 2026-10-14 to 2026-10-16 | 16 |

## 12. Hardening and speeding up the node

We isolated guest traffic and added an option for [guest-owned disks](decisions/02-guest-owned-disks.md). With images already cached, node-side startup fell from 28 seconds to 0.5 seconds. Two end-to-end runs through the API took 42 and 47 seconds.

| | Chapter | Days | Commits |
|---|---|---|---:|
| 12.1 | [Images without Docker](https://github.com/rosvelthq/naoki-agents/compare/8d4e0f210517...7153c39063c7) | 2026-10-16 to 2026-10-18 | 8 |
| 12.2 | [Hardening the node: jailer, vsock and network isolation](https://github.com/rosvelthq/naoki-agents/compare/7153c39063c7...c362c81372d8) | 2026-10-21 to 2026-10-23 | 11 |
| 12.3 | [Model reliability, billing and session context](https://github.com/rosvelthq/naoki-agents/compare/c362c81372d8...7489681baf1b) | 2026-10-23 | 7 |
| 12.4 | [Guest-owned disks and faster builds](https://github.com/rosvelthq/naoki-agents/compare/7489681baf1b...1e5430ef8fc7) | 2026-10-24 | 8 |
| 12.5 | [Ownership of shared node resources](https://github.com/rosvelthq/naoki-agents/compare/1e5430ef8fc7...946089a87150) | 2026-10-24 | 5 |
| 12.6 | [Model changes and final refactoring](https://github.com/rosvelthq/naoki-agents/compare/946089a87150...3379cb9a3319) | 2026-10-26 to 2026-10-29 | 19 |

## 13. The closing

We tightened the defaults, fixed several failure cases and prepared the archive.

| | Chapter | Days | Commits |
|---|---|---|---:|
| 13.1 | [Final safeguards and the assistant’s name](https://github.com/rosvelthq/naoki-agents/compare/3379cb9a3319...eaa5231c203c) | 2026-12-23 to 2026-12-26 | 2 |
