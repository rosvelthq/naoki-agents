import type { ReactNode } from "react";

import { cn } from "@/lib/utils";

type DataTableProps = {
  children: ReactNode;
  className?: string;
};

/** Mint-bordered table shell used across guided app list pages. */
export function DataTable({ children, className }: DataTableProps) {
  return (
    <div className={cn("wb-table-wrap", className)}>
      <table className="wb-table">{children}</table>
    </div>
  );
}
