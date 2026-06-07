import type { ReactNode } from "react";

type GuidedPageIntroProps = {
  title: string;
  description?: ReactNode;
  actions?: ReactNode;
};

/** Page-level title for guided routes — one header, no AppShell duplicate. */
export function GuidedPageIntro({ title, description, actions }: GuidedPageIntroProps) {
  return (
    <header className="flex flex-wrap items-start justify-between gap-3">
      <div className="min-w-0 space-y-1">
        <h2 className="text-2xl font-semibold tracking-tight text-ink">{title}</h2>
        {description ? <p className="max-w-2xl text-[0.9375rem] leading-relaxed text-ink-muted">{description}</p> : null}
      </div>
      {actions ? <div className="flex shrink-0 flex-wrap gap-2">{actions}</div> : null}
    </header>
  );
}
