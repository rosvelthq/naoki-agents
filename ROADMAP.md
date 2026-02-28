# Codara Agents — Roadmap

Phased build plan. Each phase is a complete milestone — finish it, verify it works, then move on.

`toolkit.txt` exists as a reference prototype. Its architecture (Registry pattern, `ToolSpec`/`ToolCall`/`ToolResult` types) is sound, but individual implementations are POC-quality (no tests, single 990-line file, some bugs like `find_files` not handling `**` globs). We'll cherry-pick the good ideas and build properly.

---

## Phase 1 — Tool System Architecture

**Goal**: Replace the current `Action`-based dispatch with a typed, extensible tool registry.

**Why first**: Every tool we build after this needs a home. The current system (`core/action.go` + `tools.go`) supports exactly 3 hardcoded tools and a string-matched switch statement. That doesn't scale.

**Delivers**:
- `ToolSpec`, `ToolCall`, `ToolResult` types with JSON tags
- `Registry` struct: register tools, dispatch by name, export specs
- `SystemPrompt()` that auto-generates tool documentation from registered specs
- `ParseToolCall()` to extract structured calls from model responses
- Agent loop in `main.go` uses the registry instead of `ExecuteTool`

**Key decisions**:
- Split tool categories into separate files (`fs.go`, `shell.go`, `git.go`) instead of one monolith
- Keep `core/context.go` as-is — it still works
- Deprecate `core/action.go` and `tools.go` once the registry is wired in
- Param helpers (`pStr`, `pInt`, `pBool`) go into a shared `params.go`

**Touches**: `adapters/system/`, `presentation/main.go`, `core/`

---

## Phase 2 — Core Filesystem & Shell

**Goal**: The tools that cover ~80% of what a coding agent does.

**Filesystem tools**:
- `read_file` — full file or line range
- `write_file` — create/overwrite, auto-mkdir parents
- `edit_file` — surgical string replacement with ambiguity guard
- `list_directory` — tree walk with depth control
- `search_files` — regex content search (`rg` with pure-Go fallback)
- `find_files` — glob pattern matching (proper recursive glob, not just `filepath.Match` on basename)
- `delete_file` — single file or empty dir
- `file_info` — size, permissions, mod time

**Shell tools**:
- `bash` — execute command with timeout and working_dir
- `background_exec` — long-running process, returns PID
- `read_output` — read stdout/stderr from background process
- `kill_process` — stop a tracked process

**Notes**:
- `find_files` needs `doublestar` or manual recursive glob — `filepath.Match` doesn't support `**`
- `background_exec` output buffer should have a max size cap to avoid memory leaks on noisy processes
- Each tool gets a unit test with at least: success path, failure path, edge case

**Touches**: `adapters/system/fs.go`, `adapters/system/shell.go`

---

## Phase 3 — Git & Project Awareness

**Goal**: The agent understands version control and project structure.

**Git tools**:
- `git_status` — working tree state
- `git_diff` — staged/unstaged, ref comparison, path filter
- `git_log` — commit history with count and format control
- `git_commit` — stage + commit (selective or all)
- `git_checkout` — switch/create branches
- `git_branch` — list/delete branches

**Project tools**:
- `project_info` — auto-detect and read config files (go.mod, package.json, Cargo.toml, etc.)
- `environment_info` — OS, arch, runtime versions, available toolchains

**Notes**:
- Git tools wrap the `git` CLI rather than using a Go git library — simpler, the agent already has `bash` as fallback, and `git` is universally available
- `project_info` detection list should be configurable or at least easy to extend
- Consider adding `git_stash` and `git_blame` later if the agent actually needs them in practice

**Touches**: `adapters/system/git.go`, `adapters/system/project.go`

---

## Phase 4 — Structured LLM Tool-Use

**Goal**: Stop parsing JSON out of free-text responses. Use native tool-calling APIs.

**Why now (not earlier)**: Phases 1-3 give us a working agent with real tools. But the model is still embedding JSON in prose and we're regex-extracting it. This is fragile. Both Anthropic and Gemini have structured tool-use APIs that eliminate parse errors and enable parallel tool calls.

**Anthropic**:
- Send `tools` array built from `registry.Specs()` in the API request
- Parse `tool_use` content blocks in responses
- Return `tool_result` content blocks with tool output

**Gemini**:
- Send `tools[].function_declarations` in the API request
- Parse `functionCall` parts in responses
- Return `functionResponse` parts

**Delivers**:
- Updated `adapters/anthropic/client.go` and `adapters/gemini/client.go`
- `core/context.go` extended to handle multi-part messages (not just string content)
- `ParseToolCall` becomes a fallback for models that don't support native tool-use

**Touches**: `adapters/anthropic/`, `adapters/gemini/`, `core/context.go`

---

## Phase 5 — Agent Loop Hardening

