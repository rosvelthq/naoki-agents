import { useState } from "react";

import { MessageAttachmentGallery } from "@/components/workbench/AttachmentGallery";
import { markdownToSafeHtml } from "@/lib/markdownSafe";
import { chatToolKind, chatToolLabel } from "@/lib/chatTools";
import { toolPreview, type SessionThreadItem } from "@/lib/sessionContent";
import type { LiveToolCall } from "@/lib/threadV2";
import type { MessageAttachmentView } from "@/lib/threadAttachments";

function formatWhen(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) {
    return iso;
  }
  return d.toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" });
}

export function SessionProseBubble({
  role,
  text,
  displayAt,
  streaming,
  attachments,
  inboundMeta,
  highlight,
  inboundActions,
  author,
}: {
  role: "user" | "assistant" | "system" | "assistant-stream";
  text: string;
  /** When the agent reads / publishes the row (not enqueue time). */
  displayAt?: string;
  streaming?: boolean;
  attachments?: MessageAttachmentView[];
  inboundMeta?: { delivery: string; state: "queued" | "armed" };
  highlight?: boolean;
  inboundActions?: { onEdit: () => void; onRetract: () => void; disabled?: boolean };
  author?: string;
}) {
  const isUser = role === "user";
  const rowClass = isUser ? "wb-chat-row wb-chat-row-user" : "wb-chat-row wb-chat-row-agent";
  const bubbleClass = [
    isUser ? "wb-chat-bubble wb-chat-bubble-user" : "wb-chat-bubble wb-chat-bubble-assistant",
    inboundMeta ? "wb-chat-bubble-inbound" : "",
    highlight ? "wb-chat-bubble-accepted" : "",
  ]
    .filter(Boolean)
    .join(" ");
  const label = author || (role === "user" ? "You" : role === "system" ? "System" : "Naoki");

  return (
    <div className={rowClass}>
      <div className={bubbleClass}>
        <div className="wb-chat-bubble-meta">
          <span className="wb-chat-bubble-author">{label}</span>
          {inboundMeta ? (
            <span className={`wb-inbound-badge wb-inbound-badge-${inboundMeta.state}`}>
              {inboundMeta.state === "armed" ? "armed · next iteration" : "queued · after turn"}
            </span>
          ) : null}
          {streaming ? <span className="wb-chat-streaming-dot" aria-hidden /> : null}
          {displayAt && !inboundMeta ? (
            <time className="wb-chat-bubble-time" dateTime={displayAt}>
              {formatWhen(displayAt)}
            </time>
          ) : null}
        </div>
        {text ? (
          <div
            className="ticket-md-preview wb-chat-md"
            dangerouslySetInnerHTML={{ __html: markdownToSafeHtml(text) }}
          />
        ) : streaming ? (
          <p className="wb-chat-thinking">Thinking…</p>
        ) : null}
        {attachments?.length ? <MessageAttachmentGallery attachments={attachments} /> : null}
        {inboundActions ? (
          <div className="wb-inbound-actions">
            <button type="button" disabled={inboundActions.disabled} onClick={inboundActions.onEdit}>
              Edit
            </button>
            <button type="button" disabled={inboundActions.disabled} onClick={inboundActions.onRetract}>
              Retract
            </button>
          </div>
        ) : null}
      </div>
    </div>
  );
}

function ToolChip({
  name,
  status,
  detail,
}: {
  name: string;
  status?: string;
  detail?: string;
}) {
  const [open, setOpen] = useState(false);
  const kind = chatToolKind(name);
  const hasDetail = Boolean(detail && detail.trim());

  return (
    <li className="wb-session-tool">
      <button
        type="button"
        className="wb-session-tool-trigger"
        onClick={() => hasDetail && setOpen((v) => !v)}
        disabled={!hasDetail}
        aria-expanded={hasDetail ? open : undefined}
      >
        <span className={`wb-chat-tool-kind wb-chat-tool-kind-${kind}`}>{kind}</span>
        <span className="wb-chat-tool-name">{chatToolLabel(name)}</span>
        {status ? <span className="wb-chat-tool-status">{status}</span> : null}
        {hasDetail ? <span className="wb-session-tool-chevron">{open ? "▾" : "▸"}</span> : null}
      </button>
      {open && detail ? <pre className="wb-session-tool-detail">{detail}</pre> : null}
    </li>
  );
}

function toolGroupStillRunning(
  toolCalls: Array<{ status?: string }>,
): boolean {
  return toolCalls.some((tc) => !tc.status || tc.status === "running");
}

export function SessionToolGroup({
  text,
  toolCalls,
  createdAt,
  live,
}: {
  text?: string;
  toolCalls: Array<{ id: string; name: string; arguments?: string; status?: string; preview?: string }>;
  createdAt?: string;
  /** When true, may show Working — only while a tool is still running. */
  live?: boolean;
}) {
  const working = Boolean(live) && toolGroupStillRunning(toolCalls);
  return (
    <div className="wb-chat-row wb-chat-row-agent">
      <div className="wb-session-tool-group">
        <div className="wb-chat-bubble-meta">
          <span className="wb-chat-bubble-author">{working ? "Working" : "Tools"}</span>
          {working ? <span className="wb-chat-streaming-dot" aria-hidden /> : null}
          {createdAt ? (
            <time className="wb-chat-bubble-time" dateTime={createdAt}>
              {formatWhen(createdAt)}
            </time>
          ) : null}
        </div>
        {text ? (
          <div
            className="ticket-md-preview wb-chat-md mb-2"
            dangerouslySetInnerHTML={{ __html: markdownToSafeHtml(text) }}
          />
        ) : null}
        <ul className="wb-session-tool-list">
          {toolCalls.map((tc) => (
            <ToolChip
              key={tc.id}
              name={tc.name}
              status={tc.status}
              detail={tc.preview || tc.arguments}
            />
          ))}
        </ul>
      </div>
    </div>
  );
}

export function SessionToolResultRow({ item }: { item: Extract<SessionThreadItem, { type: "tool_result" }> }) {
  const preview = item.error ? `Error: ${item.error}` : toolPreview(item.content);
  return (
    <div className="wb-chat-row wb-chat-row-agent">
      <ul className="wb-session-tool-list wb-session-tool-list-solo">
        <ToolChip
          name={item.toolName || "tool"}
          status={item.error ? "error" : "ok"}
          detail={item.error || item.content}
        />
      </ul>
      {!item.error && preview ? (
        <p className="wb-session-tool-hint">{preview}</p>
      ) : null}
    </div>
  );
}

export function SessionLiveTools({
  toolCalls,
  live = true,
  createdAt,
}: {
  toolCalls: LiveToolCall[];
  /** False for sealed/past stream segments — never label them Working. */
  live?: boolean;
  createdAt?: string;
}) {
  if (toolCalls.length === 0) {
    return null;
  }
  return (
    <SessionToolGroup
      live={live}
      createdAt={createdAt}
      toolCalls={toolCalls.map((tc) => ({
        id: tc.id,
        name: tc.name,
        status: tc.status,
        preview: tc.preview,
      }))}
    />
  );
}
