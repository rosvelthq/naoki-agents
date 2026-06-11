package demo

import (
	"context"
	"fmt"

	"naokiagents/scripts/service-seed/internal/wiring"
)

// seedAgents inserts all built-in Naoki agent rows with deterministic IDs.
// The workable-ticket rule filters tickets by assigned_agent_id — keeping
// these IDs stable across environments is the whole point.
// Every INSERT uses ON CONFLICT (id) DO NOTHING so re-runs are safe.
func seedAgents(ctx context.Context, deps *wiring.Deps) error {
	agents := []struct {
		id          string
		name        string
		description string
	}{
		{
			FullstackAgentID,
			FullstackAgentName,
			"Default fullstack coding agent. Handles tickets that span both frontend and backend, or tickets that do not fit a specialist.",
		},
		{
			FrontendAgentID,
			FrontendAgentName,
			"React 18, TypeScript, Tailwind CSS, shadcn/ui, and Vite specialist. Routes to frontend, UI component, and workbench tickets.",
		},
		{
			BackendAgentID,
			BackendAgentName,
			"Go hexagonal-architecture specialist. Routes to API, use-case, domain, worker, and Go service tickets.",
		},
		{
			DesignerAgentID,
			DesignerAgentName,
			"Design systems, visual specification, and Figma-to-code specialist. Routes to branding, token, and UX-flow tickets.",
		},
		{
			ReactNativeAgentID,
			ReactNativeAgentName,
			"React Native and Expo specialist. Routes to mobile app screen, navigation, and gesture tickets.",
		},
		{
			SwiftAgentID,
			SwiftAgentName,
			"SwiftUI, UIKit, and iOS/macOS native specialist. Routes to Swift, Xcode, and Apple-platform tickets.",
		},
		{
			SupabaseAgentID,
			SupabaseAgentName,
			"PostgreSQL, Supabase migrations, RLS, Auth, and Realtime specialist. Routes to database and Supabase integration tickets.",
		},
		{
			BugSolverAgentID,
			BugSolverAgentName,
			"Root cause analysis and debugging specialist. Routes to bug, crash, and broken-feature tickets.",
		},
		{
			NPMSolverAgentID,
			NPMSolverAgentName,
			"npm/pnpm dependency resolution and build-tool specialist. Routes to dependency conflict and build failure tickets.",
		},
	}

	for _, a := range agents {
		_, err := deps.DB.ExecContext(ctx,
			`INSERT INTO tkt_agents (id, name, description, created_at, updated_at)
			 VALUES ($1, $2, $3, now(), now())
			 ON CONFLICT (id) DO NOTHING`,
			a.id, a.name, a.description,
		)
		if err != nil {
			return fmt.Errorf("insert agent %q: %w", a.name, err)
		}
	}
	return nil
}
