# Pipeline Architecture

## Overview

The pipeline processes each issue through 6 sequential phases: ingestion, exploration, synthesis, planning, implementation, and verification. Phases that require structured reasoning over a fixed context use direct LLM calls; phases that require navigating unknown territory or executing actions use the AgentRunner loop with tool access. Artifacts produced by each phase are injected into the next via the context manager.

```
Issue
  |
  v
[Ingestion] -- direct LLM --> assessment (confidence, complexity)
  |
  v
[Exploration] -- AgentRunner --> exploration report (files, patterns, deps)
  |
  v
[Synthesis] -- direct LLM --> technical analysis (what/where/risks)
  |
  v
[Planning] -- direct LLM --> implementation plan (steps, files, order)
  |
  v
[Implementation] -- AgentRunner --> code changes on branch
  |
  v
[Verification] -- AgentRunner --> pass/fail with details
                      |
                      +-- (on failure) --> loop back
```

---

## Phase Details

| Phase | Runner | Inputs | Outputs |
|-------|--------|--------|---------|
| Ingestion | Direct LLM | Issue text | Confidence score (0–100), complexity class (SIMPLE/STANDARD/COMPLEX), clarification questions if needed |
| Exploration | AgentRunner | Issue context, assessment | Exploration report: relevant files, patterns found, dependency relationships |
| Synthesis | Direct LLM | Issue context, exploration report | Technical analysis: what needs to change, where, potential risks |
| Planning | Direct LLM | Synthesis output, issue context | Step-by-step implementation plan: files to create/modify, changes to make, ordering |
| Implementation | AgentRunner | Plan, all prior context | Code changes committed to a branch |
| Verification | AgentRunner | Implementation output, plan | Pass/fail result with details; may trigger retry loop |

### Ingestion

Evaluates whether the issue is actionable. Produces a confidence score (0–100) indicating readiness and a complexity class used downstream for model selection. If confidence is low, the phase produces clarification questions rather than proceeding. No tools are needed — the input is self-contained.

### Exploration

Navigates the repository to build a factual picture of the existing codebase. The AgentRunner loop allows the agent to read files, search for patterns, follow imports, and inspect configurations iteratively. The output is an exploration report that grounds all subsequent phases.

### Synthesis

Collapses the exploration report into a focused technical analysis. With full context now available, a single direct LLM call is sufficient to reason about what must change, where, and what risks exist. No further repository access is needed.

### Planning

Translates the synthesis into a deterministic, ordered implementation plan. A direct LLM call produces the step-by-step instructions that the implementation phase will execute. The plan specifies which files to create or modify and in what order.

### Implementation

Executes the plan using the AgentRunner loop. The agent writes code, creates files, and runs shell commands. The loop continues until the plan is fully executed or a blocking issue is encountered. Output is code changes on a working branch.

### Verification

Reviews and validates the implementation. The AgentRunner loop can run tests, inspect diffs, and check for regressions. If verification fails, the phase can trigger a retry cycle. Final output is a pass/fail result with supporting details.

---

## Runner Types

### Direct LLM Call

Used by ingestion, synthesis, and planning. Appropriate when:

- The full input context is known and bounded before the call.
- The task is to reason over or transform existing information, not discover new information.
- No tool use or iteration is needed.

A single call is made with a structured prompt and system instructions from `prompts.go`. The response is parsed into a typed output struct.

### AgentRunner Loop

Used by exploration, implementation, and verification. Appropriate when:

- The agent must navigate unknown territory (exploration), execute multi-step actions (implementation), or validate results dynamically (verification).
- The number of steps cannot be determined in advance.
- Tool access (filesystem, git, shell) is required.

The loop runs until the agent produces a final response or a termination condition is met.

---

## Context Flow

The context manager handles information transfer between phases. It maintains a running context object that accumulates artifacts as each phase completes. Key responsibilities:

- **Artifact injection**: each phase's output is serialized and injected into the next phase's prompt context.
- **Token estimation**: word-based token estimation determines how much prior context can fit without exceeding model limits. Older or lower-priority artifacts are truncated or summarized when limits are approached.
- **Ordering**: artifacts are injected in reverse-chronological priority so that the most recent phase output is most prominent.

System prompts for each phase are defined in `prompts.go`, separate from the phase runner logic.

---

## Model Resolution

Each phase runner receives `llmOpts ports.LLMOptions` in its constructor. The pipeline resolves the concrete model to use via `ResolveModel(tier, agentModels)` in `phase_config.go`.

`NewPipeline` accepts `agentModels map[agent.ModelTier]string`, which maps complexity tiers to model identifiers:

| Tier | Typical use |
|------|-------------|
| `SIMPLE` | Ingestion of low-complexity issues, cheap verification passes |
| `STANDARD` | Most phases under normal complexity |
| `COMPLEX` | Exploration and implementation of complex issues requiring stronger reasoning |

The complexity class determined during ingestion influences which tier is used for subsequent phases. This allows compute cost to scale with actual issue complexity rather than using a fixed model for all work.
