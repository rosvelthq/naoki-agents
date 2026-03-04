# Roadmap Gap Follow-ups

Actionable items from the ROADMAP.md review that should be completed later.

## 1) Wire MCP into interactive CLI

- File: `presentation/cli/main.go`
- Problem: `mcp_connect`, `mcp_list_tools`, and `mcp_call_tool` are only wired in `presentation/main.go` (one-shot path), not in interactive CLI.
- Target behavior:
  - Respect `CODARA_MCP=1`
  - Respect optional `CODARA_MCP_CONFIG=<path>`
  - Add `mcp.NewProvider(mcpClient)` to the CLI registry builder
  - Keep warning behavior consistent with one-shot entrypoint when config load/connect fails
- Acceptance check:
  - Run interactive CLI with `CODARA_MCP=1`
  - Confirm MCP tools appear in `toolsProvider.Specs()`
  - Perform one successful `mcp_connect` + `mcp_list_tools` flow

## 2) Add LSP module to workspace

- File: `go.work`
- Problem: `./adapters/lsp` is not listed in `use (...)`.
- Target behavior:
  - Include `./adapters/lsp` in workspace modules
  - Root-level `go` commands should work consistently without `GOWORK=off` workaround
- Acceptance check:
  - `go test ./...` from repo root should not fail due to module root mismatch

## 3) Refresh docs to match current implementation

- Files: `README.md` (and optionally `ARCHITECTURE.md`)
- Problem: some sections still describe already-implemented features as future work.
- Target behavior:
  - Document current state for:
    - native tool-use (Anthropic/Gemini)
    - sliding context window (`CODARA_CONTEXT_WINDOW`)
    - user safety tools (`ask_user`, `present_plan`, `show_diff`)
- Acceptance check:
  - "Next steps" section only includes truly pending work
  - Tooling description matches actual runtime behavior
