import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { ComposerAttachments } from "@/components/workbench/ComposerAttachments";
import { MessageAttachmentGallery } from "@/components/workbench/AttachmentGallery";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { ChatAskPanel } from "@/components/workbench/ChatAskPanel";
import { WbInput, WbSelect, WbTextarea } from "@/components/workbench/FormField";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { WbButton } from "@/components/workbench/WbButton";
import type { Chunk, TicketMessage, TicketThread } from "@/app/types";
import { agentNameById } from "@/lib/agents";
import { apiErrorMessage, apiFetch } from "@/lib/api";
import {
  BROADCAST_KIND_MESSAGE_UPSERT,
  type MessageUpsertBroadcastData,
} from "@/lib/broadcastEvents";
import { markdownToSafeHtml } from "@/lib/markdownSafe";
import type { PendingAttachment } from "@/lib/threadAttachments";
import { useOrgAgents } from "@/lib/useOrgAgents";
import { useTicketBroadcastChannel } from "@/lib/useTicketBroadcastChannel";
import {
  answerThreadAsk,
  emptyThreadStream,
  getThreadMessages,
  getThreadSnapshot,
  interruptThread,
  pendingAskQuestion,
  reduceThreadStream,
  sendThreadMessage,
  viewText,
  type PendingThreadAsk,
  type ThreadStreamState,
  type ThreadV2Message,
} from "@/lib/threadV2";

