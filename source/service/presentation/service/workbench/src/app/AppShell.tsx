import { NavLink, Outlet } from "react-router-dom";

const tabClass = ({ isActive }: { isActive: boolean }) =>
  [
    "rounded-lg px-4 py-2 text-sm font-medium transition-all",
    isActive
      ? "bg-panel text-ink shadow-sm ring-1 ring-border/70"
      : "text-ink-muted hover:bg-panel/70 hover:text-ink-secondary",
  ].join(" ");

export function AppShell() {
  return (
    <div className="space-y-8">
      <header className="space-y-2">
        <h2 className="text-xl font-semibold tracking-tight text-ink">Guided app</h2>
        <p className="max-w-2xl text-sm leading-relaxed text-ink-muted">
          Browse the API with forms and links. Choose your workspace under{" "}
          <span className="font-medium text-ink-secondary">Workspace</span> (loads from{" "}
          <code className="rounded-md bg-mint-100 px-1.5 py-0.5 font-mono text-xs text-ink-secondary">
            GET /v1/me/organizations
          </code>
          ).
        </p>
      </header>

      <nav className="inline-flex flex-wrap gap-1 rounded-xl bg-mint-100/45 p-1 ring-1 ring-border/50">
        <NavLink to="/app" end className={tabClass}>
          Home
        </NavLink>
        <NavLink to="/app/account" className={tabClass}>
          Account
        </NavLink>
        <NavLink to="/app/workspace" className={tabClass}>
          Workspace
        </NavLink>
        <NavLink to="/app/projects" className={tabClass}>
          Projects
        </NavLink>
      </nav>

      <Outlet />
    </div>
  );
}
