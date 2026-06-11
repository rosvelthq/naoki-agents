import { useState } from "react";
import { ChevronRight } from "lucide-react";

import type { TicketEventRow } from "@/app/types";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import { markdownToSafeHtml } from "@/lib/markdownSafe";
import { ticketEventKindLabel } from "@/lib/ticketEventDisplay";
import {
  sanitizeLegacyEvaluatedDisplay,
  sanitizeLegacyExecutionDisplay,
  sanitizeLegacyExecutionTechnical,
} from "@/lib/ticketEventPayload";

type MessageView = "user" | "technical";

function payloadRecord(payload: unknown): Record<string, unknown> | null {
  if (!payload || typeof payload !== "object" || Array.isArray(payload)) {
    return null;
  }
  return payload as Record<string, unknown>;
}

function strField(o: Record<string, unknown>, key: string): string | undefined {
  const v = o[key];
  return typeof v === "string" && v.trim() !== "" ? v : undefined;
}

function numField(o: Record<string, unknown>, key: string): number | undefined {
  const v = o[key];
  return typeof v === "number" ? v : undefined;
}

function MarkdownBlock({ text }: { text: string }) {
  return (
    <div
      className="ticket-md-preview mt-2 text-sm"
      dangerouslySetInnerHTML={{ __html: markdownToSafeHtml(text) }}
    />
  );
}

function MetaChips({ items }: { items: Array<{ label: string; value: string }> }) {
  if (items.length === 0) {
    return null;
  }
  return (
    <div className="mt-2 flex flex-wrap gap-1.5">
      {items.map((item) => (
        <span
          key={`${item.label}-${item.value}`}
          className="rounded bg-surface-secondary px-1.5 py-0.5 text-[10px] font-medium text-ink-secondary"
        >
          {item.label}: {item.value}
        </span>
      ))}
    </div>
  );
}

function MessageViewToggle({
  view,
  onViewChange,
}: {
  view: MessageView;
  onViewChange: (view: MessageView) => void;
}) {
  return (
    <div className="wb-view-toggle" role="group" aria-label="Message view">
      <button
        type="button"
        className="wb-view-toggle-btn"
        data-active={view === "user"}
        aria-pressed={view === "user"}
        onClick={() => onViewChange("user")}
      >
        User
      </button>
      <button
        type="button"
        className="wb-view-toggle-btn"
        data-active={view === "technical"}
        aria-pressed={view === "technical"}
        onClick={() => onViewChange("technical")}
      >
        Technical
      </button>
    </div>
  );
}

type DualMessageOptions = {
  userHint?: string;
  technicalHint?: string;
  technicalPlain?: boolean;
  sanitizeUser?: (text: string) => string;
  sanitizeTechnical?: (text: string) => string;
};

/** Renders display_message / technical_message — never falls back across views. */
function DualMessageSection({ o, options }: { o: Record<string, unknown>; options?: DualMessageOptions }) {
  const userRaw = strField(o, "display_message");
  const technicalRaw = strField(o, "technical_message");
  const user = userRaw && options?.sanitizeUser ? options.sanitizeUser(userRaw) : userRaw;
  const technical =
    technicalRaw && options?.sanitizeTechnical ? options.sanitizeTechnical(technicalRaw) : technicalRaw;
  const hasDual = !!(user && technical);
  const [view, setView] = useState<MessageView>("user");

  if (!user && !technical) {
    return null;
  }

  const text = view === "user" ? user : technical;
  const emptyLabel =
    view === "user" ? "No user-facing summary." : "No technical context.";

  return (
    <div className="mt-1">
      {hasDual ? (
        <div className="mb-1 flex flex-wrap items-center gap-2">
          <MessageViewToggle view={view} onViewChange={setView} />
          <span className="text-[10px] text-ink-muted">
            {view === "user"
              ? (options?.userHint ?? "User-facing summary")
              : (options?.technicalHint ?? "Technical context")}
          </span>
        </div>
      ) : null}
      {!text ? (
        <p className="text-xs text-ink-muted">{emptyLabel}</p>
      ) : view === "technical" && options?.technicalPlain ? (
        <pre className="mt-2 max-h-96 overflow-auto whitespace-pre-wrap rounded-md border border-border/50 bg-panel/80 p-2 font-mono text-[11px] leading-relaxed text-ink-secondary">
          {text}
        </pre>
      ) : (
        <MarkdownBlock text={text} />
      )}
    </div>
  );
}

