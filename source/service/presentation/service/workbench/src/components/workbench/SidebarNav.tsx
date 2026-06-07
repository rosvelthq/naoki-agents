import type { LucideIcon } from "lucide-react";
import { ChevronRight } from "lucide-react";
import { useEffect, useState } from "react";
import { NavLink, useLocation } from "react-router-dom";

import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import { cn } from "@/lib/utils";

export type SidebarNavItem = {
  to: string;
  label: string;
  end?: boolean;
  icon?: LucideIcon;
};

export type SidebarNavSectionConfig = {
  label: string;
  items: readonly SidebarNavItem[];
  isRouteActive: (pathname: string) => boolean;
};

function SidebarNavLink({ item }: { item: SidebarNavItem }) {
  const Icon = item.icon;

  return (
    <NavLink
      to={item.to}
      end={item.end}
      className={({ isActive }) =>
        cn(
          "flex w-full items-center gap-2 rounded-md px-2.5 py-2 text-sm outline-none transition-colors focus-visible:ring-2 focus-visible:ring-sidebar-ring",
          isActive
            ? "bg-sidebar-accent font-medium text-sidebar-accent-foreground"
            : "text-sidebar-foreground/75 hover:bg-sidebar-accent/70 hover:text-sidebar-accent-foreground",
        )
      }
    >
      {Icon ? <Icon className="size-4 shrink-0 opacity-70" aria-hidden /> : null}
      <span className="truncate">{item.label}</span>
    </NavLink>
  );
}

function SidebarNavSection({ label, items, isRouteActive }: SidebarNavSectionConfig) {
  const { pathname } = useLocation();
  const sectionActive = isRouteActive(pathname);
  const [open, setOpen] = useState(sectionActive);

  useEffect(() => {
    if (sectionActive) {
      setOpen(true);
    }
  }, [sectionActive]);

  return (
    <Collapsible open={open} onOpenChange={setOpen}>
      <CollapsibleTrigger
        className={cn(
          "flex w-full items-center justify-between rounded-md px-2.5 py-1.5 outline-none transition-colors",
          "hover:bg-sidebar-accent/50 focus-visible:ring-2 focus-visible:ring-sidebar-ring",
          "group/trigger [&[data-state=open]_svg]:rotate-90",
        )}
      >
        <span className="text-[0.6875rem] font-semibold uppercase tracking-wider text-muted-foreground">
          {label}
        </span>
        <ChevronRight
          className="size-3.5 shrink-0 text-muted-foreground transition-transform duration-200"
          aria-hidden
        />
      </CollapsibleTrigger>
      <CollapsibleContent>
        <ul className="mt-0.5 space-y-0.5">
          {items.map((item) => (
            <li key={item.to}>
              <SidebarNavLink item={item} />
            </li>
          ))}
        </ul>
      </CollapsibleContent>
    </Collapsible>
  );
}

type WorkbenchSidebarNavProps = {
  sections: readonly SidebarNavSectionConfig[];
};

export function WorkbenchSidebarNav({ sections }: WorkbenchSidebarNavProps) {
  return (
    <nav className="flex flex-1 flex-col gap-3 overflow-y-auto p-2" aria-label="Workbench">
      {sections.map((section) => (
        <SidebarNavSection key={section.label} {...section} />
      ))}
    </nav>
  );
}
