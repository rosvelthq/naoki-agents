import { useCallback, useEffect, useRef, useState } from "react";

import { GuidedSection } from "@/components/workbench/GuidedSection";
import { WbInput, WbSelect, WbTextarea } from "@/components/workbench/FormField";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { WbButton } from "@/components/workbench/WbButton";
import type { Chunk, TicketMessage, TicketThread } from "@/app/types";
import { apiErrorMessage, apiFetch } from "@/lib/api";
import {
  BROADCAST_KIND_MESSAGE_UPSERT,
  type MessageUpsertBroadcastData,
} from "@/lib/broadcastEvents";
import { markdownToSafeHtml } from "@/lib/markdownSafe";
import { useTicketBroadcastChannel } from "@/lib/useTicketBroadcastChannel";

/** Mirrors `source/service/core/domain/ticket/thread.go` — send these exact strings to the API. */
export const TICKET_THREAD_TYPES = [
  "DISCUSSION",
  "WORKLOG",
  "REVIEW",
  "SYSTEM",
  "CHAT",
] as const;

const THREADS_LIMIT = 50;
const MESSAGES_LIMIT = 200;

type Props = {
  ticketId: string;
  useProxy: boolean;
  apiBaseUrl: string;
  bearerToken: string;
  organizationId: string;
};

function isTicketThread(x: unknown): x is TicketThread {
  if (!x || typeof x !== "object") {
    return false;
  }
  const o = x as Record<string, unknown>;
  return typeof o.id === "string" && typeof o.type === "string";
}

function isThreadChunk(json: unknown): json is Chunk<TicketThread> {
  if (!json || typeof json !== "object") {
    return false;
  }
  const o = json as Record<string, unknown>;
  if (!Array.isArray(o.items)) {
    return false;
  }
  return o.items.every(isTicketThread);
}

function isTicketMessage(x: unknown): x is TicketMessage {
  if (!x || typeof x !== "object") {
    return false;
  }
  const o = x as Record<string, unknown>;
  if (
    typeof o.id !== "string" ||
    typeof o.author !== "string" ||
    typeof o.message !== "string" ||
    typeof o.createdAt !== "string"
  ) {
    return false;
  }
  if (o.parentMessageId !== undefined && typeof o.parentMessageId !== "string") {
    return false;
  }
  if (o.agentId !== undefined && typeof o.agentId !== "string") {
    return false;
  }
  return true;
}

function isMessageChunk(json: unknown): json is Chunk<TicketMessage> {
  if (!json || typeof json !== "object") {
    return false;
  }
  const o = json as Record<string, unknown>;
  if (!Array.isArray(o.items)) {
    return false;
  }
  return o.items.every(isTicketMessage);
}

function isIdResponse(json: unknown): json is { id: string } {
  if (!json || typeof json !== "object") {
    return false;
  }
  const id = (json as Record<string, unknown>).id;
  return typeof id === "string" && id.trim() !== "";
}

function formatWhen(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) {
    return iso;
  }
  return d.toLocaleString(undefined, {
    dateStyle: "medium",
    timeStyle: "short",
  });
}

async function copyText(label: string, text: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    window.prompt(`Copy ${label}`, text);
  }
}

/** Top-level first (API order), each with its one-level replies nested. */
function groupMessages(messages: TicketMessage[]): {
  top: TicketMessage;
  replies: TicketMessage[];
}[] {
  const byParent = new Map<string, TicketMessage[]>();
  for (const m of messages) {
    const parentId = m.parentMessageId?.trim();
    if (!parentId) {
      continue;
    }
    const list = byParent.get(parentId) ?? [];
    list.push(m);
    byParent.set(parentId, list);
  }
  const tops = messages.filter((m) => !m.parentMessageId?.trim());
  const topIds = new Set(tops.map((m) => m.id));
  const orphanReplies = messages.filter((m) => {
    const parentId = m.parentMessageId?.trim();
    return Boolean(parentId) && !topIds.has(parentId!);
  });
  return [
    ...tops.map((top) => ({ top, replies: byParent.get(top.id) ?? [] })),
    ...orphanReplies.map((top) => ({ top, replies: [] as TicketMessage[] })),
  ];
}

