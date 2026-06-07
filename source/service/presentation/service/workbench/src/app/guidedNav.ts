/** Sidebar links shown under Guided app in Layout. */
export const guidedAppNav = [
  { to: "/app", label: "Home", end: true as const },
  { to: "/app/account", label: "Account" },
  { to: "/app/organizations", label: "Organizations" },
  { to: "/app/projects", label: "Projects" },
  { to: "/app/templates", label: "Templates" },
  { to: "/app/roles/org", label: "Roles" },
] as const;