/** HTTP-creatable ticket thread types (AllowsHTTPCreate). SYSTEM is provisioned with the ticket. */
export const TICKET_THREAD_TYPES = [
  "DISCUSSION",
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


function v2TicketMessages(messages: ThreadV2Message[], authors: Record<string, { email: string }>): TicketMessage[] {
  return messages.map((message) => {
    const calls = Array.isArray(message.view.calls) ? message.view.calls : [];
    const toolCalls = calls.flatMap((raw, position) => {
      if (!raw || typeof raw !== "object") return [];
      const call = raw as Record<string, unknown>;
      if (typeof call.id !== "string" || typeof call.name !== "string") return [];
      const interaction = call.interaction && typeof call.interaction === "object" ? call.interaction as Record<string, unknown> : null;
      return [{ id: call.id, name: call.name, humanPreview: typeof call.preview === "string" ? call.preview : undefined, position, interaction: interaction && typeof interaction.question === "string" ? { kind: interaction.kind === "choice" ? "choice" as const : "confirm" as const, question: interaction.question, options: Array.isArray(interaction.options) ? interaction.options.filter((option): option is string => typeof option === "string") : [], allowCustom: interaction.allowCustom !== false } : undefined }];
    });
    const accountID = message.author.id;
    return {
      id: message.id,
      position: message.position,
      author: message.author.kind === "user" ? (accountID ? authors[accountID]?.email ?? "User" : "User") : message.author.kind === "agent" ? "Agent" : "System",
      message: viewText(message), createdAt: message.publishedAt ?? message.createdAt,
      parentMessageId: message.parentMessageId, agentId: message.author.kind === "agent" ? accountID : undefined,
      kind: message.type === "assistant" ? "assistant" : message.type === "tool_result" ? "tool_result" : "prose",
      toolCallId: message.toolCallId, toolName: typeof message.view.name === "string" ? message.view.name : undefined,
      toolCalls, attachments: message.attachments,
    };
  });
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

function messageSignificance(m: TicketMessage): "TURN" | "LOOP" {
  return m.significance === "LOOP" ? "LOOP" : "TURN";
}

type PendingAsk = {
  kind: "confirm" | "choice";
  question: string;
  options: string[];
  allowCustom: boolean;
  askMessageId: string;
  toolCallId: string;
  /** Subthread root (original mention) — depth≤1 replies hang here. */
  parentMessageId: string;
  agentId?: string;
};


/** Map tool_call_id → human answer for ask_user results in this subthread. */
function askAnswersByCallId(messages: TicketMessage[]): Map<string, string> {
  const out = new Map<string, string>();
  for (const m of messages) {
    if (m.kind === "tool_result" && m.toolName === "naoki_ask_user" && m.toolCallId?.trim()) {
      out.set(m.toolCallId.trim(), m.message);
    }
  }
  return out;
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

type ReplyBlock =
  | { kind: "msg"; message: TicketMessage }
  | { kind: "loops"; messages: TicketMessage[] };

/** Collapse consecutive LOOP replies; keep TURN replies expanded.
 * ask_user tool_results are omitted here — rendered on the assistant ask card. */
function collapseLoopReplies(replies: TicketMessage[]): ReplyBlock[] {
  const out: ReplyBlock[] = [];
  let loopBuf: TicketMessage[] = [];
  const flush = () => {
    if (loopBuf.length > 0) {
      out.push({ kind: "loops", messages: loopBuf });
      loopBuf = [];
    }
  };
  for (const m of replies) {
    if (m.kind === "tool_result" && m.toolName === "naoki_ask_user") {
      continue;
    }
    if (messageSignificance(m) === "LOOP") {
      loopBuf.push(m);
      continue;
    }
    flush();
    out.push({ kind: "msg", message: m });
  }
  flush();
  return out;
}


function MessageRow({
  message,
  depth,
  canReply,
  agentLabel,
  onReply,
  pendingAsk,
  onAnswerAsk,
  askBusy,
  askAnswers,
}: {
  message: TicketMessage;
  depth: number;
  canReply: boolean;
  agentLabel?: string;
  onReply?: () => void;
  pendingAsk?: PendingAsk | null;
  onAnswerAsk?: (text: string) => void;
  askBusy?: boolean;
  askAnswers?: Map<string, string>;
}) {
  const sig = messageSignificance(message);
  const showAsk =
    pendingAsk &&
    pendingAsk.askMessageId === message.id &&
    onAnswerAsk &&
    !askBusy;
  const askCalls = (message.toolCalls ?? []).filter((tc) => tc.interaction);
  const otherCalls = (message.toolCalls ?? []).filter((tc) => !tc.interaction);

  return (
    <div>
      <div className="flex flex-wrap items-baseline justify-between gap-x-2 gap-y-1">
        <span className="text-sm font-medium text-ink-secondary">
          {agentLabel ?? message.author}
          {message.agentId && !agentLabel ? (
            <span className="ml-2 font-mono text-[10px] font-normal text-ink-subtle">
              agent={message.agentId}
            </span>
          ) : null}
          {message.agentId && agentLabel ? (
            <span className="ml-2 font-mono text-[10px] font-normal text-ink-subtle">
              AGENT
            </span>
          ) : null}
          {depth > 0 || message.parentMessageId ? (
            <span className="ml-2 text-[10px] font-normal uppercase tracking-wide text-ink-muted">
              reply
            </span>
          ) : null}
          {sig === "LOOP" ? (
            <span className="ml-2 text-[10px] font-normal uppercase tracking-wide text-ink-muted">
              loop
            </span>
          ) : null}
        </span>
        <time className="text-xs text-ink-muted" dateTime={message.createdAt}>
          {formatWhen(message.createdAt)}
        </time>
      </div>
      {message.message.trim() ? (
        <div
          className="ticket-md-preview mt-1 break-words text-sm"
          dangerouslySetInnerHTML={{
            __html: markdownToSafeHtml(message.message),
          }}
        />
      ) : null}
      {message.attachments?.length ? (
        <MessageAttachmentGallery attachments={message.attachments} />
      ) : null}
      {message.kind === "tool_result" ? (
        <p className="mt-1 text-[10px] text-ink-muted">
          tool {message.toolName || message.toolCallId || "result"}
        </p>
      ) : null}
      {otherCalls.length > 0 ? (
        <ul className="mt-1 flex flex-wrap gap-1">
          {otherCalls.map((tc) => (
            <li
              key={tc.id}
              className="rounded border border-line px-1.5 py-0.5 text-[10px] text-ink-muted"
              title={tc.humanPreview || tc.name}
            >
              {tc.humanPreview || tc.name}
            </li>
          ))}
        </ul>
      ) : null}
      {askCalls.map((tc) => {
        const answered = askAnswers?.get(tc.id);
        return (
          <div
            key={tc.id}
            className="mt-2 rounded border border-line bg-surface-muted/40 px-3 py-2 text-sm"
          >
            <p className="text-[10px] font-medium uppercase tracking-wide text-ink-muted">
              {tc.name}
            </p>
            <p className="mt-1 text-ink-secondary">{tc.interaction?.question}</p>
            {tc.interaction?.kind === "choice" && (tc.interaction.options?.length ?? 0) > 0 ? (
              <ul className="mt-1 list-disc pl-4 text-xs text-ink-muted">
                {tc.interaction!.options!.map((opt) => (
                  <li key={opt}>{opt}</li>
                ))}
              </ul>
            ) : null}
            {answered ? (
              <p className="mt-2 border-t border-line/60 pt-2 text-sm text-ink">
                <span className="text-[10px] font-medium uppercase tracking-wide text-ink-muted">
                  tool result ·{" "}
                </span>
                {answered}
              </p>
            ) : null}
          </div>
        );
      })}
      {showAsk ? (
        <div className="mt-2">
          <ChatAskPanel
            question={pendingAsk}
            disabled={askBusy}
            onAnswer={(text) => onAnswerAsk(text)}
          />
        </div>
      ) : null}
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
  const { agents } = useOrgAgents();
  const agentLabelById = useMemo(() => {
    const map = new Map<string, string>();
    for (const a of agents) {
      map.set(a.id, a.name);
    }
    return map;
  }, [agents]);

  const [threads, setThreads] = useState<TicketThread[]>([]);
  const [selectedThreadId, setSelectedThreadId] = useState<string | null>(null);
  const [messages, setMessages] = useState<TicketMessage[]>([]);
  const [composer, setComposer] = useState("");
  const [pendingAttachments, setPendingAttachments] = useState<PendingAttachment[]>([]);
  const [attachmentError, setAttachmentError] = useState<string | null>(null);
  const [threadsError, setThreadsError] = useState<string | null>(null);
  const [messagesError, setMessagesError] = useState<string | null>(null);
  const [actionMsg, setActionMsg] = useState<string | null>(null);
  const [threadsLoading, setThreadsLoading] = useState(true);
  const [messagesLoading, setMessagesLoading] = useState(false);
  const [postBusy, setPostBusy] = useState(false);
  const [stream, setStream] = useState<ThreadStreamState>(emptyThreadStream);
  const [pendingAskServer, setPendingAskServer] = useState<PendingThreadAsk | null>(null);
  const [messagesHasMore, setMessagesHasMore] = useState(false);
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
      try {
        const [page, snapshot] = await Promise.all([
          getThreadMessages({ useProxy, apiBaseUrl, bearerToken, organizationId, threadId, limit: MESSAGES_LIMIT }),
          getThreadSnapshot({ useProxy, apiBaseUrl, bearerToken, organizationId, threadId }),
        ]);
        setMessages(v2TicketMessages(page.messages, page.authors));
        setMessagesHasMore(page.hasMore);
        setPendingAskServer(snapshot.pendingAsk);
      } catch (cause) {
        setMessagesError(cause instanceof Error ? cause.message : String(cause));
        setMessages([]);
      } finally { setMessagesLoading(false); }
    },
    [apiBaseUrl, authed, bearerToken, organizationId, useProxy],
  );

  const loadOlderMessages = useCallback(async () => {
    if (!selectedThreadId || messages.length === 0) return;
    const position = messages[0].position;
    if (position === undefined) return;
    setMessagesLoading(true);
    try {
      const page = await getThreadMessages({ useProxy, apiBaseUrl, bearerToken, organizationId, threadId: selectedThreadId, before: position, limit: MESSAGES_LIMIT });
      setMessages((current) => {
        const byID = new Map(current.map((message) => [message.id, message]));
        for (const message of v2TicketMessages(page.messages, page.authors)) byID.set(message.id, message);
        return [...byID.values()].sort((a, b) => (a.position ?? 0) - (b.position ?? 0));
      });
      setMessagesHasMore(page.hasMore);
    } catch (cause) { setMessagesError(cause instanceof Error ? cause.message : String(cause)); }
    finally { setMessagesLoading(false); }
  }, [selectedThreadId, messages, useProxy, apiBaseUrl, bearerToken, organizationId]);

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
    setComposer("");
    setPendingAttachments([]);
    setAttachmentError(null);
  }, [selectedThreadId, loadMessagesForThread]);

  const selectedThread = useMemo(
    () => threads.find((t) => t.id === selectedThreadId) ?? null,
    [threads, selectedThreadId],
  );
  /** Aligns with AllowsHumanMessageCreate — DISCUSSION only (SYSTEM is pipeline-written). */
  const humanCanCompose = selectedThread?.type === "DISCUSSION";
  const isSystemThread = selectedThread?.type === "SYSTEM";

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

  async function answerAskUser(text: string) {
    const answer = text.trim();
    const threadId = selectedThreadId;
    const ask = pendingAskServer;
    if (!authed || !answer || !threadId || !ask || !humanCanCompose) {
      return;
    }
    setPostBusy(true);
    setMessagesError(null);
    setActionMsg(null);
    setStream(emptyThreadStream);
    const mRes = await answerThreadAsk({
      useProxy,
      apiBaseUrl,
      bearerToken,
      organizationId,
      threadId,
      messageId: ask.messageId,
      callId: ask.callId,
      answer,
      onFrame: (frame) => setStream((previous) => reduceThreadStream(previous, frame)),
    });
    setPostBusy(false);
    if (!mRes.ok) {
      setMessagesError(mRes.message);
      return;
    }
    setActionMsg("Ask answered — agentic turn resumed.");
    await loadMessagesForThread(threadId);
  }

  async function postMessage(overrideText?: string) {
    const text = (overrideText ?? composer).trim();
    const threadId = selectedThreadId;
    if (!authed || !humanCanCompose || (!text && pendingAttachments.length === 0) || !threadId) {
      return;
    }
    const attachmentIds = pendingAttachments.map((a) => a.objectId);
    setPostBusy(true);
    setMessagesError(null);
    setActionMsg(null);
    setStream(emptyThreadStream);
    const mRes = await sendThreadMessage({
      useProxy,
      apiBaseUrl,
      bearerToken,
      organizationId,
      threadId,
      clientMessageId: crypto.randomUUID(),
      text,
      attachmentIds: attachmentIds.length ? attachmentIds : undefined,
      onFrame: (frame) => setStream((previous) => reduceThreadStream(previous, frame)),
    });
    setPostBusy(false);
    if (!mRes.ok) {
      setMessagesError(mRes.message);
      return;
    }
    setComposer("");
    setPendingAttachments([]);
    setAttachmentError(null);
    setActionMsg("Message sent.");
    await loadMessagesForThread(threadId);
  }

  async function stopTurn() {
    if (!selectedThreadId) return;
    const result = await interruptThread({ useProxy, apiBaseUrl, bearerToken, organizationId, threadId: selectedThreadId });
    if (!result.ok) { setMessagesError(result.message); return; }
    setActionMsg("Interrupt requested.");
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
  const grouped = groupMessages(messages);
  const serverAsk = pendingAskServer ? pendingAskQuestion(pendingAskServer) : null;
  const pendingAsk: PendingAsk | null = serverAsk
    ? {
        ...serverAsk,
        askMessageId: serverAsk.messageId,
        toolCallId: serverAsk.callId,
        parentMessageId: messages.find((message) => message.id === serverAsk.messageId)?.parentMessageId ?? "",
      }
    : null;
  const askAnswers = askAnswersByCallId(messages);

  return (
    <>
      <GuidedSection
        title="Discussion"
        description="Threads hold messages. The /v2 transcript streams agentic turns and keeps loop replies collapsed by default."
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
              <span className="text-ink-muted">GET</span> /v2/threads/{encThread}
            </li>
            <li>
              <span className="text-ink-muted">GET</span> /v2/threads/{encThread}/messages?before=
            </li>
            <li>
              <span className="text-ink-muted">POST</span> /v2/threads/{encThread}/messages
            </li>
            <li>
              <span className="text-ink-muted">POST</span> /v2/threads/{encThread}/messages/{"{messageId}"}/answer · /interrupt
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
              {grouped.map(({ top, replies }) => {
                const blocks = collapseLoopReplies(replies);
                const topAgent =
                  top.agentId != null ? agentLabelById.get(top.agentId) ?? agentNameById(top.agentId, agents) : undefined;
                return (
                  <li key={top.id} className="py-3 first:pt-0">
                    <MessageRow
                      message={top}
                      depth={0}
                      canReply={false}
                      agentLabel={top.agentId ? topAgent : undefined}
                      pendingAsk={humanCanCompose ? pendingAsk : null}
                      onAnswerAsk={
                        humanCanCompose ? (text) => void answerAskUser(text) : undefined
                      }
                      askBusy={postBusy}
                      askAnswers={askAnswers}
                    />
                    {blocks.length > 0 ? (
                      <ul className="mt-2 space-y-2 border-l border-border/50 pl-3">
                        {blocks.map((block, i) => {
                          if (block.kind === "loops") {
                            const n = block.messages.length;
                            return (
                              <li key={`loops-${top.id}-${i}`}>
                                <details className="wb-details text-sm text-ink-secondary">
                                  <summary className="cursor-pointer text-xs text-ink-muted">
                                    {n} loop step{n === 1 ? "" : "s"} (collapsed)
                                  </summary>
                                  <ul className="mt-2 space-y-2">
                                    {block.messages.map((r) => (
                                      <li key={r.id}>
                                        <MessageRow
                                          message={r}
                                          depth={1}
                                          canReply={false}
                                          agentLabel={
                                            r.agentId
                                              ? agentLabelById.get(r.agentId) ??
                                                agentNameById(r.agentId, agents)
                                              : undefined
                                          }
                                          pendingAsk={humanCanCompose ? pendingAsk : null}
                                          onAnswerAsk={
                                            humanCanCompose
                                              ? (text) => void answerAskUser(text)
                                              : undefined
                                          }
                                          askBusy={postBusy}
                                          askAnswers={askAnswers}
                                        />
                                      </li>
                                    ))}
                                  </ul>
                                </details>
                              </li>
                            );
                          }
                          const r = block.message;
                          return (
                            <li key={r.id}>
                              <MessageRow
                                message={r}
                                depth={1}
                                canReply={false}
                                agentLabel={
                                  r.agentId
                                    ? agentLabelById.get(r.agentId) ?? agentNameById(r.agentId, agents)
                                    : undefined
                                }
                                pendingAsk={humanCanCompose ? pendingAsk : null}
                                onAnswerAsk={
                                  humanCanCompose ? (text) => void answerAskUser(text) : undefined
                                }
                                askBusy={postBusy}
                                askAnswers={askAnswers}
                              />
                            </li>
                          );
                        })}
                      </ul>
                    ) : null}
                  </li>
                );
              })}
            </ul>
          ) : null}
          {messagesHasMore ? <WbButton type="button" disabled={messagesLoading} onClick={() => void loadOlderMessages()}>Load earlier messages</WbButton> : null}
          {stream.messages.length > 0 ? <div className="mt-3 space-y-2 border-t border-border/40 pt-3">{stream.messages.map((message) => <p key={message.id} className="whitespace-pre-wrap text-sm text-ink-secondary">{message.text || message.toolCalls.map((call) => call.name).join(", ")}</p>)}</div> : null}
          {stream.turnEnds.map((turn, index) => <p key={`${turn.turnId}-${index}`} className="mt-2 text-sm text-ink-muted" role="status">Turn {turn.status}{turn.stopReason ? ` · ${turn.stopReason}` : ""}</p>)}
        </div>

        <div className="border-t border-border/35 pt-6">
          {isSystemThread ? (
            <p className="text-sm text-ink-muted" role="status">
              SYSTEM is read-only for humans — pipeline job transcript (parent summary + loop
              replies). Use DISCUSSION to post or reply.
            </p>
          ) : null}
          {!isSystemThread && selectedThread && !humanCanCompose ? (
            <p className="text-sm text-ink-muted" role="status">
              Human compose is DISCUSSION-only. CHAT uses Sessions; ASSISTANT uses Chat.
            </p>
          ) : null}
          {humanCanCompose ? (
            <>
          <label htmlFor="ticket-thread-composer" className="text-sm font-medium text-ink-secondary">
            New message
          </label>
          {selectedThreadId ? (
            <ComposerAttachments
              session={{ useProxy, apiBaseUrl, bearerToken, organizationId, withOrgHeader: true }}
              threadId={selectedThreadId}
              attachments={pendingAttachments}
              onChange={setPendingAttachments}
              onError={setAttachmentError}
              disabled={postBusy || !selectedThreadId}
            />
          ) : null}
          <WbTextarea
            id="ticket-thread-composer"
            className="mt-2 min-h-[6rem] resize-y"
            value={composer}
            onChange={(e) => setComposer(e.target.value)}
            placeholder={selectedThreadId ? "Message the agent…" : "Select a thread above before posting…"}
            spellCheck
            disabled={postBusy || threadsLoading || !selectedThreadId}
          />
          <div className="mt-2 flex flex-wrap items-center justify-between gap-2">
            <p className="text-[11px] text-ink-muted">
              Will POST /v2/threads/{"{threadId}"}/messages as an SSE turn.
            </p>
            <WbButton
              type="button"
              disabled={
                postBusy ||
                threadsLoading ||
                !selectedThreadId ||
                (composer.trim() === "" && pendingAttachments.length === 0)
              }
              onClick={() => void postMessage()}
              variant="primary"
            >
              {postBusy ? "Starting turn…" : "Send message"}
            </WbButton>
            {postBusy ? <WbButton type="button" onClick={() => void stopTurn()}>Stop</WbButton> : null}
          </div>
          {attachmentError ? (
            <p className="mt-2 text-sm text-red-800" role="alert">
              {attachmentError}
            </p>
          ) : null}
            </>
          ) : null}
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
          Presets are HTTP-creatable types (DISCUSSION, CHAT). SYSTEM is provisioned with the
          ticket. Custom sends any string (the API may reject invalid values).
        </p>
      </details>
    </>
  );
}
