import type { LastResponse } from "@/store/workbenchStore";
import { formatBodyText } from "@/lib/formatJson";

type ResponsePanelProps = {
  lastResponse: LastResponse | null;
  lastError: string | null;
};

export function ResponsePanel({ lastResponse, lastError }: ResponsePanelProps) {
  const responseDisplay = lastResponse ? formatBodyText(lastResponse.bodyText) : "";

  return (
    <section className="min-h-[12rem] flex-1 space-y-4">
      <h3 className="text-sm font-medium text-ink">Response</h3>
      {lastError ? (
        <p className="text-sm text-red-700">{lastError}</p>
      ) : null}
      {lastResponse ? (
        <div className="space-y-3">
          <div className="flex flex-wrap items-baseline gap-x-3 gap-y-1 text-sm">
            <span
              className={
                lastResponse.status >= 400 ? "font-semibold text-red-700" : "font-semibold text-primary"
              }
            >
              {lastResponse.status} {lastResponse.statusText}
            </span>
            <span className="text-ink-muted">
              {lastResponse.method} · {lastResponse.durationMs}ms
            </span>
          </div>
          <div className="break-all font-mono text-xs text-ink-muted">{lastResponse.requestUrl}</div>
          <pre className="max-h-[480px] overflow-auto rounded-lg bg-mint-50/70 p-4 text-xs leading-relaxed text-ink-secondary">
            {responseDisplay || "(empty body)"}
          </pre>
        </div>
      ) : (
        <p className="text-sm text-ink-muted">Send a request to see the response here.</p>
      )}
    </section>
  );
}
