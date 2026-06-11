-- Pack PR #73: UI/CSS-specific agent directives (NOT part of the base code prompt).
--
-- Naoki's multi-stack base prompt (frames + generic work discipline) lives in Go.
-- This script adds org directives for UI tickets: styling toolchain, visual intent,
-- CSS fidelity, and related evaluation planning rules.
--
-- When to run (manual — not seeded on org create):
--   - After creating a new organization that will run UI/frontend tickets
--   - After a DB reset, before re-running UI-heavy tickets
--   - When CSS/UI quality regresses and pr73-* directives are missing from org_directives
--
-- Usage (Supabase SQL editor or psql):
--   1. Replace YOUR_ORG_ID below with the target org UUID.
--   2. Run the whole script.
--
-- Requires an org agent named "Naoki Fullstack" (default on org create).
-- Idempotent: safe to re-run (upserts by organization_id + name).

DO $$
DECLARE
    v_org_id   UUID := 'YOUR_ORG_ID';
    v_agent_id UUID;
BEGIN
    SELECT id
    INTO v_agent_id
    FROM org_agents
    WHERE organization_id = v_org_id
      AND name = 'Naoki Fullstack'
    LIMIT 1;

    IF v_agent_id IS NULL THEN
        RAISE EXCEPTION 'No agent "Naoki Fullstack" for organization %', v_org_id;
    END IF;

    INSERT INTO org_directives (
        organization_id,
        kind,
        name,
        description,
        content,
        rel_agents,
        rel_projects,
        rel_repositories,
        rel_globs,
        rel_job_kinds
    )
    VALUES
    (
        v_org_id,
        'GUIDE',
        'pr73-execution-ui-quality',
        'PR #73: mandatory work sequence, deliver what was asked, build validation',
        $pr73_exec$## Mandatory work sequence
Before writing a single line of code, complete these steps in order:

1. **Read project conventions**: Check if /workspace/NAOKI.md exists in each workspace. If it does, read it — it documents the project's styling approach, design system, component library, and coding conventions. Follow everything in it.

2. **Understand the ticket scope**: Determine whether the ticket is frontend/UI work, backend/API work, or both. This affects what you need to verify next. Do not assume — read the ticket description carefully.

3. **Explore the codebase**: Use list_dir, find_files, grep, and read_file to understand the project structure and conventions. Look for:
   - Package dependencies (package.json, go.mod, pyproject.toml, etc.) — identify the language, framework, and libraries in use
   - For UI tickets: existing components, the styling solution (Tailwind, PostCSS, CSS Modules, styled-components, Sass, plain CSS, etc.), and global stylesheet entry points
   - Framework conventions (pages/, app/, routes/, src/, internal/, etc.)

4. **Read 2–3 relevant existing files**: Before creating or editing anything, read existing files that are similar in nature to what you are about to build. Mirror their import style, naming, structure, and patterns exactly.

5. **Verify the styling toolchain (UI tickets only)**: If the ticket involves UI, identify the project's styling solution from the files you read, then confirm it is wired up correctly end-to-end (config file → entry stylesheet → component usage). If something is broken or missing in that chain, fix it before implementing the feature. Do not assume the project uses Tailwind — use whatever the project actually uses.

6. **Plan, then implement**: Implement the ticket. The ticket description is the source of truth for what needs to be built — including visual and UX requirements. The implementation plan (from evaluation) is technical guidance; it does not override the intent of the ticket.

## Deliver what was asked
Read the ticket description literally. If it asks for a specific visual concept, aesthetic, or interaction — build it. Do not produce a generic placeholder and call it done. Match the concept described using whatever styling primitives the project provides (utility classes, CSS-in-JS, vanilla CSS, inline styles — whatever fits the project).

## Build validation
After implementing, attempt to build or typecheck the project (check package.json scripts or the equivalent for the project's language). If the build fails, read the error and fix the root cause before calling "done". A broken build is not done.$pr73_exec$,
        jsonb_build_array(v_agent_id::text),
        '[]'::jsonb,
        '[]'::jsonb,
        '[]'::jsonb,
        jsonb_build_array('TICKETS_EXECUTION')
    ),
    (
        v_org_id,
        'GUIDE',
        'pr73-evaluation-ui-planning',
        'PR #73: evaluation system frame — UI-aware plan summary',
        $pr73_eval_sys$When producing the plan summary (evaluation output point 3):
- First, determine whether the ticket is frontend/UI work, backend/API work, or both — state it explicitly.
- The summary MUST also include:
  - The order of operations and files to touch.
  - If the ticket is UI work: the styling solution the project uses (Tailwind, PostCSS, CSS Modules, styled-components, plain CSS, etc.) as identified from package.json or config files. State "unknown" if not determinable from the repo inventory.
  - The visual/UI intent from the ticket verbatim if the ticket describes a specific aesthetic, concept, era, or design style — do not paraphrase or omit it. The execution agent must know exactly what the user wants to see.
  - Any gaps in the styling toolchain that the execution agent should fix before implementing UI (missing config, broken imports, etc.). Skip this if the ticket is not UI work.$pr73_eval_sys$,
        jsonb_build_array(v_agent_id::text),
        '[]'::jsonb,
        '[]'::jsonb,
        '[]'::jsonb,
        jsonb_build_array('TICKETS_EVALUATION')
    ),
    (
        v_org_id,
        'GUIDE',
        'pr73-evaluation-summary-field-rules',
        'PR #73: evaluation JSON summary field rules',
        $pr73_eval_fields$Summary field rules (submit_evaluation JSON):
- "summary" feeds the downstream execution job — it MUST be concrete and include:
    (a) whether the ticket is frontend/UI, backend, or both,
    (b) scope and order of operations,
    (c) if UI: the styling solution detected in the repo — be specific (e.g. "Tailwind v3", "PostCSS + CSS Modules", "styled-components", "plain CSS") — never assume Tailwind if evidence points elsewhere,
    (d) the exact visual/UI intent from the ticket if one exists — quote it, never paraphrase or omit it,
    (e) if UI: any gaps in the styling toolchain that must be fixed before implementing (skip if not a UI ticket).$pr73_eval_fields$,
        jsonb_build_array(v_agent_id::text),
        '[]'::jsonb,
        '[]'::jsonb,
        '[]'::jsonb,
        jsonb_build_array('TICKETS_EVALUATION')
    )
    ON CONFLICT (organization_id, name) DO UPDATE SET
        kind             = EXCLUDED.kind,
        description      = EXCLUDED.description,
        content          = EXCLUDED.content,
        rel_agents       = EXCLUDED.rel_agents,
        rel_projects     = EXCLUDED.rel_projects,
        rel_repositories = EXCLUDED.rel_repositories,
        rel_globs        = EXCLUDED.rel_globs,
        rel_job_kinds    = EXCLUDED.rel_job_kinds,
        updated_at       = now();
END $$;
