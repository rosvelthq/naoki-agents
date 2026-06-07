import type { ReactNode } from "react";

import { cn } from "@/lib/utils";

type KeyValueRow = {
  label: string;
  value: ReactNode;
};

type KeyValueGridProps = {
  rows: KeyValueRow[];
  className?: string;
};

/** Two-column label/value grid for guided app detail panels. */
export function KeyValueGrid({ rows, className }: KeyValueGridProps) {
  return (
    <div className={cn("grid grid-cols-[7.5rem_1fr] gap-x-4 gap-y-1.5 text-sm sm:grid-cols-[120px_1fr]", className)}>
      {rows.map((row) => (
        <div key={row.label} className="contents">
          <span className="text-ink-muted">{row.label}</span>
          <div className="min-w-0 text-ink">{row.value}</div>
        </div>
      ))}
    </div>
  );
}
