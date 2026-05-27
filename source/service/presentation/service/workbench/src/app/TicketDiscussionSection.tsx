import { useCallback, useEffect, useRef, useState } from "react";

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
  return (
    typeof o.id === "string" &&
    typeof o.author === "string" &&
    typeof o.message === "string" &&
    typeof o.createdAt === "string"
  );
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
    setPostBusy(true);
    setMessagesError(null);
    setActionMsg(null);
    const mRes = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: `/v1/threads/${encodeURIComponent(threadId)}/messages`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body: { message: text },
    });
    setPostBusy(false);
    if (!mRes.ok) {
      setMessagesError(apiErrorMessage(mRes));
      return;
    }
    setComposer("");
    setActionMsg("Message posted.");
    await loadMessagesForThread(threadId);
  }

  if (!authed) {
    return (
      <section className="wb-card wb-card-pad">
        <h2 className="text-lg font-semibold tracking-tight text-ink">Discussion</h2>
        <p className="mt-2 text-sm text-ink-muted">Sign in and set organization id to use threads.</p>
      </section>
    );
  }

  const encTicket = encodeURIComponent(ticketId);
  const encThread = selectedThreadId ? encodeURIComponent(selectedThreadId) : "{threadId}";

  return (
    <section className="wb-card wb-card-pad space-y-8">
      <div>
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0">
            <h2 className="text-lg font-semibold tracking-tight text-ink">Discussion</h2>
            <p className="mt-1 max-w-2xl text-sm text-ink-muted">
              Threads hold messages. Create a thread, select it, then read or post messages.
            </p>
            <details className="wb-details wb-callout wb-callout-pad mt-4 space-y-2">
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
          </div>
          <button
            type="button"
            disabled={threadsLoading}
            onClick={() => void loadThreads()}
            className="shrink-0 rounded-lg border border-border bg-panel px-3 py-1.5 text-xs font-medium text-ink-secondary shadow-sm hover:bg-surface-secondary disabled:opacity-50"
          >
            {threadsLoading ? "Refreshing…" : "Reload threads"}
          </button>
        </div>
        {actionMsg ? (
          <p className="mt-3 text-sm text-mint-900" role="status">
            {actionMsg}
          </p>
        ) : null}
        {threadsLoading ? (
          <p className="mt-2 text-sm text-ink-muted">Loading threads…</p>
        ) : null}
        {threadsError ? (
          <p className="mt-2 text-sm text-red-800" role="alert">
            {threadsError}
          </p>
        ) : null}
      </div>

      <div className="grid gap-8 sm:grid-cols-2">
        <div>
          <h3 className="text-sm font-semibold text-ink-secondary">New thread</h3>
          <div className="mt-2 flex flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-end">
            <div className="min-w-0 flex-1">
              <label htmlFor="new-thread-type" className="sr-only">
                Thread type
              </label>
              <select
                id="new-thread-type"
                className="wb-input w-full"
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
              </select>
            </div>
            {useCustomThreadType ? (
              <div className="min-w-0 flex-1 sm:min-w-[12rem]">
                <label htmlFor="new-thread-custom" className="sr-only">
                  Custom thread type string
                </label>
                <input
                  id="new-thread-custom"
                  type="text"
                  className="wb-input w-full font-mono text-sm"
                  value={newThreadCustomType}
                  onChange={(e) => setNewThreadCustomType(e.target.value)}
                  placeholder="e.g. DISCUSSION"
                  disabled={createThreadBusy}
                  spellCheck={false}
                />
              </div>
            ) : null}
            <button
              type="button"
              disabled={
                createThreadBusy ||
                threadsLoading ||
                (useCustomThreadType && !newThreadCustomType.trim())
              }
              onClick={() => void createThread()}
              className="rounded-lg bg-primary px-4 py-2 text-sm font-medium text-white shadow-sm hover:bg-primary-hover disabled:cursor-not-allowed disabled:opacity-50"
            >
              {createThreadBusy ? "Creating…" : "Create thread"}
            </button>
          </div>
          <p className="mt-2 text-[11px] text-ink-muted">
            Presets match the server domain. Custom sends any string (the API may reject invalid values).
          </p>
        </div>

        <div>
          <h3 className="text-sm font-semibold text-ink-secondary">Threads</h3>
          {threads.length === 0 && !threadsLoading && !threadsError ? (
            <p className="mt-2 text-sm text-ink-muted">No threads yet. Create one above.</p>
          ) : null}
          {threads.length > 0 ? (
            <ul className="mt-2 max-h-48 overflow-auto divide-y divide-border/40 rounded-xl border border-border/50 bg-surface-secondary/25 text-sm">
              {threads.map((t) => {
                const active = t.id === selectedThreadId;
                return (
                  <li
                    key={t.id}
                    className={active ? "bg-mint-100/50" : "hover:bg-surface-secondary/40"}
                  >
                    <button
                      type="button"
                      onClick={() => setSelectedThreadId(t.id)}
                      className="flex w-full flex-col items-stretch gap-1 px-3 py-2 text-left"
                    >
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <span className="font-mono text-xs font-semibold text-ink-secondary">{t.type}</span>
                        <span className="text-[10px] text-ink-muted">{active ? "selected" : "select"}</span>
                      </div>
                      <code className="break-all font-mono text-[11px] text-ink-subtle">{t.id}</code>
                    </button>
                    <div className="flex flex-wrap gap-1 px-2 py-1.5">
                      <button
                        type="button"
                        className="rounded-lg border border-border bg-panel px-2.5 py-0.5 text-[10px] font-medium text-ink-secondary shadow-sm hover:bg-surface-secondary"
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
      </div>

      <div>
        <h3 className="text-sm font-semibold text-ink-secondary">Messages</h3>
        {!selectedThreadId ? (
          <p className="mt-2 text-sm text-ink-muted">Select a thread to load messages.</p>
        ) : null}
        {selectedThreadId ? (
          <p className="mt-1 font-mono text-[10px] text-ink-subtle">threadId = {selectedThreadId}</p>
        ) : null}
        {messagesLoading ? (
          <p className="mt-2 text-sm text-ink-muted">Loading messages…</p>
        ) : null}
        {messagesError ? (
          <p className="mt-2 text-sm text-red-800" role="alert">
            {messagesError}
          </p>
        ) : null}

        {selectedThreadId && messages.length === 0 && !messagesLoading && !messagesError ? (
          <p className="mt-2 text-sm text-ink-muted">No messages in this thread yet.</p>
        ) : null}

        {messages.length > 0 ? (
          <ul className="mt-3 divide-y divide-border/40 overflow-hidden rounded-xl border border-border/50 bg-panel/50">
            {messages.map((m) => (
              <li key={m.id} className="px-3 py-3 first:pt-3">
                <div className="flex flex-wrap items-baseline justify-between gap-x-2 gap-y-1">
                  <span className="text-sm font-medium text-ink-secondary">{m.author}</span>
                  <time className="text-xs text-ink-muted" dateTime={m.createdAt}>
                    {formatWhen(m.createdAt)}
                  </time>
                </div>
                <div
                  className="ticket-md-preview mt-1 break-words text-sm"
                  dangerouslySetInnerHTML={{
                    __html: markdownToSafeHtml(m.message),
                  }}
                />
                <button
                  type="button"
                  className="mt-1 text-[10px] font-medium text-primary hover:underline"
                  onClick={() => void copyText("message id", m.id)}
                >
                  Copy message id
                </button>
              </li>
            ))}
          </ul>
        ) : null}
      </div>

      <div className="border-t border-border/40 pt-8">
        <label htmlFor="ticket-thread-composer" className="text-sm font-medium text-ink-secondary">
          New message
        </label>
        <textarea
          id="ticket-thread-composer"
          className="wb-input mt-2 min-h-[6rem] w-full resize-y"
          value={composer}
          onChange={(e) => setComposer(e.target.value)}
          placeholder={
            selectedThreadId
              ? "Markdown (stored in JSON field `message`)…"
              : "Select a thread above before posting…"
          }
          spellCheck
          disabled={postBusy || threadsLoading || !selectedThreadId}
        />
        <div className="mt-2 flex justify-end">
          <button
            type="button"
            disabled={postBusy || threadsLoading || !selectedThreadId || !composer.trim()}
            onClick={() => void postMessage()}
            className="rounded-lg bg-primary px-4 py-2 text-sm font-medium text-white shadow-sm hover:bg-primary-hover disabled:cursor-not-allowed disabled:opacity-50"
          >
            {postBusy ? "Posting…" : "Post message"}
          </button>
        </div>
      </div>
    </section>
  );
}
