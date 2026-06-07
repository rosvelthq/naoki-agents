import type { ReactNode } from "react";

import { cn } from "@/lib/utils";

type CalloutTone = "info" | "warning" | "tip" | "success";

const toneClass: Record<CalloutTone, string> = {
  info: "border-sky-200/80 bg-sky-50/90 text-sky-950",
  warning: "border-amber-200/80 bg-amber-50/90 text-amber-950",
  tip: "border-mint-200/80 bg-mint-50/90 text-mint-950",
  success: "border-emerald-200/80 bg-emerald-50/90 text-emerald-950",
};

type CalloutProps = {
  tone?: CalloutTone;
  title?: string;
  children: ReactNode;
  className?: string;
};

export function Callout({ tone = "info", title, children, className }: CalloutProps) {
  return (
    <div
      className={cn(
        "rounded-xl border px-4 py-3 text-sm leading-relaxed",
        toneClass[tone],
        className,
      )}
    >
      {title ? <div className="mb-1 font-semibold">{title}</div> : null}
      {children}
    </div>
  );
}
