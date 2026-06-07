import type { ReactNode } from "react";

import { Table } from "@/components/ui/table";
import { cn } from "@/lib/utils";

type DataTableProps = {
  children: ReactNode;
  className?: string;
};

/** Mint-bordered table shell used across guided app list pages. */
export function DataTable({ children, className }: DataTableProps) {
  return (
    <div
      className={cn(
        "overflow-hidden rounded-lg border border-mint-200 bg-surface",
        className,
      )}
    >
      <Table
        className={cn(
          "[&_thead]:bg-muted/60 [&_th]:px-3 [&_th]:py-2 [&_th]:text-[0.6875rem] [&_th]:font-semibold [&_th]:uppercase [&_th]:tracking-wide [&_th]:text-muted-foreground",
          "[&_td]:px-3 [&_td]:py-2",
        )}
      >
        {children}
      </Table>
    </div>
  );
}
