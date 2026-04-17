/**
 * Mirrors `source/service/adapters/httpapi/platform/routes.go`.
 * OpenAPI (schemas / drift): `source/service/adapters/httpapi/platform/docs/openapi.yaml`.
 */
export type RouteScope = "public" | "bearer" | "org";

export type RoutePreset = {
  id: string;
  label: string;
  method: string;
  path: string;
  scope: RouteScope;
  defaultBody?: string;
};

export const ROUTE_PRESETS: RoutePreset[] = [
  { id: "healthz", label: "Health", method: "GET", path: "/healthz", scope: "public" },
  {
    id: "signup",
    label: "Auth — signup",
    method: "POST",
    path: "/v1/auth/signup",
    scope: "public",
    defaultBody: '{\n  "email": "you@example.com",\n  "password": "your-secure-password"\n}',
  },
  {
    id: "login",
    label: "Auth — login",
    method: "POST",
    path: "/v1/auth/login",
    scope: "public",
    defaultBody: '{\n  "email": "you@example.com",\n  "password": "your-secure-password"\n}',
  },
  {
    id: "refresh",
    label: "Auth — refresh",
    method: "POST",
    path: "/v1/auth/refresh",
    scope: "public",
    defaultBody: '{\n  "refreshToken": "<paste refresh token>"\n}',
  },
  {
    id: "logout",
    label: "Auth — logout",
    method: "POST",
    path: "/v1/auth/logout",
    scope: "bearer",
    defaultBody: "",
  },
  {
    id: "me-organizations",
    label: "Me — list organizations",
    method: "GET",
    path: "/v1/me/organizations",
    scope: "bearer",
  },
  {
    id: "projects-create",
    label: "Projects — create",
    method: "POST",
    path: "/v1/projects",
    scope: "org",
    defaultBody: '{\n  "name": "My project"\n}',
  },
  { id: "projects-list", label: "Projects — list", method: "GET", path: "/v1/projects", scope: "org" },
  {
    id: "projects-get",
    label: "Projects — get",
    method: "GET",
    path: "/v1/projects/{projectId}",
    scope: "org",
  },
  {
    id: "projects-delete",
    label: "Projects — delete",
    method: "DELETE",
    path: "/v1/projects/{projectId}",
    scope: "org",
  },
  {
    id: "repos-add",
    label: "Repositories — add",
    method: "POST",
    path: "/v1/projects/{projectId}/repositories",
    scope: "org",
    defaultBody:
      '{\n  "repositories": [\n    { "ref": "org/repo", "baseBranch": "main" }\n  ]\n}',
  },
  {
    id: "repos-list",
    label: "Repositories — list",
    method: "GET",
    path: "/v1/projects/{projectId}/repositories",
    scope: "org",
  },
  {
    id: "repos-remove",
    label: "Repositories — remove",
    method: "DELETE",
    path: "/v1/projects/{projectId}/repositories",
    scope: "org",
    defaultBody: '{\n  "repositories": [\n    { "ref": "org/repo" }\n  ]\n}',
  },
  {
    id: "installations-add",
    label: "Installations — add",
    method: "POST",
    path: "/v1/projects/{projectId}/installations",
    scope: "org",
    defaultBody:
      '{\n  "provider": "github",\n  "external_id": "12345",\n  "account_login": "octocat"\n}',
  },
  {
    id: "installations-list",
    label: "Installations — list",
    method: "GET",
    path: "/v1/projects/{projectId}/installations",
    scope: "org",
  },
  {
    id: "installations-remove",
    label: "Installations — remove",
    method: "DELETE",
    path: "/v1/projects/{projectId}/installations/{installationId}",
    scope: "org",
  },
  {
    id: "directives-add",
    label: "Directives — add",
    method: "POST",
    path: "/v1/projects/{projectId}/directives",
    scope: "org",
    defaultBody:
      '{\n  "directives": [\n    { "ref": "AGENTS.md", "content": "Team rules" }\n  ]\n}',
  },
  {
    id: "directives-list",
    label: "Directives — list",
    method: "GET",
    path: "/v1/projects/{projectId}/directives",
    scope: "org",
  },
  {
    id: "directives-remove",
    label: "Directives — remove",
    method: "DELETE",
    path: "/v1/projects/{projectId}/directives/{directiveId}",
    scope: "org",
  },
  {
    id: "trackers-list",
    label: "Ticket trackers — list (by project)",
    method: "GET",
    path: "/v1/projects/{projectId}/ticket-trackers",
    scope: "org",
  },
  {
    id: "tracker-get",
    label: "Ticket trackers — get",
    method: "GET",
    path: "/v1/ticket-trackers/{ticketTrackerId}",
    scope: "org",
  },
  {
    id: "tracker-delete",
    label: "Ticket trackers — delete",
    method: "DELETE",
    path: "/v1/ticket-trackers/{ticketTrackerId}",
    scope: "org",
  },
  {
    id: "tickets-create",
    label: "Tickets — create",
    method: "POST",
    path: "/v1/ticket-trackers/{ticketTrackerId}/tickets",
    scope: "org",
    defaultBody:
      '{\n  "name": "Example ticket",\n  "description": "Optional description"\n}',
  },
  {
    id: "tickets-list",
    label: "Tickets — list",
    method: "GET",
    path: "/v1/ticket-trackers/{ticketTrackerId}/tickets",
    scope: "org",
  },
  {
    id: "ticket-get",
    label: "Tickets — get",
    method: "GET",
    path: "/v1/tickets/{ticketId}",
    scope: "org",
  },
  {
    id: "ticket-patch",
    label: "Tickets — patch",
    method: "PATCH",
    path: "/v1/tickets/{ticketId}",
    scope: "org",
    defaultBody: '{\n  "name": "Updated name"\n}',
  },
  {
    id: "ticket-delete",
    label: "Tickets — delete",
    method: "DELETE",
    path: "/v1/tickets/{ticketId}",
    scope: "org",
  },
  {
    id: "ticket-transition",
    label: "Tickets — transition",
    method: "POST",
    path: "/v1/tickets/{ticketId}/transition",
    scope: "org",
    defaultBody: '{\n  "status": "in_progress"\n}',
  },
  {
    id: "labels-add",
    label: "Labels — add",
    method: "POST",
    path: "/v1/tickets/{ticketId}/labels",
    scope: "org",
    defaultBody: '{\n  "label": "bug"\n}',
  },
  {
    id: "labels-list",
    label: "Labels — list",
    method: "GET",
    path: "/v1/tickets/{ticketId}/labels",
    scope: "org",
  },
  {
    id: "labels-remove",
    label: "Labels — remove",
    method: "DELETE",
    path: "/v1/tickets/{ticketId}/labels",
    scope: "org",
    defaultBody: '{\n  "label": "bug"\n}',
  },
  {
    id: "relations-add",
    label: "Relations — add",
    method: "POST",
    path: "/v1/tickets/{ticketId}/relations",
    scope: "org",
    defaultBody: '{\n  "toTicketId": "<other-ticket-uuid>",\n  "type": "blocks"\n}',
  },
  {
    id: "relations-list",
    label: "Relations — list",
    method: "GET",
    path: "/v1/tickets/{ticketId}/relations",
    scope: "org",
  },
  {
    id: "relations-remove",
    label: "Relations — remove",
    method: "DELETE",
    path: "/v1/tickets/{ticketId}/relations/{relationId}",
    scope: "org",
  },
  {
    id: "threads-create",
    label: "Threads — create",
    method: "POST",
    path: "/v1/tickets/{ticketId}/threads",
    scope: "org",
    defaultBody: '{\n  "type": "discussion"\n}',
  },
  {
    id: "threads-list",
    label: "Threads — list",
    method: "GET",
    path: "/v1/tickets/{ticketId}/threads",
    scope: "org",
  },
  {
    id: "messages-create",
    label: "Messages — create",
    method: "POST",
    path: "/v1/threads/{threadId}/messages",
    scope: "org",
    defaultBody: '{\n  "message": "Hello"\n}',
  },
  {
    id: "messages-list",
    label: "Messages — list",
    method: "GET",
    path: "/v1/threads/{threadId}/messages",
    scope: "org",
  },
  {
    id: "webhook-github",
    label: "Webhooks — GitHub (signature)",
    method: "POST",
    path: "/v1/webhooks/github",
    scope: "public",
    defaultBody: "{}",
  },

  // Plan-07 — GitHub OAuth (user) and repository linking.
  {
    id: "gh-oauth-start",
    label: "Integrations — GitHub OAuth start",
    method: "POST",
    path: "/v1/integrations/github/oauth/start",
    scope: "org",
    defaultBody: "{}",
  },
  {
    id: "gh-user-installations",
    label: "Integrations — my installations",
    method: "GET",
    path: "/v1/integrations/github/user/installations",
    scope: "org",
  },
  {
    id: "gh-installation-repos",
    label: "Integrations — repos under installation",
    method: "GET",
    path: "/v1/integrations/github/user/installations/{installationId}/repositories",
    scope: "org",
  },
  {
    id: "repo-links-create",
    label: "Repo links — create",
    method: "POST",
    path: "/v1/projects/{projectId}/repository-links",
    scope: "org",
    defaultBody:
      '{\n  "external_installation_id": "12345",\n  "repo_id": 67890\n}',
  },
  {
    id: "repo-links-list",
    label: "Repo links — list",
    method: "GET",
    path: "/v1/projects/{projectId}/repository-links",
    scope: "org",
  },
];

export function presetById(id: string): RoutePreset | undefined {
  return ROUTE_PRESETS.find((p) => p.id === id);
}
