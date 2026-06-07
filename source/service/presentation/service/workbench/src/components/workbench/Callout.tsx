import type { ReactNode } from "react";

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { cn } from "@/lib/utils";

type CalloutTone = "info" | "warning" | "tip" | "success";

const toneClass: Record<CalloutTone, string> = {
  info: "border-sky-200/80 bg-sky-50/90 text-sky-950 [&_[data-slot=alert-description]]:text-sky-900/90",
  warning: "border-amber-200/80 bg-amber-50/90 text-amber-950 [&_[data-slot=alert-description]]:text-amber-900/90",
  tip: "border-mint-200/80 bg-mint-50/90 text-mint-950 [&_[data-slot=alert-description]]:text-mint-900/90",
  success: "border-emerald-200/80 bg-emerald-50/90 text-emerald-950 [&_[data-slot=alert-description]]:text-emerald-900/90",
};

type CalloutProps = {
  tone?: CalloutTone;
  title?: string;
  children: ReactNode;
  className?: string;
};

export function Callout({ tone = "info", title, children, className }: CalloutProps) {
  return (
    <Alert className={cn("rounded-xl px-4 py-3 leading-relaxed", toneClass[tone], className)}>
      {title ? <AlertTitle className="mb-1 text-sm font-semibold">{title}</AlertTitle> : null}
      <AlertDescription className="text-sm">{children}</AlertDescription>
    </Alert>
  );
}
