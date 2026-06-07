import { Outlet, useLocation } from "react-router-dom";

import { PageHeader } from "@/components/workbench/PageHeader";

/** Guided app layout — hub header only on /app home; sub-routes bring their own title. */
export function AppShell() {
  const { pathname } = useLocation();
  const isHome = pathname === "/app" || pathname === "/app/";

  return (
    <div className="space-y-6">
      {isHome ? (
        <PageHeader
          title="Guided app"
          description="Forms for orgs, projects, and tickets. Session and org live in the workspace bar above."
        />
      ) : null}
      <Outlet />
    </div>
  );
}
