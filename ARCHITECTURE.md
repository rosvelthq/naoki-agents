# Architecture — Hexagonal (Ports & Adapters)

The project uses **hexagonal architecture**: the core defines **ports** (interfaces) and **domain** types; **adapters** implement those ports. The **presentation** layer wires adapters to ports and runs the agent loop.

## Layout

```
codara-agents/
├── core/                    # Domain + ports (no external deps)
│   ├── domain/              # Types, entities, helpers
│   │   ├── context.go       # Message, ContextManager
│   │   ├── params.go        # PStr, PInt, PBool, Ok, Fail
│   │   ├── tools.go         # ToolSpec, ToolCall, ToolResult, Tool, ParseToolCall
│   │   └── action.go        # (deprecated) Action, ParseAction
│   └── ports/               # Interfaces implemented by adapters
│       ├── registry.go      # ToolRegistry
│       ├── executor.go      # ToolExecutor
│       └── llm.go           # CompletionPort
│
├── adapters/
│   ├── anthropic/           # LLM adapter — implements CompletionPort
│   │   └── client.go        # Client, New(), Complete(), Call()
│   ├── gemini/              # LLM adapter — implements CompletionPort
│   │   └── client.go        # Client, New(), Complete(), Call()
│   └── system/              # Tools adapter — implements ToolRegistry, ToolExecutor
│       ├── registry.go      # Registry, NewRegistry(), Execute(), SystemPrompt()
│       ├── tools.go         # (deprecated notice)
│       └── impl/            # Tool implementations
│           ├── agent.go    # done
│           ├── shell.go    # run_command
│           └── fs.go       # read_file, write_file
│
└── presentation/            # Entrypoint — wires ports to adapters
    └── main.go              # Agent loop: domain + ports; adapters chosen by env
```

## Ports (core/ports)

| Port             | Implemented by              | Purpose                          |
|------------------|----------------------------|----------------------------------|
| `CompletionPort` | anthropic, gemini          | LLM completion (context → text) |
| `ToolRegistry`   | system.Registry            | Register tools                    |
| `ToolExecutor`  | system.Registry            | Execute a single tool call        |

## Domain (core/domain)

- **Context**: `Message`, `ContextManager` — conversation state and API payload building.
- **Tools**: `ToolSpec`, `ToolCall`, `ToolResult`, `Tool`, `ToolFunc`, `ParseToolCall` — tool schema and execution contract.
- **Params**: `PStr`, `PInt`, `PBool`, `Ok`, `Fail` — param parsing and result helpers.

## Adapters

- **adapters/anthropic**, **adapters/gemini**: `Client` struct with `Complete(ctx *domain.ContextManager) (string, error)`. `New()` returns the adapter; `Call(ctx)` is a convenience that uses a default client.
- **adapters/system**: `Registry` implements both `ToolRegistry` (register tools from `impl/`) and `ToolExecutor` (execute by name). Tool implementations live in **adapters/system/impl** (filesystem, shell, agent).

## Wiring (presentation)

`main.go` depends only on **domain** and **ports**; it chooses adapters by env (`CODARA_LLM=anthropic|gemini`):

- `ports.CompletionPort` ← `anthropic.New()` or `gemini.New()`
- `ports.ToolExecutor` ← `system.NewRegistry()`

No other package imports concrete adapters for interface satisfaction; the app composes them at startup.