function PayloadJsonDetails({ payload }: { payload: unknown }) {
  if (payload === undefined || payload === null) {
    return null;
  }

  let jsonText: string;
  try {
    jsonText = JSON.stringify(payload, null, 2);
  } catch {
    return null;
  }

  return (
    <Collapsible className="mt-3 border-t border-border/30 pt-2">
      <CollapsibleTrigger className="group flex w-full items-center gap-1 text-left text-[11px] font-medium text-ink-muted hover:text-ink-secondary">
        <ChevronRight
          className="size-3 shrink-0 transition-transform group-data-[state=open]:rotate-90"
          aria-hidden
        />
        Raw JSON payload
      </CollapsibleTrigger>
      <CollapsibleContent>
        <pre className="mt-1.5 max-h-72 overflow-auto rounded-md border border-border/50 bg-panel/80 p-2 font-mono text-[10px] leading-relaxed text-ink-secondary">
          {jsonText}
        </pre>
      </CollapsibleContent>
    </Collapsible>
  );
}

function EvaluatedBody({ o }: { o: Record<string, unknown> }) {
  return (
    <>
      <MetaChips
        items={[
          ...(strField(o, "verdict") ? [{ label: "Verdict", value: o.verdict as string }] : []),
          ...(strField(o, "complexity") ? [{ label: "Complexity", value: o.complexity as string }] : []),
          ...(numField(o, "confidence") != null
            ? [{ label: "Confidence", value: String(numField(o, "confidence")) }]
            : []),
        ]}
      />
      <DualMessageSection
        o={o}
        options={{
          userHint: "Outcome for humans",
          technicalHint: "Implementation plan for agents",
          technicalPlain: true,
          sanitizeUser: sanitizeLegacyEvaluatedDisplay,
        }}
      />
    </>
  );
}

type ExecutionPullRequest = {
  repoKey?: string;
  number?: number;
  url?: string;
};

function numOrUndefined(v: unknown): number | undefined {
  return typeof v === "number" ? v : undefined;
}

function executionPullRequests(o: Record<string, unknown>): ExecutionPullRequest[] {
  const fromField = o.pull_requests ?? o.pullRequests;
  if (Array.isArray(fromField)) {
    const parsed: ExecutionPullRequest[] = [];
    for (const item of fromField) {
      if (!item || typeof item !== "object") {
        continue;
      }
      const row = item as Record<string, unknown>;
      const url = strField(row, "pr_url") ?? strField(row, "url");
      const repoKey = strField(row, "repo_key") ?? strField(row, "repoKey");
      const number = numOrUndefined(row.pr_number ?? row.prNumber ?? row.number);
      if (url || (repoKey && number != null)) {
        parsed.push({ repoKey, number, url });
      }
    }
    if (parsed.length > 0) {
      return parsed;
    }
  }

  const workspaces = Array.isArray(o.workspaces) ? o.workspaces : [];
  const legacy: ExecutionPullRequest[] = [];
  for (const ws of workspaces) {
    if (!ws || typeof ws !== "object") {
      continue;
    }
    const row = ws as Record<string, unknown>;
    const number = numOrUndefined(row.PRNumber ?? row.prNumber);
    if (number == null) {
      continue;
    }
    legacy.push({
      repoKey: strField(row, "repo_key") ?? strField(row, "repoKey"),
      number,
    });
  }
  return legacy;
}

