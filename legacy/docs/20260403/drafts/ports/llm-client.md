# LLM Client Port

The LLM client port defines how naoki talks to any large language model provider. It is the boundary between naoki's internal logic and the external world of inference APIs — Anthropic, DeepSeek, OpenAI-compatible endpoints, or anything else. The port exists so that the rest of the system never has to know which model it is talking to: it issues requests through a uniform contract, and the adapter translates that into whatever the provider expects.

---

## Responsibilities

The LLM client port is responsible for:

- **Chat completion** — accepting a conversation (system prompt, user messages, assistant turns) and returning a model response
- **Tool use** — passing tool definitions to the model and routing tool call responses back to the caller
- **Streaming** — delivering tokens incrementally for long-running responses, so phases with large outputs do not block
- **Error surface** — normalizing provider-specific failures into errors the application layer can reason about

It is **not** responsible for: managing prompts, selecting models, enforcing token budgets, or deciding when to call tools. Those are application concerns.

---

## Contract Requirements

Any adapter implementing this port must satisfy the following:

### Chat Completion

- Accept a list of messages with roles: `system`, `user`, `assistant`
- Accept a system prompt as a separate, first-class input — not forced into the message list
- Return the model's response as a structured value, not a raw string
- Handle multi-turn conversations without any state held inside the adapter; the caller is responsible for message history

### Tool Use

- Accept a list of tool definitions (name, description, input schema) alongside the message list
- Return tool call requests when the model decides to invoke a tool — the adapter surfaces the intent, it does not execute
- Accept tool results as follow-up messages and continue the conversation
- Not hardcode or assume any particular set of tools; the contract is generic

### Streaming

- Support a streaming mode for responses that may be long
- Deliver partial content incrementally to the caller as it arrives
- Signal completion and surface any errors that occur mid-stream
- Non-streaming (single-shot) mode must also be supported; the caller chooses

### Error Handling

- Distinguish between transient failures (rate limits, network errors) and permanent failures (invalid request, authentication error)
- Surface errors with enough information for the application layer to decide whether to retry or abort
- Never silently swallow errors or return empty results when the provider has signaled a failure

---

## What the Port Does NOT Cover

- **Prompt content** — prompts live in `prompts.go` and are owned by the application layer. The port receives a prompt; it does not generate or store one.
- **Model selection** — which model to use for which phase is resolved by the pipeline via `LLMOptions`. The adapter uses whatever model it is given.
- **Token counting** — the application layer maintains word/token awareness. The port is not responsible for enforcing limits, only for faithfully passing what it receives.
- **Retry policy** — the adapter surfaces transient errors; the application layer decides whether and how to retry.
- **Conversation memory** — the adapter is stateless between calls. Full message history is assembled by the caller and passed in on every request.

---

## Adapter Guidelines

### Compile-Time Interface Check

Every adapter must include a compile-time assertion that it satisfies the port:

```go
var _ ports.LLMClient = (*Client)(nil)
```

This check must live in the adapter package, not in core. If the interface changes and an adapter drifts, the build fails immediately.

### Provider-Agnostic Design

The port is intentionally generic. Features and fixes introduced for one provider must be implementable by all others. If a change requires special-casing a specific provider inside core or application code, the abstraction has leaked — fix the port or the adapter, not the call site.

### Error Normalization

Providers use different error shapes, status codes, and retry signals. The adapter's job is to translate these into a consistent error type that the application layer can inspect without knowing which provider is in use. Raw provider errors must not propagate past the adapter boundary.

### LLMOptions

Adapters receive an `LLMOptions` struct at construction time (passed in by phase runners). This carries model configuration — model name, temperature, and similar parameters — resolved by the pipeline before the adapter is invoked. Adapters must use whatever is in `LLMOptions` and must not apply their own defaults when a value has been explicitly set.

### Statelessness

Adapters must not hold per-conversation state between calls. Each call receives the full context it needs. This makes adapters safe to reuse across concurrent pipelines and phases without synchronization concerns.
