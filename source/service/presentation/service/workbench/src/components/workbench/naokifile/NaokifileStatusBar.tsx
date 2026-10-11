type Props = {
  readiness: string;
  readinessTone: "ok" | "busy" | "warn" | "bad" | "idle";
  repository: string;
  branch?: string;
  path: string;
  line: number;
  column: number;
  totalLines: number;
  /** LF or CRLF, detected from the buffer. */
  eol: string;
  dirty: boolean;
};

const DOT: Record<Props["readinessTone"], string> = {
  ok: "bg-emerald-400",
  busy: "bg-sky-400",
  warn: "bg-amber-400",
  bad: "bg-rose-400",
  idle: "bg-white/30",
};

export function NaokifileStatusBar({
  readiness,
  readinessTone,
  repository,
  branch,
  path,
  line,
  column,
  totalLines,
  eol,
  dirty,
}: Props) {
  return (
    <div className="flex shrink-0 flex-wrap items-center gap-x-4 gap-y-1 border-t border-border bg-panel/90 px-3 py-1 text-[11px] text-ink-muted">
      <span className="flex items-center gap-1.5">
        <span className={`inline-block h-2 w-2 rounded-full ${DOT[readinessTone]}`} aria-hidden="true" />
        <span className="font-medium text-ink-secondary">{readiness}</span>
      </span>
      <span className="truncate">
        {repository}
        {branch ? ` · ${branch}` : ""}
      </span>
      <span className="truncate">{path}</span>
      {dirty ? <span className="font-medium text-amber-600">unsaved</span> : null}
      <span className="ml-auto tabular-nums">
        Ln {line}, Col {column}
      </span>
      <span className="tabular-nums">{totalLines} lines</span>
      <span>{eol}</span>
      <span>UTF-8</span>
    </div>
  );
}
