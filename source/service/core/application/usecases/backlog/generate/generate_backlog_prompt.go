package generate

import (
	"fmt"

	"naokiagents/service/core/domain/backlog"
)

const baseSystemPrompt = `You are a senior product manager and tech lead. Given an app name and description, generate a build plan for a project that starts from a framework starter template — the boilerplate (routing setup, build config, package.json/go.mod) is already in place, but NO application logic exists yet.

You MUST respond with ONLY valid JSON (no markdown, no code fences, no explanation) matching this schema:

{
  "backlog": [
    {
      "id": "section-id",
      "title": "Section Name",
      "icon": "icon-name",
      "children": [
        {
          "id": "task-id",
          "title": "Task title",
          "tech": "Tech · Stack",
          "priority": "Urgent|High|Medium|Low",
          "estimate_tickets": 1
        }
      ]
    }
  ],
  "stories": [
    {
      "id": "story-section-id",
      "title": "Area Name",
      "children": [
        { "id": "story-id", "title": "Story title", "description": "As a [role], I want [goal] so that [benefit]." }
      ]
    }
  ],
  "routes": [
    {
      "id": "route-section-id",
      "title": "Section Name",
      "children": [
        { "id": "route-id", "title": "/path or Screen Name" }
      ]
    }
  ]
}

## CRITICAL: Build-in-dependency-order rule
The framework scaffold exists but NO app features exist yet. Every task must only reference things that have been established by the sections before it (in priority order). A task titled "Implement song recommendations using the music library" is WRONG if the music library section hasn't appeared yet — that section must come first.

Think feature-by-feature: what is the FIRST application feature a developer builds on top of the scaffold? Then the second? Each task must be executable given only what prior sections established.

## Backlog rules
- 4-7 sections, 2-5 tasks per section
- tech: 2-4 items separated by " · "
- estimate_tickets: integer >= 1 (15-minute units). Urgent: 2-4, High: 2-3, Medium: 1-2, Low: 1
- Task titles must describe a concrete, self-contained implementation step — not vague actions like "develop the X system" but specific steps like "Set up X schema and basic CRUD endpoints"
- All ids: unique, lowercase kebab-case
- icon: one of lock-key, squares-four, plugs-connected, database, cloud, gear, user, list-checks, chat-circle, credit-card, bell, shield-check, globe, chart-bar, image, file-text
- Adapt to the actual app — no generic boilerplate

## Priority = build order (strict)
Sections must be ordered top-to-bottom from most foundational to least. Assign priority based on dependency:

- **Urgent**: What must exist before any app features can be built.
  - Authentication & session (login/register/logout — the gate to everything else)
  - Core DB schema / data models — the tables/types that all features depend on
  - Base layout, design system tokens, shared UI components (if the template doesn't provide them)
  → Typically 1-2 sections. The template scaffold already exists — Urgent is the first layer of real app logic on top of it. Without these, no feature section is possible.

- **High**: Core feature modules — the primary value of the app.
  - Only reference things established in Urgent sections
  - Main pages, primary data flows, key user-facing screens
  → Typically 2-3 sections.

- **Medium**: Secondary or supporting features that build on High sections.
  - Only reference things established in Urgent + High sections

- **Low**: Polish, edge cases, optional enhancements, analytics, notifications.

## Stories rules
- 3-6 groups, 2-4 stories each
- Descriptions must follow "As a [role], I want [goal] so that [benefit]" exactly

## Routes rules
- 3-6 groups (Auth, Dashboard, Settings…), 2-5 screens each
- title = actual path or screen name (e.g. "/login", "Home Screen", "/dashboard/overview")`

// techStackHints maps each product type to a recommended tech stack string and routing note.
var techStackHints = map[backlog.ProductType]struct {
	stack string
	routes string
}{
	backlog.ProductTypeWeb: {
		stack:  "React · Next.js · TypeScript · Tailwind CSS · Supabase",
		routes: `routes: use URL paths (e.g. "/login", "/dashboard", "/settings/profile")`,
	},
	backlog.ProductTypeMobile: {
		stack:  "React Native · Expo · TypeScript · Supabase",
		routes: `routes: use screen names (e.g. "Home Screen", "Match Screen", "Profile Screen")`,
	},
	backlog.ProductTypeIOS: {
		stack:  "Swift · SwiftUI · Xcode · CloudKit",
		routes: `routes: use view names (e.g. "ContentView", "LoginView", "ProfileView")`,
	},
	backlog.ProductTypeAndroid: {
		stack:  "Kotlin · Jetpack Compose · Android Studio · Firebase",
		routes: `routes: use composable names (e.g. "HomeScreen", "LoginScreen", "SettingsScreen")`,
	},
	backlog.ProductTypeAPI: {
		stack:  "Go · REST API · PostgreSQL · Docker",
		routes: `routes: use REST endpoints (e.g. "POST /v1/users", "GET /v1/items/{id}")`,
	},
	backlog.ProductTypeFullstack: {
		stack:  "Next.js · TypeScript · Go · PostgreSQL · Tailwind CSS",
		routes: `routes: mix URL paths for frontend and REST endpoints for the API (e.g. "/dashboard", "POST /api/v1/items")`,
	},
	backlog.ProductTypeDesktop: {
		stack:  "Tauri · React · TypeScript · Tailwind CSS · SQLite",
		routes: `routes: use window/view names (e.g. "Main Window", "Settings Window", "Onboarding View")`,
	},
}

// buildSystemPrompt assembles the system prompt with product-type-specific tech stack context.
func buildSystemPrompt(pt backlog.ProductType) string {
	hint, ok := techStackHints[pt]
	if !ok {
		hint = techStackHints[backlog.ProductTypeWeb]
	}
	return fmt.Sprintf(`%s

Product type: %s
Preferred tech stack: %s
%s`, baseSystemPrompt, pt, hint.stack, hint.routes)
}
