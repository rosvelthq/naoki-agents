import type { DiffRow } from "@/lib/naokifileDiff";

type Props = {
  rows: DiffRow[];
  emptyHint: string;
  baseLabel?: string;
  incomingLabel?: string;
  className?: string;
};

const MARKER_STYLE: Record<DiffRow["marker"], { cell: string; left: string; right: string }> = {
  "=": { cell: "text-white/25", left: "text-white/60", right: "text-white/60" },
  "-": { cell: "text-rose-300", left: "bg-rose-500/15 text-rose-100", right: "" },
  "+": { cell: "text-emerald-300", left: "", right: "bg-emerald-500/15 text-emerald-100" },
  "~": { cell: "text-amber-300", left: "bg-rose-500/15 text-rose-100", right: "bg-emerald-500/15 text-emerald-100" },
};

function Side({ text, no, className }: { text: string | null; no: number | null; className: string }) {
  return (
    <div className={`flex min-w-0 flex-1 gap-2 px-2 ${className}`}>
      <span className="w-7 shrink-0 select-none text-right tabular-nums text-white/25">{no ?? ""}</span>
      <span className="min-w-0 flex-1 whitespace-pre-wrap break-words">{text ?? ""}</span>
    </div>
  );
}

export function NaokifileDiffPanel({
  rows,
  emptyHint,
  baseLabel = "Base (current)",
  incomingLabel = "Incoming (proposed)",
  className,
}: Props) {
  if (rows.length === 0) {
    return <p className="p-3 text-sm text-ink-muted">{emptyHint}</p>;
  }
  const changed = rows.filter((row) => row.marker !== "=").length;
  return (
    <div className={className}>
      <div className="flex items-center gap-2 border-b border-white/10 bg-[#1b2130] px-3 py-1.5 text-[11px] font-medium text-white/60">
        <span className="flex-1 text-center">{baseLabel}</span>
        <span className="w-6 shrink-0" />
        <span className="flex-1 text-center">{incomingLabel}</span>
        <span className="shrink-0 tabular-nums text-white/40">{changed} changed</span>
      </div>
      <div
        className="min-h-0 flex-1 overflow-auto bg-code-bg font-mono text-xs leading-5"
        aria-label="NAOKIFILE diff"
      >
        {rows.map((row, index) => {
          const style = MARKER_STYLE[row.marker];
          return (
            <div key={`${index}-${row.marker}`} className="flex items-stretch">
              <Side text={row.left} no={row.leftNo} className={style.left} />
              <span
                className={`w-6 shrink-0 select-none border-x border-white/5 text-center ${style.cell}`}
                aria-hidden="true"
              >
                {row.marker}
              </span>
              <Side text={row.right} no={row.rightNo} className={style.right} />
            </div>
          );
        })}
      </div>
    </div>
  );
}