**Goal**: Make the agent reliable on tasks that take more than 5 turns.

**Context window management**:
- The current `ContextManager` appends forever — long tasks will exceed the model's context limit
- Start with a sliding window (keep last N messages + system prompt)
- Add token estimation later if needed

**Error recovery**:
- HTTP 429 / 5xx from LLM → exponential backoff with jitter
- Same tool+params failing repeatedly → cap retries at 3, then ask user or abort
- JSON parse failures → re-prompt with error (already works), cap at 2

**`done` tool improvement**:
- Require a `summary` param so the agent explains what it accomplished
- Optionally list files modified / commands run

**Touches**: `core/context.go`, `presentation/main.go`

---

## Phase 6 — User Communication & Safety

**Goal**: The agent becomes interactive. It asks before doing destructive things.

**Tools**:
- `ask_user` — pause the loop, prompt the user, return their response
- `show_diff` — compute and display a unified diff before applying an edit
- `present_plan` — the model declares its intended steps; user approves or redirects

**Why this matters**: Without `ask_user`, the agent either does everything blindly or we hardcode safety checks per tool. With it, the model can self-gate on ambiguous or risky operations.

**Notes**:
- `show_diff` pairs naturally with `edit_file` — the model can preview before committing
- `present_plan` enables a plan → approve → execute → verify loop (multi-step planning)
- Terminal I/O for `ask_user` needs to not interfere with tool output logging

**Touches**: `adapters/system/user.go`, `presentation/main.go`

---

## Phase 7 — Web & External Knowledge

**Goal**: The agent can reach beyond the local filesystem.

**Tools**:
- `web_fetch` — HTTP GET → extract readable text from HTML (go-readability or similar)
- `http_request` — general-purpose HTTP client (method, headers, body) for API testing
- `web_search` — keyword search via a search API (SerpAPI, Brave, or self-hosted SearXNG)

**Notes**:
- `web_fetch` must truncate output — a full webpage can blow the context window
- `http_request` is the agent's way to test APIs it builds
- `web_search` requires an external API key — make it optional, the agent can function without it
- Consider sandboxing: the agent shouldn't be able to `http_request` internal network endpoints by default

**Touches**: `adapters/system/web.go`

---

## Phase 8 — LSP / Code Intelligence

**Goal**: The agent understands code semantically, not just as text.

**Foundation** (build first):
- LSP client that spawns and manages a language server process (`gopls`, `typescript-language-server`, `pyright`)
- JSON-RPC 2.0 over stdin/stdout
- `initialize` → `initialized` → `textDocument/didOpen` lifecycle
- Language auto-detection from project files

**Tools** (build on top of the client):
- `goto_definition` — jump to where a symbol is defined
- `find_references` — all usages of a symbol across the project
- `get_diagnostics` — real-time errors and warnings from the language server
- `get_hover` — type signature and docs for a symbol at a position
- `rename_symbol` — safe cross-file rename (should gate on `ask_user`)

**Why this is Phase 8**: High effort, high reward. Requires a working LSP client, which is a project in itself. But it's what turns a grep-based agent into one with real understanding. Worth doing properly.

**Touches**: new `adapters/lsp/` package

---

## Phase 9 — MCP / Plugin System

**Goal**: Third-party tools without hardcoding every integration.

**Foundation**:
- MCP client transport (stdio and/or SSE)
- `initialize` handshake and capability negotiation
- `tools/list` for discovery, `tools/call` for invocation

**Tools**:
- `mcp_connect` — connect to an MCP server
- `mcp_list_tools` — discover available tools from connected servers
- `mcp_call_tool` — invoke a tool on a connected server

**Why last**: MCP is the extensibility layer. It only makes sense once the core agent is solid. But once it's here, the agent can use databases, Docker, Figma, Slack, whatever has an MCP server — without us writing adapters for each.

**Touches**: new `adapters/mcp/` package

---

## Phase Map

```
Phase 1  Tool System Architecture        ← foundation, everything depends on this
  │
  ├─ Phase 2  Filesystem & Shell          ← the agent can actually do things
  │
  ├─ Phase 3  Git & Project Awareness     ← understands the repo it's working in
  │
  ├─ Phase 4  Structured LLM Tool-Use     ← no more fragile JSON parsing
  │
  ├─ Phase 5  Agent Loop Hardening        ← survives long tasks
  │
  ├─ Phase 6  User Communication          ← interactive, safe
  │
  ├─ Phase 7  Web & External Knowledge    ← reaches outside the project
  │
  ├─ Phase 8  LSP / Code Intelligence     ← semantic understanding
  │
  └─ Phase 9  MCP / Plugin System         ← infinitely extensible
```

Phases 2 and 3 can run in parallel. Phase 4 can start as soon as Phase 1 is done. Everything else is sequential.
