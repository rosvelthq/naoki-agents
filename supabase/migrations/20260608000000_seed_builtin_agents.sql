/**
 * Built-in Naoki agent rows.
 *
 * IDs are deterministic UUIDs that mirror source/service/core/domain/agent/agent.go.
 * Keeping them stable across environments lets the workable-ticket rule
 * (assigned_agent_id = '<uuid>') work without a runtime lookup.
 *
 * All inserts use ON CONFLICT (id) DO NOTHING — safe to re-run.
 */
INSERT INTO tkt_agents (id, name, description, created_at, updated_at)
VALUES
  (
    '00000000-0000-4000-8000-00000000a401',
    'Naoki Fullstack',
    'Default fullstack coding agent. Handles tickets that span both frontend and backend, or tickets that do not fit a specialist.',
    now(), now()
  ),
  (
    '00000000-0000-4000-8000-00000000a402',
    'Naoki Frontend',
    'React 18, TypeScript, Tailwind CSS, shadcn/ui, and Vite specialist. Routes to frontend, UI component, and workbench tickets.',
    now(), now()
  ),
  (
    '00000000-0000-4000-8000-00000000a403',
    'Naoki Backend',
    'Go hexagonal-architecture specialist. Routes to API, use-case, domain, worker, and Go service tickets.',
    now(), now()
  ),
  (
    '00000000-0000-4000-8000-00000000a404',
    'Naoki Designer',
    'Design systems, visual specification, and Figma-to-code specialist. Routes to branding, token, and UX-flow tickets.',
    now(), now()
  ),
  (
    '00000000-0000-4000-8000-00000000a405',
    'Naoki React Native',
    'React Native and Expo specialist. Routes to mobile app screen, navigation, and gesture tickets.',
    now(), now()
  ),
  (
    '00000000-0000-4000-8000-00000000a406',
    'Naoki Swift',
    'SwiftUI, UIKit, and iOS/macOS native specialist. Routes to Swift, Xcode, and Apple-platform tickets.',
    now(), now()
  ),
  (
    '00000000-0000-4000-8000-00000000a407',
    'Naoki Supabase',
    'PostgreSQL, Supabase migrations, RLS, Auth, and Realtime specialist. Routes to database and Supabase integration tickets.',
    now(), now()
  ),
  (
    '00000000-0000-4000-8000-00000000a408',
    'Naoki Bug Solver',
    'Root cause analysis and debugging specialist. Routes to bug, crash, and broken-feature tickets.',
    now(), now()
  ),
  (
    '00000000-0000-4000-8000-00000000a409',
    'Naoki NPM Solver',
    'npm/pnpm dependency resolution and build-tool specialist. Routes to dependency conflict and build failure tickets.',
    now(), now()
  )
ON CONFLICT (id) DO NOTHING;
