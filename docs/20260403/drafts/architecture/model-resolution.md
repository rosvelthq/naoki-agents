# Model Resolution

## Overview

Naoki-agents selects an LLM model for each pipeline phase based on the complexity of the issue being processed. Complexity is assessed once during the ingestion phase and stored as a tier. That tier, combined with a configurable map of tier-to-model identifiers, drives all subsequent model selection through a single resolution function. The LLM client port is provider-agnostic; concrete adapters (DeepSeek, and others planned) implement it without affecting resolution logic.

## Complexity Tiers

Complexity is assessed during ingestion and assigned one of three tiers:

- **SIMPLE** — well-scoped, low-ambiguity issues. Uses lighter, cheaper models and fewer iteration cycles.
- **STANDARD** — moderately complex issues requiring broader exploration or multi-step reasoning. Uses mid-tier models.
- **COMPLEX** — high-ambiguity or high-risk issues requiring the most capable models and the most generous iteration budgets.

The tier controls two things: which model is selected and how many iterations each phase runner is permitted.

## Model Tier Mapping

At startup, the pipeline is constructed with an `agentModels map[agent.ModelTier]string` parameter. This map binds each complexity tier to a concrete model identifier string (e.g., a model name or API slug). The operator configures this map — typically via YAML and environment overrides — so the same codebase can target different providers or model families without code changes.

Example shape of the map:

```
SIMPLE   → "deepseek-chat"
STANDARD → "deepseek-reasoner"
COMPLEX  → "deepseek-reasoner"   # or a more capable model when available
```

## Resolution Flow

`ResolveModel(tier, agentModels)` in `phase_config.go` performs the lookup. Given the current complexity tier and the `agentModels` map, it returns the model identifier string to use for that phase. Each phase runner receives an `llmOpts ports.LLMOptions` value in its constructor; `ResolveModel` populates the model field of those options before the runner is instantiated. The result is that every LLM call made by a phase runner uses the model appropriate for the issue's complexity — no phase selects a model independently.

## Dynamic Escalation

Complexity tiers can be promoted at runtime if execution fails, but they never de-escalate.

| Current tier | On failure, escalates to |
|---|---|
| SIMPLE | STANDARD |
| STANDARD | COMPLEX |
| COMPLEX | Human review |

When a tier is promoted, `ResolveModel` is called again with the new tier, and the phase is retried with the higher-capability model and the larger iteration budget that comes with that tier. Once promoted, a tier stays at the higher level for the remainder of the execution — de-escalation back to a cheaper tier does not occur.