function MessageRow({
  message,
  depth,
  canReply,
  onReply,
}: {
  message: TicketMessage;
  depth: number;
  canReply: boolean;
  onReply?: () => void;
}) {
  return (
    <div>
      <div className="flex flex-wrap items-baseline justify-between gap-x-2 gap-y-1">
        <span className="text-sm font-medium text-ink-secondary">
          {message.author}
          {message.agentId ? (
            <span className="ml-2 font-mono text-[10px] font-normal text-ink-subtle">
              agent={message.agentId}
            </span>
          ) : null}
          {depth > 0 || message.parentMessageId ? (
            <span className="ml-2 text-[10px] font-normal uppercase tracking-wide text-ink-muted">
              reply
            </span>
          ) : null}
        </span>
        <time className="text-xs text-ink-muted" dateTime={message.createdAt}>
          {formatWhen(message.createdAt)}
        </time>
      </div>
      <div
        className="ticket-md-preview mt-1 break-words text-sm"
        dangerouslySetInnerHTML={{
          __html: markdownToSafeHtml(message.message),
        }}
      />
      <div className="mt-1 flex flex-wrap gap-2">
        <button
          type="button"
          className="text-[10px] font-medium text-primary hover:underline"
          onClick={() => void copyText("message id", message.id)}
        >
          Copy message id
        </button>
        {canReply && onReply ? (
          <button
            type="button"
            className="text-[10px] font-medium text-primary hover:underline"
            onClick={onReply}
          >
            Reply
          </button>
        ) : null}
      </div>
    </div>
  );
}

