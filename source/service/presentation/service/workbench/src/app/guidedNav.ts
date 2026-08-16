/** Sidebar links shown under Guided app in Layout. */
export const guidedAppNav = [
  { to: "/app", label: "Home", end: true as const },
  { to: "/app/account", label: "Account" },
  { to: "/app/organizations", label: "Organizations" },
  { to: "/app/billing", label: "Billing" },
  { to: "/app/projects", label: "Projects" },
  { to: "/app/agents", label: "Agents" },
  { to: "/app/chat", label: "Chat" },
  { to: "/app/skills", label: "Skills" },
  { to: "/app/directives", label: "Directives" },
  { to: "/app/templates", label: "Templates" },
  { to: "/app/roles/org", label: "Roles" },
] as const;