function executionTechnicalFallback(
  o: Record<string, unknown>,
  pullRequests: ExecutionPullRequest[],
): string | undefined {
  const lines: string[] = [];
  const attemptID = strField(o, "attempt_id");
  const attemptStatus = strField(o, "attempt_status");
  const stoppedReason = strField(o, "stopped_reason");
  const failureMessage = strField(o, "failure_message");

  if (attemptID) {
    lines.push(`**Attempt:** ${attemptID}`);
  }
  if (attemptStatus) {
    lines.push(`**Status:** ${attemptStatus}`);
  }
  if (stoppedReason) {
    lines.push(`**Stop reason:** ${stoppedReason}`);
  }
  if (failureMessage) {
    if (lines.length > 0) {
      lines.push("");
    }
    lines.push(failureMessage);
  }
  if (pullRequests.length > 0) {
    if (lines.length > 0) {
      lines.push("");
    }
    lines.push("**Pull requests:**");
    for (const pr of pullRequests) {
      const label =
        pr.repoKey && pr.number != null ? `${pr.repoKey}#${pr.number}` : `PR #${pr.number ?? "?"}`;
      lines.push(pr.url ? `- ${label} — ${pr.url}` : `- ${label}`);
    }
  }
  if (lines.length === 0) {
    return undefined;
  }
  return lines.join("\n");
}

function ExecutedBody({ o }: { event: TicketEventRow; o: Record<string, unknown> }) {
  const pullRequests = executionPullRequests(o);
  const attemptStatus = strField(o, "attempt_status");
  const stoppedReason = strField(o, "stopped_reason");
  const technicalFallback = executionTechnicalFallback(o, pullRequests);
  const dualPayload =
    technicalFallback && !strField(o, "technical_message")
      ? { ...o, technical_message: technicalFallback }
      : o;

  return (
    <>
      <MetaChips
        items={[
          ...(attemptStatus ? [{ label: "Status", value: attemptStatus }] : []),
          ...(stoppedReason ? [{ label: "Stop reason", value: stoppedReason }] : []),
        ]}
      />
      {pullRequests.length > 0 ? (
        <ul className="mt-2 space-y-1 text-xs">
          {pullRequests.map((pr, i) => {
            const label =
              pr.repoKey && pr.number != null ? `${pr.repoKey}#${pr.number}` : `PR #${pr.number ?? i + 1}`;
            return (
              <li key={`${label}-${i}`}>
                {pr.url ? (
                  <a
                    href={pr.url}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="font-medium text-sky-800 underline decoration-sky-800/30 hover:decoration-sky-800"
                  >
                    {label}
                  </a>
                ) : (
                  <span className="text-ink-secondary">{label}</span>
                )}
              </li>
            );
          })}
        </ul>
      ) : null}
      <DualMessageSection
        o={dualPayload}
        options={{
          userHint: "What Naoki did",
          technicalHint: "Technical context",
          technicalPlain: true,
          sanitizeUser: (text) => sanitizeLegacyExecutionDisplay(text, attemptStatus),
          sanitizeTechnical: (text) => sanitizeLegacyExecutionTechnical(text, attemptStatus),
        }}
      />
    </>
  );
}

function DecomposedBody({ o }: { o: Record<string, unknown> }) {
  const childIds = Array.isArray(o.child_ticket_ids) ? o.child_ticket_ids : [];
  const hasDual = strField(o, "display_message") || strField(o, "technical_message");

  return (
    <>
      <MetaChips
        items={[
          ...(childIds.length > 0 ? [{ label: "Children", value: String(childIds.length) }] : []),
          ...(strField(o, "source") ? [{ label: "Source", value: o.source as string }] : []),
        ]}
      />
      {hasDual ? (
        <DualMessageSection o={o} />
      ) : (
        <>
          {strField(o, "summary") ? <MarkdownBlock text={o.summary as string} /> : null}
          {strField(o, "reasoning") ? <MarkdownBlock text={o.reasoning as string} /> : null}
        </>
      )}
    </>
  );
}

