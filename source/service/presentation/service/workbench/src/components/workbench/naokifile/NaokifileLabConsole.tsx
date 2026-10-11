import { useEffect, useRef } from "react";

import type { NaokifileEvaluation } from "@/lib/naokifileApi";
import { evaluationConsoleLines, logTailLines, type ConsoleLine } from "@/lib/naokifileConsole";
import { evaluationWaitingOnUser } from "@/lib/naokifileJourney";

type Props = {
  liveNote: string | null;
  evaluations: NaokifileEvaluation[];
  activeEvaluationId: string | null;
  isActive: (state: string | undefined) => boolean;
  /** Captured log tail by evaluation id, fetched on failure. */
  logTails?: Record<string, string>;
};

const GLYPH: Record<ConsoleLine["glyph"], { mark: string; className: string }> = {
  pending: { mark: "·", className: "text-white/35" },
  running: { mark: "▸", className: "text-sky-300" },
  ok: { mark: "✓", className: "text-emerald-300" },
  fail: { mark: "✗", className: "text-rose-300" },
  info: { mark: "i", className: "text-white/45" },
};

function ConsoleRow({ line }: { line: ConsoleLine }) {
  const glyph = GLYPH[line.glyph];
  return (
    <div className="flex items-baseline gap-2">
      <span className="w-[62px] shrink-0 tabular-nums text-white/35">{line.time || "--:--:--"}</span>
      <span className={`w-3 shrink-0 ${glyph.className}`}>{glyph.mark}</span>
      <span className="min-w-0 flex-1 truncate text-white/80">{line.text}</span>
      <span className="shrink-0 tabular-nums text-white/35">{line.duration}</span>
    </div>
  );
}

export function NaokifileLabConsole({
  liveNote,
  evaluations,
  activeEvaluationId,
  isActive,
  logTails,
}: Props) {
  const scroller = useRef<HTMLDivElement | null>(null);
  const anyActive = evaluations.some((item) => isActive(item.state)) || Boolean(activeEvaluationId);

  // Follow the tail while something is running; leave scroll alone once idle so
  // a user reading a failure is not yanked back down.
  useEffect(() => {
    if (!anyActive || !scroller.current) return;
    scroller.current.scrollTop = scroller.current.scrollHeight;
  }, [anyActive, evaluations]);

  // Oldest first: a log reads top-down.
  const ordered = [...evaluations].reverse();

  return (
    <div className="flex min-h-0 flex-col border-t border-border bg-[#0f1412] text-[12px] text-white/85">
      <div className="flex items-center justify-between gap-2 border-b border-white/10 px-3 py-1.5">
        <span className="font-semibold tracking-wide text-white/70">Console</span>
        <span className="truncate font-mono text-[11px] text-white/45">{liveNote ?? "Idle"}</span>
      </div>
      <div
        ref={scroller}
        className="min-h-0 flex-1 overflow-auto px-3 py-2 font-mono leading-5"
        aria-live="polite"
      >
        {ordered.length === 0 ? (
          <p className="text-white/40">No evaluation output yet. Build writes status here.</p>
        ) : (
          ordered.map((evaluation) => {
            const waiting = evaluationWaitingOnUser(evaluation.state);
            const tail = logTails?.[evaluation.id];
            return (
              <div key={evaluation.id} className="mb-2 last:mb-0">
                {evaluationConsoleLines(evaluation).map((line) => (
                  <ConsoleRow key={line.key} line={line} />
                ))}
                {waiting ? (
                  <div className="pl-[76px] text-amber-200">↳ {waiting}</div>
                ) : null}
                {tail ? (
                  <pre className="ml-[76px] mt-1 max-h-48 overflow-auto whitespace-pre-wrap rounded border border-white/10 bg-black/40 p-2 text-[11px] leading-4 text-white/70">
                    {logTailLines(tail).join("\n")}
                  </pre>
                ) : null}
              </div>
            );
          })
        )}
      </div>
    </div>
  );
}
