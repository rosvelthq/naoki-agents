import { Check, Copy } from "lucide-react";
import { useState } from "react";

import { cn } from "@/lib/utils";

type Segment = {
  text: string;
  /** When set, this segment is the copy target (label for clipboard prompt). */
  copyLabel?: string;
};

type Props = {
  method?: string;
  segments: Segment[];
};

/** One-line API resource bar — method badge, monospace path, copy on marked segment. */
export function WorkbenchResourceId({ method = "GET", segments }: Props) {
  const [copied, setCopied] = useState(false);
  const copySegment = segments.find((s) => s.copyLabel);
  const copyValue = copySegment?.text ?? "";
  const copyLabel = copySegment?.copyLabel ?? "value";

  async function onCopy() {
    if (!copyValue) {
      return;
    }
    try {
      await navigator.clipboard.writeText(copyValue);
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1500);
    } catch {
      window.prompt(`Copy ${copyLabel}`, copyValue);
    }
  }

  return (
    <div className="inline-flex max-w-full min-w-0 items-center gap-2 rounded-lg border border-mint-200/70 bg-mint-50/50 px-2.5 py-1.5 shadow-[0_1px_2px_rgb(15_31_26/0.03)]">
      <span className="shrink-0 rounded bg-mint-200/90 px-1.5 py-0.5 text-[10px] font-semibold tracking-wide text-mint-900">
        {method}
      </span>
      <p className="min-w-0 truncate font-mono text-[11px] leading-none text-ink-muted">
        {segments.map((segment, index) =>
          segment.copyLabel ? (
            <button
              key={`${segment.text}-${index}`}
              type="button"
              onClick={() => void onCopy()}
              className={cn(
                "mx-0 inline cursor-pointer border-0 bg-transparent p-0 font-inherit text-inherit underline decoration-mint-400/80 decoration-dotted underline-offset-[3px] transition-colors",
                copied ? "text-mint-800 decoration-solid" : "text-ink-secondary hover:text-primary hover:decoration-primary/50",
              )}
              title={`Copy ${copyLabel}`}
            >
              {segment.text}
            </button>
          ) : (
            <span key={`${segment.text}-${index}`}>{segment.text}</span>
          ),
        )}
      </p>
      {copySegment ? (
        <button
          type="button"
          onClick={() => void onCopy()}
          className="inline-flex shrink-0 items-center justify-center rounded-md p-0.5 text-ink-subtle transition-colors hover:bg-mint-100 hover:text-ink-secondary"
          title={`Copy ${copyLabel}`}
          aria-label={`Copy ${copyLabel}`}
        >
          {copied ? (
            <Check aria-hidden className="size-3.5" strokeWidth={2.25} />
          ) : (
            <Copy aria-hidden className="size-3.5" strokeWidth={2.25} />
          )}
        </button>
      ) : null}
    </div>
  );
}
