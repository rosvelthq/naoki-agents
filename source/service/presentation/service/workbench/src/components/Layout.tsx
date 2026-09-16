import {
  BookOpen,
  Building2,
  Code2,
  CreditCard,
  FileStack,
  FolderKanban,
  Home,
  LayoutDashboard,
  Plug,
  Server,
  Shield,
  Terminal,
  User,
  Users,
  Zap,
} from "lucide-react";
import { Outlet } from "react-router-dom";

import { guidedAppNav } from "@/app/guidedNav";
import { WorkbenchHeader } from "@/components/WorkbenchHeader";
import type { SidebarNavItem, SidebarNavSectionConfig } from "@/components/workbench/SidebarNav";
import { WorkbenchSidebarNav } from "@/components/workbench/SidebarNav";
import { useWorkbenchStore } from "@/store/workbenchStore";

const developNav: SidebarNavItem[] = [
  { to: "/", label: "Overview", end: true, icon: LayoutDashboard },
  { to: "/playground", label: "HTTP playground", icon: Terminal },
  { to: "/api", label: "API reference", icon: Code2 },
];

const integrationNav: SidebarNavItem[] = [
  { to: "/integrations/github/oauth", label: "GitHub OAuth", icon: Plug },
  { to: "/integrations/actions", label: "Actions (runs)", icon: Zap },
  { to: "/app/mcp-servers", label: "MCP servers", icon: Server },
];

const guidedIcons: Record<string, typeof Home> = {
  "/app": Home,
  "/app/account": User,
  "/app/organizations": Building2,
  "/app/billing": CreditCard,
  "/app/projects": FolderKanban,
  "/app/templates": FileStack,
  "/app/roles/org": Shield,
};

function isGuidedAppRoute(pathname: string) {
  return pathname === "/app" || pathname.startsWith("/app/");
}

function isDeveloperToolsRoute(pathname: string) {
  return pathname === "/" || pathname.startsWith("/playground") || pathname.startsWith("/api");
}

function isIntegrationsRoute(pathname: string) {
  return (
    pathname.startsWith("/integrations") ||
    pathname.startsWith("/app/mcp-servers")
  );
}

export function Layout() {
  const organizationId = useWorkbenchStore((s) => s.organizationId);

  const guidedItems: SidebarNavItem[] = [
    ...guidedAppNav.map((item) => ({
      ...item,
      icon: guidedIcons[item.to] ?? BookOpen,
    })),
    ...(organizationId.trim()
      ? [
          {
            to: `/app/organizations/${encodeURIComponent(organizationId)}/members`,
            label: "Members",
            icon: Users,
          } satisfies SidebarNavItem,
        ]
      : []),
  ];

  const sections: SidebarNavSectionConfig[] = [
    {
      label: "Guided app",
      items: guidedItems,
      isRouteActive: isGuidedAppRoute,
    },
    {
      label: "Developer tools",
      items: developNav,
      isRouteActive: isDeveloperToolsRoute,
    },
    {
      label: "Integrations",
      items: integrationNav,
      isRouteActive: isIntegrationsRoute,
    },
  ];

  return (
    <div className="flex min-h-screen bg-background">
      <aside className="flex w-60 shrink-0 flex-col border-r border-sidebar-border bg-sidebar text-sidebar-foreground">
        <div className="flex h-14 shrink-0 items-center gap-2 border-b border-sidebar-border px-4">
          <div className="flex size-8 items-center justify-center rounded-lg bg-primary/10 text-primary">
            <BookOpen className="size-4" aria-hidden />
          </div>
          <div className="min-w-0 leading-tight">
            <div className="truncate text-[0.6875rem] font-medium text-muted-foreground">Naoki</div>
            <div className="truncate text-sm font-semibold tracking-tight">Workbench</div>
          </div>
        </div>

        <WorkbenchSidebarNav sections={sections} />
      </aside>

      <main className="wb-main min-w-0 flex-1">
        <div className="grid min-h-screen grid-rows-[auto_1fr]">
          <div className="sticky top-0 z-10 border-b border-border/40 bg-background/85 px-6 py-3 backdrop-blur-sm sm:px-10">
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
