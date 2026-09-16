# FOLLOWUP — User-authored Actions (W3808)

**Status:** tracked, **not started** (await explicit DO from MYRV).  
**Memory:** `.context/.memory/topical/integrations/naoki-actions.md`  
**Task:** sprint W3808

## Shipped so far (this worktree)

- Ledger `nk_action_runs` + job `TICKET_ACTION_RUN`
- Trigger: ticket publish/accept merge → `supabase_on_merge`
- Steps (code): ensure Supabase project ready → git up to date → apply migrations to **linked** project via Management API
- Bindings table `nk_action_bindings` + project Automations UI = **enable/disable catalog kinds only**
- Runs list: `GET /v1/projects/{id}/action-runs` · UI `/app/projects/:id/automations` (+ legacy `/integrations/actions`)

## Gap (why “where do I create?”)

There is **no create Action** surface. Catalog kinds live in `actionrun.Catalog()` (Go). Users cannot author a new automation without a platform change.

## Target model (when DO’d)

```text
Action definition (user or seed)
  name, trigger (e.g. ticket.merge), ordered typed steps
    → Project binding (enabled)
      → On trigger: nk_action_runs + TICKET_ACTION_RUN
```

Typed steps only (platform runners). No free-form GHA YAML / `script:` indirection.

Suggested persistence: `nk_action_definitions` (+ keep `nk_action_bindings` or fold enable into definition-per-project).

## Explicit non-goals

- Preview apply before merge
- CreateBranch / password-reset workarounds for apply
