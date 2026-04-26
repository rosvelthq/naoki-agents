import { Outlet } from "react-router-dom";

export function AppShell() {
  return (
    <div className="space-y-8">
      <header className="space-y-2">
        <h2 className="text-xl font-semibold tracking-tight text-ink">Guided app</h2>
        <p className="max-w-2xl text-sm leading-relaxed text-ink-muted">
          Browse the API with forms and links. Account, workspace, and raw headers are managed from
          the global workspace header.
        </p>
      </header>

      <Outlet />
    </div>
  );
}
