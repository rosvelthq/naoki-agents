import type { ReactNode } from "react";

import { InputGroup } from "@/components/ui/input-group";
import { cn } from "@/lib/utils";

type Props = {
  label: ReactNode;
  children: ReactNode;
  className?: string;
};

/** Single-line field: muted prefix label flush against the editable control. */
export function InputStyleWrapper({ label, children, className }: Props) {
  return (
    <InputGroup
      className={cn(
        "min-w-0 flex-1 gap-0 px-2.5 text-sm",
        "[&_[data-slot=input-group-control]]:min-w-[3rem] [&_[data-slot=input-group-control]]:flex-1",
        "[&_[data-slot=input-group-control]]:px-0 [&_[data-slot=input-group-control]]:text-sm",
        className,
      )}
    >
      <span className="shrink-0 select-none text-ink-muted/50">{label}</span>
      {children}
    </InputGroup>
  );
}