export function TicketDiscussionSection({
  ticketId,
  useProxy,
  apiBaseUrl,
  bearerToken,
  organizationId,
}: Props) {
  const [threads, setThreads] = useState<TicketThread[]>([]);
  const [selectedThreadId, setSelectedThreadId] = useState<string | null>(null);
  const [messages, setMessages] = useState<TicketMessage[]>([]);
  const [composer, setComposer] = useState("");
  const [replyToId, setReplyToId] = useState<string | null>(null);
  const [threadsError, setThreadsError] = useState<string | null>(null);
  const [messagesError, setMessagesError] = useState<string | null>(null);
  const [actionMsg, setActionMsg] = useState<string | null>(null);
  const [threadsLoading, setThreadsLoading] = useState(true);
  const [messagesLoading, setMessagesLoading] = useState(false);
  const [postBusy, setPostBusy] = useState(false);
  const [createThreadBusy, setCreateThreadBusy] = useState(false);

  const [newThreadPreset, setNewThreadPreset] = useState<string>(TICKET_THREAD_TYPES[0]);
  const [newThreadCustomType, setNewThreadCustomType] = useState("");
  const useCustomThreadType = newThreadPreset === "__CUSTOM__";

  const authed = bearerToken.trim() !== "" && organizationId.trim() !== "";
  const selectedThreadIdRef = useRef(selectedThreadId);
  selectedThreadIdRef.current = selectedThreadId;

  const loadThreads = useCallback(
    async (opts?: { silent?: boolean }): Promise<TicketThread[] | null> => {
      const silent = opts?.silent ?? false;
      if (!authed || !ticketId.trim()) {
        setThreads([]);
        setThreadsLoading(false);
        return null;
      }
      if (!silent) {
        setThreadsLoading(true);
      }
      setThreadsError(null);
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path: `/v1/tickets/${encodeURIComponent(ticketId)}/threads?limit=${THREADS_LIMIT}`,
        bearerToken,
        organizationId,
        withOrgHeader: true,
      });
      if (!silent) {
        setThreadsLoading(false);
      }
      if (!res.ok) {
        setThreadsError(apiErrorMessage(res));
        setThreads([]);
        return null;
      }
      if (!isThreadChunk(res.json)) {
        setThreadsError("Unexpected threads response.");
        setThreads([]);
        return null;
      }
      const items = res.json.items;
      setThreads(items);
      return items;
    },
    [apiBaseUrl, authed, bearerToken, organizationId, ticketId, useProxy],
  );

  const loadMessagesForThread = useCallback(
    async (threadId: string | null) => {
      if (!authed || !threadId?.trim()) {
        setMessages([]);
        return;
      }
      setMessagesLoading(true);
      setMessagesError(null);
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path: `/v1/threads/${encodeURIComponent(threadId)}/messages?limit=${MESSAGES_LIMIT}`,
        bearerToken,
        organizationId,
        withOrgHeader: true,
      });
      setMessagesLoading(false);
      if (!res.ok) {
        setMessagesError(apiErrorMessage(res));
        setMessages([]);
        return;
      }
      if (!isMessageChunk(res.json)) {
        setMessagesError("Unexpected messages response.");
        setMessages([]);
        return;
      }
      setMessages(res.json.items);
    },
    [apiBaseUrl, authed, bearerToken, organizationId, useProxy],
  );

  useEffect(() => {
    void loadThreads();
  }, [loadThreads]);

  useTicketBroadcastChannel({
    ticketId,
    accessToken: bearerToken,
    enabled: authed && Boolean(ticketId.trim()),
    onBroadcast: (kind, data) => {
      if (kind !== BROADCAST_KIND_MESSAGE_UPSERT) {
        return;
      }
      const msg = data as MessageUpsertBroadcastData;
      const threadId = selectedThreadIdRef.current;
      if (threadId && msg.thread_id === threadId) {
        void loadMessagesForThread(threadId);
      }
      void loadThreads({ silent: true });
    },
  });

  useEffect(() => {
    if (threads.length === 0) {
      setSelectedThreadId(null);
      return;
    }
    setSelectedThreadId((prev) => {
      if (prev && threads.some((t) => t.id === prev)) {
        return prev;
      }
      return threads[0].id;
    });
  }, [threads]);

  useEffect(() => {
    void loadMessagesForThread(selectedThreadId);
    setReplyToId(null);
  }, [selectedThreadId, loadMessagesForThread]);

  async function createThread() {
    const type = useCustomThreadType ? newThreadCustomType.trim() : newThreadPreset.trim();
    if (!authed || !type) {
      return;
    }
    setCreateThreadBusy(true);
    setThreadsError(null);
    setActionMsg(null);
    const tRes = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: `/v1/tickets/${encodeURIComponent(ticketId)}/threads`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body: { type },
    });
    setCreateThreadBusy(false);
    if (!tRes.ok) {
      setThreadsError(apiErrorMessage(tRes));
      return;
    }
    if (!isIdResponse(tRes.json)) {
      setThreadsError("Unexpected thread create response.");
      return;
    }
    const newId = tRes.json.id;
    setActionMsg(`Thread created (${type}).`);
    const latest = await loadThreads({ silent: true });
    if (latest?.some((t) => t.id === newId)) {
      setSelectedThreadId(newId);
    }
  }

  async function postMessage() {
    const text = composer.trim();
    const threadId = selectedThreadId;
    if (!authed || !text || !threadId) {
      return;
    }
    const parentMessageId = replyToId?.trim() || undefined;
    setPostBusy(true);
    setMessagesError(null);
    setActionMsg(null);
    const body: { message: string; parentMessageId?: string } = { message: text };
    if (parentMessageId) {
      body.parentMessageId = parentMessageId;
    }
    const mRes = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: `/v1/threads/${encodeURIComponent(threadId)}/messages`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body,
    });
    setPostBusy(false);
    if (!mRes.ok) {
      setMessagesError(apiErrorMessage(mRes));
      return;
    }
    setComposer("");
    setReplyToId(null);
    setActionMsg(parentMessageId ? "Reply posted." : "Message posted.");
    await loadMessagesForThread(threadId);
  }

  if (!authed) {
    return (
      <GuidedSection title="Discussion" divided>
        <p className="text-sm text-ink-muted">Sign in and set organization id to use threads.</p>
      </GuidedSection>
    );
  }

  const encTicket = encodeURIComponent(ticketId);
  const encThread = selectedThreadId ? encodeURIComponent(selectedThreadId) : "{threadId}";
  const replyParent = replyToId ? messages.find((m) => m.id === replyToId) : undefined;
  const grouped = groupMessages(messages);

  return (
    <>
      <GuidedSection
        title="Discussion"
        description="Threads hold messages. Select a thread to read, post, or reply one level deep."
        actions={
          <RefreshButton loading={threadsLoading} onClick={() => void loadThreads()} label="Reload threads" />
        }
        divided
      >
        <details className="wb-details text-sm text-ink-secondary">
          <summary>HTTP API reference</summary>
          <ul className="mt-3 space-y-1 font-mono text-[10px] leading-relaxed text-ink-subtle">
            <li>
              <span className="text-ink-muted">GET</span> /v1/tickets/{encTicket}/threads
            </li>
            <li>
              <span className="text-ink-muted">POST</span> /v1/tickets/{encTicket}/threads
            </li>
            <li>
              <span className="text-ink-muted">GET</span> /v1/threads/{encThread}/messages
            </li>
            <li>
              <span className="text-ink-muted">POST</span> /v1/threads/{encThread}/messages
            </li>
          </ul>
        </details>

        {actionMsg ? (
          <p className="text-sm text-ink-secondary" role="status">
            {actionMsg}
          </p>
        ) : null}
        {threadsLoading ? <p className="text-sm text-ink-muted">Loading threads…</p> : null}
        {threadsError ? (
          <p className="text-sm text-red-800" role="alert">
            {threadsError}
          </p>
        ) : null}

        <div>
          <h3 className="text-sm font-medium text-ink-secondary">Threads</h3>
          {threads.length === 0 && !threadsLoading && !threadsError ? (
            <p className="mt-2 text-sm text-ink-muted">No threads yet.</p>
          ) : null}
          {threads.length > 0 ? (
            <ul className="mt-2 max-h-48 divide-y divide-border/40 overflow-auto">
              {threads.map((t) => {
                const active = t.id === selectedThreadId;
                return (
                  <li key={t.id} className={active ? "bg-mint-50/60" : undefined}>
                    <button
                      type="button"
                      onClick={() => setSelectedThreadId(t.id)}
                      className="flex w-full flex-col items-stretch gap-1 px-1 py-2 text-left"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <span className="font-mono text-xs font-semibold text-ink-secondary">{t.type}</span>
                        <span className="text-[10px] text-ink-muted">{active ? "selected" : "select"}</span>
                      </div>
                      <code className="break-all font-mono text-[11px] text-ink-subtle">{t.id}</code>
                    </button>
                    <div className="flex flex-wrap gap-1 pb-1">
                      <button
                        type="button"
                        className="text-[10px] font-medium text-primary hover:underline"
                        onClick={() => void copyText("thread id", t.id)}
                      >
                        Copy id
                      </button>
                    </div>
                  </li>
                );
              })}
            </ul>
          ) : null}
        </div>

        <div>
          <h3 className="text-sm font-medium text-ink-secondary">Messages</h3>
          {!selectedThreadId ? (
            <p className="mt-2 text-sm text-ink-muted">Select a thread to load messages.</p>
          ) : null}
          {selectedThreadId ? (
            <p className="mt-1 font-mono text-[10px] text-ink-subtle">threadId = {selectedThreadId}</p>
          ) : null}
          {messagesLoading ? <p className="mt-2 text-sm text-ink-muted">Loading messages…</p> : null}
          {messagesError ? (
            <p className="mt-2 text-sm text-red-800" role="alert">
              {messagesError}
            </p>
          ) : null}
          {selectedThreadId && messages.length === 0 && !messagesLoading && !messagesError ? (
            <p className="mt-2 text-sm text-ink-muted">No messages in this thread yet.</p>
          ) : null}
          {messages.length > 0 ? (
            <ul className="mt-3 divide-y divide-border/40">
              {grouped.map(({ top, replies }) => (
                <li key={top.id} className="py-3 first:pt-0">
                  <MessageRow
                    message={top}
                    depth={0}
                    canReply={!top.parentMessageId?.trim()}
                    onReply={() => setReplyToId(top.id)}
                  />
                  {replies.length > 0 ? (
                    <ul className="mt-2 space-y-2 border-l border-border/50 pl-3">
                      {replies.map((r) => (
                        <li key={r.id}>
                          <MessageRow message={r} depth={1} canReply={false} />
                        </li>
                      ))}
                    </ul>
                  ) : null}
                </li>
              ))}
            </ul>
          ) : null}
        </div>

        <div className="border-t border-border/35 pt-6">
          <label htmlFor="ticket-thread-composer" className="text-sm font-medium text-ink-secondary">
            {replyToId ? "Reply" : "New message"}
          </label>
          {replyToId ? (
            <div className="mt-2 flex flex-wrap items-center gap-2 text-xs text-ink-muted">
              <span>
                Replying to{" "}
                <code className="font-mono text-[11px] text-ink-subtle">
                  {replyParent?.id ?? replyToId}
                </code>
                {replyParent ? (
                  <span className="text-ink-subtle"> ({replyParent.author})</span>
                ) : null}
              </span>
              <button
                type="button"
                className="font-medium text-primary hover:underline"
                onClick={() => setReplyToId(null)}
              >
                Cancel reply
              </button>
            </div>
          ) : null}
          <WbTextarea
            id="ticket-thread-composer"
            className="mt-2 min-h-[6rem] resize-y"
            value={composer}
            onChange={(e) => setComposer(e.target.value)}
            placeholder={
              selectedThreadId
                ? replyToId
                  ? "Markdown reply (one level only)…"
                  : "Markdown (stored in JSON field `message`)…"
                : "Select a thread above before posting…"
            }
            spellCheck
            disabled={postBusy || threadsLoading || !selectedThreadId}
          />
          <div className="mt-2 flex justify-end">
            <WbButton
              type="button"
              disabled={postBusy || threadsLoading || !selectedThreadId || !composer.trim()}
              onClick={() => void postMessage()}
              variant="primary"
            >
              {postBusy ? "Posting…" : replyToId ? "Post reply" : "Post message"}
            </WbButton>
          </div>
        </div>
      </GuidedSection>

      <details className="wb-details text-sm text-ink-secondary">
        <summary>New thread</summary>
        <div className="mt-4 flex max-w-xl flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-end">
          <div className="min-w-0 flex-1">
            <label htmlFor="new-thread-type" className="sr-only">
              Thread type
            </label>
            <WbSelect
              id="new-thread-type"
              value={newThreadPreset}
              onChange={(e) => setNewThreadPreset(e.target.value)}
              disabled={createThreadBusy}
            >
              {TICKET_THREAD_TYPES.map((t) => (
                <option key={t} value={t}>
                  {t}
                </option>
              ))}
              <option value="__CUSTOM__">Custom type…</option>
            </WbSelect>
          </div>
          {useCustomThreadType ? (
            <div className="min-w-0 flex-1 sm:min-w-[12rem]">
              <label htmlFor="new-thread-custom" className="sr-only">
                Custom thread type string
              </label>
              <WbInput
                id="new-thread-custom"
                type="text"
                className="font-mono text-sm"
                value={newThreadCustomType}
                onChange={(e) => setNewThreadCustomType(e.target.value)}
                placeholder="e.g. DISCUSSION"
                disabled={createThreadBusy}
                spellCheck={false}
              />
            </div>
          ) : null}
          <WbButton
            type="button"
            disabled={
              createThreadBusy ||
              threadsLoading ||
              (useCustomThreadType && !newThreadCustomType.trim())
            }
            onClick={() => void createThread()}
            variant="primary"
          >
            {createThreadBusy ? "Creating…" : "Create thread"}
          </WbButton>
        </div>
        <p className="mt-2 text-[11px] text-ink-muted">
          Presets match the server domain. Custom sends any string (the API may reject invalid values).
        </p>
      </details>
    </>
  );
}
