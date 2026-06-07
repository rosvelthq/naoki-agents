import type { ReactNode } from "react";

import { cn } from "@/lib/utils";

type GuidedSectionProps = {
  title?: ReactNode;
  description?: ReactNode;
  actions?: ReactNode;
  children: ReactNode;
  /** Subtle divider below — use between major blocks, not around every block. */
  divided?: boolean;
  className?: string;
};

/** Airy content section — typography and spacing, not a card box. */
export function GuidedSection({
  title,
  description,
  actions,
  children,
  divided = false,
  className,
}: GuidedSectionProps) {
  const hasHeader = Boolean(title || description || actions);

  return (
    <section
      className={cn(
        "space-y-3",
        divided && "border-b border-mint-200 pb-7 last:border-b-0 last:pb-0",
        className,
      )}
    >
      {hasHeader ? (
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0 space-y-1">
            {title ? (
              <h3 className="text-sm font-semibold tracking-tight text-ink">{title}</h3>
            ) : null}
            {description ? (
              <div className="text-sm leading-relaxed text-ink-muted">{description}</div>
            ) : null}
          </div>
          {actions ? <div className="flex shrink-0 flex-wrap items-center gap-2">{actions}</div> : null}
        </div>
      ) : null}
      {children}
    </section>
  );
}
