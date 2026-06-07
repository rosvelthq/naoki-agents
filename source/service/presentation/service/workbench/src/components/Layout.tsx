import { NavLink, Outlet, useLocation } from "react-router-dom";

import { guidedAppNav } from "@/app/guidedNav";
import { WorkbenchHeader } from "@/components/WorkbenchHeader";
import { cn } from "@/lib/utils";
import { useWorkbenchStore } from "@/store/workbenchStore";

const navClass = ({ isActive }: { isActive: boolean }) =>
  cn(
    "block rounded-lg px-3 py-2 text-[0.8125rem] font-medium transition-colors",
    isActive
      ? "bg-panel text-ink ring-1 ring-border/60"
      : "text-ink-muted hover:bg-panel/70 hover:text-ink-secondary",
  );

const submenuClass = ({ isActive }: { isActive: boolean }) =>
  cn(
    "block rounded-md px-2.5 py-1.5 text-[0.8125rem] transition-colors",
    isActive
      ? "font-medium text-ink"
      : "text-ink-muted hover:text-ink-secondary",
  );

const primaryNav = [
  { to: "/", label: "Overview", end: true },
  { to: "/app", label: "Guided app" },
  { to: "/playground", label: "HTTP playground" },
  { to: "/api", label: "API reference" },
] as const;

const integrationNav = [{ to: "/integrations/github/oauth", label: "GitHub OAuth" }] as const;

export function Layout() {
  const location = useLocation();
  const guidedActive = location.pathname === "/app" || location.pathname.startsWith("/app/");
  const organizationId = useWorkbenchStore((s) => s.organizationId);

  return (
    <div className="flex min-h-screen bg-surface">
      <aside className="flex w-56 shrink-0 flex-col border-r border-border/50 bg-surface-secondary/40">
        <div className="px-4 py-5">
          <div className="text-[0.6875rem] font-medium tracking-wide text-ink-subtle">Naoki</div>
          <h1 className="mt-0.5 text-base font-semibold tracking-tight text-ink">Workbench</h1>
        </div>
        <nav className="flex flex-1 flex-col gap-5 px-3 pb-6" aria-label="Workbench">
          <div className="space-y-0.5">
            <div className="px-3 pb-1.5 text-[0.6875rem] font-medium text-ink-subtle">Develop</div>
            {primaryNav.map((item) => (
              <NavLink key={item.to} to={item.to} end={"end" in item ? item.end : false} className={navClass}>
                {item.label}
              </NavLink>
            ))}
          </div>

          <div className="space-y-0.5">
            <div className="px-3 pb-1.5 text-[0.6875rem] font-medium text-ink-subtle">Integrations</div>
            {integrationNav.map((item) => (
              <NavLink key={item.to} to={item.to} className={navClass}>
                {item.label}
              </NavLink>
            ))}
          </div>

          {guidedActive ? (
            <div className="space-y-0.5 border-t border-border/40 pt-4">
              <div className="px-3 pb-1.5 text-[0.6875rem] font-medium text-ink-subtle">Guided app</div>
              <div className="ml-2 space-y-0.5 border-l border-border/50 pl-3">
                {guidedAppNav.map((item) => (
                  <NavLink key={item.to} to={item.to} end={"end" in item ? item.end : false} className={submenuClass}>
                    {item.label}
                  </NavLink>
                ))}
                {organizationId.trim() ? (
                  <NavLink
                    to={`/app/organizations/${encodeURIComponent(organizationId)}/members`}
                    className={submenuClass}
                  >
                    Members
                  </NavLink>
                ) : null}
              </div>
            </div>
          ) : null}
        </nav>
      </aside>
      <main className="wb-main min-w-0 flex-1">
        <div className="grid min-h-screen grid-rows-[auto_1fr]">
          <div className="sticky top-0 z-10 border-b border-border/40 bg-surface/85 px-6 py-3 backdrop-blur-sm sm:px-10">
            <WorkbenchHeader />
          </div>
          <div className="mx-auto w-full max-w-6xl px-6 py-10 sm:px-10 sm:py-12">
            <Outlet />
          </div>
        </div>
      </main>
    </div>
  );
}
