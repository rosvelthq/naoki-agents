# Security — MVP

## Architecture

```
             Protected by service              Semi-trusted
            ┌─────────────────────┐          ┌──────────────┐
            │ System prompts      │          │ Engine logic  │
            │ LLM API keys        │          │ Tool executor │
            │ Conversations*      │          │ Local repos   │
            │ Job state machine   │          │ Auth tokens   │
            │ PR creation         │          │              │
            │ Datasource sync     │          │              │
            └────────────────────���┘          └──────────────┘
                   SERVICE                        CLIENT

* Conversations deferred to post-MVP
```

## What's protected where

| Asset | Location | How |
|-------|----------|-----|
| System prompts | Service only | Injected in LLM proxy, never sent to client |
| LLM API keys | Service env vars | Never leave the server |
| Job state transitions | Service validates | claim_token required for mutations |
| PR creation | Service via GitHub App | Client only pushes, service opens PR |
| Issue tracker credentials | Service | Client never talks to trackers |
| Engine orchestration logic | Client binary | Compiled Go + garble obfuscation |
| Auth tokens | Client SQLite | Behind interface (keychain migration later) |

## Trust model

**Semi-trusted client for MVP.**

The client could theoretically:
- Report false tool results → hurts the user's own job quality
- Report false completion → service creates PR with bad code (user's own repo)
- Skip heartbeats → job goes stale, user restarts

None of these threaten other users or the service itself. The blast radius is the user's own workspace.

**Service validates:**
- Authentication on every request (Supabase JWT)
- Job ownership: claim_token checked on heartbeat/complete/fail
- State machine: only valid transitions accepted
- Rate limits (post-MVP)

## Client binary protection

### Build

```makefile
garble -literals -tiny build -ldflags "-s -w" -o naoki ./cmd/naoki
```

- `garble`: renames symbols, strips paths, obfuscates string literals
- `-literals`: obfuscates constants (phase names, tool names)
- `-tiny`: minimizes metadata
- `-ldflags "-s -w"`: strips symbol table + DWARF

### What a decompiler sees

- Native assembly (x86/ARM), not readable Go
- No function names, no string literals
- Can reconstruct control flow with effort, but not read source

### Accepted risk

A motivated competitor could reconstruct the orchestration flow. They would NOT get:
- The system prompts (server-side)
- The LLM API keys
- The historical conversations
- The exact prompt engineering that makes the engine effective

## Post-MVP hardening

- Anti-debug detection (ptrace/IsDebuggerPresent)
- Binary integrity self-checks
- Code signing verification at startup
- License server validation
- Engine version enforcement: service rejects outdated/unknown engine versions
- Remote attestation
