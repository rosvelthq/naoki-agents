# Architecture — Hexagonal (Ports & Adapters)

The project uses **hexagonal architecture**: the **core** is **ports** (interfaces) + **lib** (types and shared logic). There is no separate `core/domain` or `core/application`; all core types and behavior live under **core/lib**. Adapters implement the ports; the **presentation** layer wires adapters and runs the agent loop. Tools can come from **multiple adapters**; the lib provides a composite registry to merge them.

## Layout

```
codara-agents/
├── core/                    # Ports + lib only (no external deps)
│   ├── ports/               # Interfaces implemented by adapters
│   │   └── llm.go           # CompletionPort (uses lib/conv)
│   └── lib/                 # Types, helpers, composite implementations
│       ├── conv/            # Conversation context
│       │   └── context.go   # Message, ContextManager
│       ├── params/          # Tool param helpers
│       │   └── params.go    # PStr, PInt, PBool
│       ├── parse/           # Shared parsing convention and helpers
│       │   ├── doc.go       # Naming: Parse{Type}, Decode{Type}, Deserialize{Type}
│       │   └── response.go  # ExtractJSON (raw response → JSON string)
│       ├── tools/           # Tool types, interfaces, registry, parsing
│       │   ├── types.go     # Param, Spec, Call, Result, Tool, Func, Ok, Fail
│       │   ├── parse_call.go # ParseCall (model response → Call)
│       │   ├── provider.go  # Provider interface
│       │   ├── sink.go      # Sink interface
│       │   ├── registry.go        # Composite Registry (merges multiple ToolProviders)
│       │   └── registry_builder.go
│       └── actions/         # Deprecated action path
│           └── action.go    # Action, ParseAction
│
├── adapters/
│   ├── anthropic/           # LLM — implements CompletionPort
│   ├── gemini/              # LLM — implements CompletionPort
│   ├── mock/                # LLM (replay)
│   └── system/              # Tools — implements Provider, Sink
│       ├── registry.go
│       └── impl/            # fs, shell, agent tool implementations
│
└── presentation/            # Entrypoint — wires ports to adapters
    └── main.go
```

## Ports (core/ports)

| Port             | Implemented by                         | Purpose                     |
|------------------|----------------------------------------|-----------------------------|
| `CompletionPort` | anthropic, gemini, mock                | LLM completion (context → text) |

Tool interfaces live in **core/lib/tools** (Provider, Sink) to avoid import cycles. Implemented by system.Registry and by lib/tools.Registry (composite).

## Lib (core/lib)

- **conv**: `Message`, `ContextManager` — conversation state and API payload building.
- **params**: `PStr`, `PInt`, `PBool` — param extraction for tool implementations.
- **parse**: Naming convention **Parse{Type}** for "raw response string → *Type" (see doc.go). `ExtractJSON` strips markdown code blocks. Used by tools and actions.
- **tools**: `Param`, `Spec`, `Call`, `Result`, `Tool`, `Func`, `Ok`, `Fail`, `ParseCall`; `Provider` (read/execute), `Sink` (add tools); composite `Registry` + builder.
- **actions**: Deprecated `Action`, `ParseAction` (prefer tools flow).

## Adapters

- **anthropic**, **gemini**, **mock**: Implement `ports.CompletionPort`; use `lib/conv` for context.
- **system**: `Registry` implements `Provider` and `Sink`. fs/shell/agent contribute tools via `sink.Add(tool)`. Other adapters can implement `Provider` and be composed in the registry.

## Wiring (presentation)

- `ports.CompletionPort` ← chosen by env (`CODARA_LLM=anthropic|gemini|mock`).
- `tools.ToolProvider` ← `tools.NewRegistryBuilder().AddProvider(system.NewRegistry()).AddProvider(...).Build()`.

No duplicate or obsolete layer: core is **ports + lib** only.
