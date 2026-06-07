import { Link } from "react-router-dom";

import { cn } from "@/lib/utils";

export type GuidedBreadcrumbItem = {
  label: string;
  to?: string;
  title?: string;
  current?: boolean;
};

type GuidedBreadcrumbProps = {
  items: GuidedBreadcrumbItem[];
  className?: string;
};

/** Shared breadcrumb trail for nested guided app routes. */
export function GuidedBreadcrumb({ items, className }: GuidedBreadcrumbProps) {
  return (
    <nav
      aria-label="Breadcrumb"
      className={cn("flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-ink-muted", className)}
    >
      {items.map((item, index) => (
        <span key={`${item.label}-${index}`} className="contents">
          {index > 0 ? <span className="shrink-0 text-ink-subtle" aria-hidden>/</span> : null}
          {item.current ? (
            <span className="font-medium text-ink-secondary" aria-current="page">
              {item.label}
            </span>
          ) : item.to ? (
            <Link
              to={item.to}
              className="min-w-0 max-w-[min(14rem,42vw)] shrink-0 truncate font-medium text-primary hover:underline"
              title={item.title}
            >
              {item.label}
            </Link>
          ) : (
            <span className="font-medium text-ink-secondary">{item.label}</span>
          )}
        </span>
      ))}
    </nav>
  );
}