function ReviewedBody({ o }: { o: Record<string, unknown> }) {
  const findings = Array.isArray(o.findings) ? o.findings : [];

  return (
    <>
      <MetaChips
        items={[
          ...(strField(o, "verdict") ? [{ label: "Verdict", value: o.verdict as string }] : []),
          ...(numField(o, "score") != null ? [{ label: "Score", value: String(numField(o, "score")) }] : []),
          ...(findings.length > 0 ? [{ label: "Findings", value: String(findings.length) }] : []),
        ]}
      />
      {strField(o, "message") ? <MarkdownBlock text={o.message as string} /> : null}
      {findings.length > 0 ? (
        <ul className="mt-2 space-y-1 text-xs">
          {findings.slice(0, 8).map((f, i) => {
            if (!f || typeof f !== "object") {
              return null;
            }
            const row = f as Record<string, unknown>;
            const desc = strField(row, "description");
            return (
              <li key={i} className="text-ink-secondary">
                <span className="font-medium">{strField(row, "kind") ?? "FINDING"}</span>
                {strField(row, "file") ? ` · ${row.file}` : ""}
                {desc ? (
                  <span
                    className="ticket-md-preview mt-0.5 block text-[11px]"
                    dangerouslySetInnerHTML={{ __html: markdownToSafeHtml(desc) }}
                  />
                ) : null}
              </li>
            );
          })}
        </ul>
      ) : null}
    </>
  );
}

function OutboundPingBody({ o }: { o: Record<string, unknown> }) {
  const note = strField(o, "note");

  return (
    <>
      <MetaChips
        items={[
          ...(strField(o, "channel") ? [{ label: "Channel", value: o.channel as string }] : []),
          ...(strField(o, "template") ? [{ label: "Template", value: o.template as string }] : []),
          ...(strField(o, "status") ? [{ label: "Delivery", value: o.status as string }] : []),
        ]}
      />
      {note ? <MarkdownBlock text={note} /> : null}
    </>
  );
}

function DependencyHintBody({ o }: { o: Record<string, unknown> }) {
  return (
    <>
      <MetaChips
        items={[
          ...(strField(o, "rule_kind") ? [{ label: "Rule", value: o.rule_kind as string }] : []),
          ...(numField(o, "confidence") != null
            ? [{ label: "Confidence", value: String(numField(o, "confidence")) }]
            : []),
          ...(strField(o, "blocker_ticket_id")
            ? [{ label: "Blocker", value: (o.blocker_ticket_id as string).slice(0, 8) + "…" }]
            : []),
        ]}
      />
      {strField(o, "display_message") ? <MarkdownBlock text={o.display_message as string} /> : null}
    </>
  );
}

function FriendlyBody({ event, o }: { event: TicketEventRow; o: Record<string, unknown> | null }) {
  if (!o) {
    return (
      <p className="mt-1 text-xs text-ink-muted">{ticketEventKindLabel(event.kind)} event (no structured payload)</p>
    );
  }

  switch (event.kind) {
    case "EVALUATED":
      return <EvaluatedBody o={o} />;
    case "EXECUTED":
      return <ExecutedBody event={event} o={o} />;
    case "DECOMPOSED":
      return <DecomposedBody o={o} />;
    case "REVIEWED":
      return <ReviewedBody o={o} />;
    case "OUTBOUND_PING":
      return <OutboundPingBody o={o} />;
    case "DEPENDENCY_HINT":
      return <DependencyHintBody o={o} />;
    default:
      if (strField(o, "display_message") || strField(o, "technical_message")) {
        return <DualMessageSection o={o} />;
      }
      if (strField(o, "message")) {
        return <MarkdownBlock text={o.message as string} />;
      }
      return (
        <p className="mt-1 text-xs text-ink-muted">{ticketEventKindLabel(event.kind)} event</p>
      );
  }
}

export function TicketEventBody({ event }: { event: TicketEventRow }) {
  const o = payloadRecord(event.payload);

  return (
    <div className="mt-1">
      <FriendlyBody event={event} o={o} />
      <PayloadJsonDetails payload={event.payload ?? o} />
    </div>
  );
}
