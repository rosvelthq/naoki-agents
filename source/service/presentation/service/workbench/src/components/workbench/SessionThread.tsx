import { useState } from "react";

import { MessageAttachmentGallery } from "@/components/workbench/AttachmentGallery";
import { markdownToSafeHtml } from "@/lib/markdownSafe";
import { chatToolKind, chatToolLabel } from "@/lib/chatTools";
import { toolPreview, type SessionThreadItem } from "@/lib/sessionContent";
import type { StreamToolCall } from "@/lib/chatStreamState";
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
  createdAt,
  streaming,
  attachments,
}: {
  role: "user" | "assistant" | "system" | "assistant-stream";
  text: string;
  createdAt?: string;
  streaming?: boolean;
  attachments?: MessageAttachmentView[];
}) {
  const isUser = role === "user";
  const rowClass = isUser ? "wb-chat-row wb-chat-row-user" : "wb-chat-row wb-chat-row-agent";
  const bubbleClass = isUser ? "wb-chat-bubble wb-chat-bubble-user" : "wb-chat-bubble wb-chat-bubble-assistant";
  const label = role === "user" ? "You" : role === "system" ? "System" : "Naoki";

  return (
    <div className={rowClass}>
      <div className={bubbleClass}>
        <div className="wb-chat-bubble-meta">
          <span className="wb-chat-bubble-author">{label}</span>
          {streaming ? <span className="wb-chat-streaming-dot" aria-hidden /> : null}
          {createdAt ? (
            <time className="wb-chat-bubble-time" dateTime={createdAt}>
              {formatWhen(createdAt)}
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

export function SessionToolGroup({
  text,
  toolCalls,
  createdAt,
  live,
}: {
  text?: string;
  toolCalls: Array<{ id: string; name: string; arguments?: string; status?: string; preview?: string }>;
  createdAt?: string;
  live?: boolean;
}) {
  return (
    <div className="wb-chat-row wb-chat-row-agent">
      <div className="wb-session-tool-group">
        <div className="wb-chat-bubble-meta">
          <span className="wb-chat-bubble-author">{live ? "Working" : "Tools"}</span>
          {live ? <span className="wb-chat-streaming-dot" aria-hidden /> : null}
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

export function SessionLiveTools({ toolCalls }: { toolCalls: StreamToolCall[] }) {
  if (toolCalls.length === 0) {
    return null;
  }
  return (
    <SessionToolGroup
      live
      toolCalls={toolCalls.map((tc) => ({
        id: tc.callId,
        name: tc.name,
        status: tc.status,
        preview: tc.preview,
      }))}
    />
  );
}
