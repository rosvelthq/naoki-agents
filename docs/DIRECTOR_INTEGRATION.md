# Director-Only Integration Contract

The CLI uses an LLM (e.g. Claude) as a **director**: it only performs reasoning and outputs structured actions. The CLI is the **sole executor** of filesystem, shell, and network operations. The director has no direct OS, FS, or network access.

## Director backends

- **`claudecode`**: Uses **Claude Code** (the product) as the director by invoking the Claude Code CLI in headless mode (`claude -p "..."`). Auth is handled by Claude Code — install Claude Code and run `claude auth login` (or use web auth). No API key in the app; the adapter only runs the CLI and parses its output.
- **`claude-code`** / **`anthropic`**: Use the Anthropic Messages API with an API key (`ANTHROPIC_API_KEY`). Director-only; no tool execution by the API.
- **`gemini`** / **`mock`**: Other backends as configured.

## Action Schema (Director → CLI)

The director responds with a single JSON object per turn:

```json
{
  "tool": "<name>",
  "params": { "<key>": <value>, ... }
}
```

- **tool** (required): Tool name from the allowlist (same names as in the executor’s registry).
- **params** (optional): Object of parameter names to values. Required parameters must be present; unknown keys are rejected.

### Example actions

Read a file:

```json
{
  "tool": "read_file",
  "params": {
    "path": "cmd/main.go",
    "start_line": 1,
    "end_line": 50
  }
}
```

Terminate the run:

```json
{
  "tool": "done",
  "params": {
    "summary": "Completed task X."
  }
}
```

## Validation

Before any execution, the CLI runs **ActionValidator** on every non-`done` call:

1. **Allowlist:** `tool` must be one of the executor’s registered tool names. Unknown tool → rejection.
2. **Required params:** Every parameter marked required in the tool spec must be present and non-null.
3. **Unknown params:** Every key in `params` must be declared in the tool spec. Unknown keys → rejection.
4. **Types:** Param values are checked for type (string, integer, boolean). String params are capped by `MaxStringParamLen` (default 512KB).
5. **Path params:** Parameters named `path` or `working_dir` are normalized with `filepath.Clean`. If `CODARA_PATH_ROOT` is set, paths are resolved relative to that root and must stay under it (no `..` escape).

Rejected actions are not executed; a rejection message is sent back to the director so it can retry.

## Response Format (CLI → Director)

After execution, the director sees a user message of the form:

```
Tool result (<tool>): <output>
```

- On success: `output` is the tool’s result text.
- On failure: `output` is the error message (e.g. file not found, permission denied). The director can reason and issue another action.

## Error Handling Contract

| Situation | CLI behavior | Director sees |
|-----------|---------------|---------------|
| Parse error (invalid JSON or missing `tool`) | No execution | User message: "Failed to parse your response as JSON: … Reply with a valid JSON object with \"tool\" and \"params\" only." |
| Validation failure (unknown tool, bad params, path escape) | No execution | User message: "Action rejected: <reason>. Reply with a valid action." |
| Execution failure (tool returns failure) | Result not re-thrown as process error | User message: "Tool result (<tool>): <error output>" |
| Max tool calls reached | Loop exits | N/A (process stops after cap message) |
| LLM/API error | Process exits with code 1 | N/A |

## Failure Modes

- **Invalid action (unknown tool or bad params):** Validator rejects; no execution; director gets rejection reason and can retry.
- **Non-JSON or missing `tool`:** Parse error message is injected; loop continues.
- **Path traversal when `CODARA_PATH_ROOT` is set:** Validator rejects with "path escapes root".
- **String param over limit:** Validator rejects with "param … exceeds max length".
- **Execution failure (e.g. file not found):** Tool returns `Result{ Success: false }`; output is fed back; director can adapt.
- **Runaway loop:** `CODARA_MAX_TOOL_CALLS` caps the number of tool executions per run; when exceeded, the loop stops.
- **Director returns `done` with no work:** Accepted; loop exits.

## Environment

| Variable | Purpose |
|----------|---------|
| `CODARA_LLM` | Director backend: `claudecode` (Claude Code product via CLI), `claude-code` (default, Anthropic API), `anthropic`, `gemini`, or `mock`. |
| `CODARA_USE_DIRECTOR` | Must be unset or `true`; if `false` or `0`, process exits (director required). |
| `CODARA_PATH_ROOT` | Optional. If set, path params are resolved under this root and cannot escape it. |
| `CODARA_MAX_TOOL_CALLS` | Max tool executions per run (default 200). |
| `CODARA_AUDIT_LOG` | Set to `1` or `stderr` to log JSON audit events to stderr; or set to a file path to append there. |
| `CLAUDE_CODE_CLI_PATH` | When `CODARA_LLM=claudecode`, path to the Claude Code CLI (default: `claude`). |
| `CLAUDE_CODE_CLI_TIMEOUT_SEC` | Timeout in seconds for the Claude Code CLI (default: 60). |
| `CLAUDE_CODE_CLI_WORKING_DIR` | Optional working directory for the Claude Code process. |
| `ANTHROPIC_MODEL` | Override Claude model (e.g. `claude-sonnet-4-6`). When `CODARA_LLM=claude-code`, default is `claude-sonnet-4-6`. |
| `ANTHROPIC_API_KEY` | Required for `claude-code` and `anthropic`. Not used by `claudecode` (auth is handled by Claude Code; run `claude auth login`). |

## Audit Events

When `CODARA_AUDIT_LOG` is enabled, one JSON object per line is written:

- `director_response`: `response_len` (length of director output).
- `validation_reject`: `tool`, `reason`.
- `validation_accept`: `tool`.
- `execution`: `tool`, `success`.
