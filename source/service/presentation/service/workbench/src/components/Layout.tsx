import { NavLink, Outlet, useLocation } from "react-router-dom";

const navClass = ({ isActive }: { isActive: boolean }) =>
  [
    "block rounded-lg px-3 py-2.5 text-sm font-medium transition-colors",
    isActive
      ? "bg-mint-100 text-mint-900 shadow-sm"
      : "text-ink-secondary hover:bg-mint-50 hover:text-ink",
  ].join(" ");

export function Layout() {
  const location = useLocation();
  const guidedActive = location.pathname === "/app" || location.pathname.startsWith("/app/");

  return (
    <div className="flex min-h-screen">
      <aside className="flex w-60 shrink-0 flex-col border-r border-border/60 bg-panel">
        <div className="border-b border-border/50 px-4 py-6">
          <div className="text-[10px] font-semibold uppercase tracking-wider text-ink-muted">
            Presentation service
          </div>
          <h1 className="mt-1 text-lg font-semibold tracking-tight text-ink">Workbench</h1>
        </div>
        <nav className="flex flex-1 flex-col gap-0.5 p-3">
          <NavLink to="/" end className={navClass}>
            Overview
          </NavLink>
          <NavLink to="/playground" className={navClass}>
            HTTP playground
          </NavLink>
          <NavLink to="/integrations/github/oauth" className={navClass}>
            GitHub OAuth
          </NavLink>
          <NavLink to="/app" className={() => navClass({ isActive: guidedActive })}>
            Guided app
          </NavLink>
          <NavLink to="/settings" className={navClass}>
            Settings
          </NavLink>
        </nav>
      </aside>
      <main className="wb-main min-w-0 flex-1">
        <div className="mx-auto w-full max-w-5xl px-5 py-8 sm:px-8 sm:py-10">
          <Outlet />
        </div>
      </main>
    </div>
  );
}
