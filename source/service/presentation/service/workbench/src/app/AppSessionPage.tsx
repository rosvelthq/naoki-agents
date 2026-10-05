import { useCallback, useEffect, useRef, useState } from "react";
import { Link, useParams } from "react-router-dom";

import { Callout } from "@/components/workbench/Callout";
import { ComposerAttachments } from "@/components/workbench/ComposerAttachments";
import { ChatAskPanel } from "@/components/workbench/ChatAskPanel";
import { GuidedBreadcrumb } from "@/components/workbench/GuidedBreadcrumb";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { SessionGate } from "@/components/workbench/SessionGate";
import {
  SessionLiveTools,
  SessionProseBubble,
  SessionToolGroup,
  SessionToolResultRow,
} from "@/components/workbench/SessionThread";
import { WbButton } from "@/components/workbench/WbButton";
import { WbTextarea } from "@/components/workbench/FormField";
import { apiErrorMessage, apiFetch } from "@/lib/api";
import {
  BROADCAST_KIND_ENVIRONMENT_CHANGED,
  BROADCAST_KIND_MESSAGE_UPSERT,
  type MessageUpsertBroadcastData,
} from "@/lib/broadcastEvents";
import {
  openEnvironment,
  parseEnvironmentEndpoints,
  pickEntryEndpoint,
} from "@/lib/environmentSession";
import { type SessionThreadItem } from "@/lib/sessionContent";
import {
  deleteSessionInbound,
  enqueueSessionInbound,
  listSessionInbound,
  pressureSessionInbound,
  updateSessionInbound,
  type SessionInboundItem,
} from "@/lib/sessionInbound";
import { isSupabaseRealtimeConfigured } from "@/lib/supabaseWorkbench";
import type { PendingAttachment } from "@/lib/threadAttachments";
import {
  inboundStateLabel,
  patchMessagePublishedAt,
  sortByPublishedAt,
  splitItemsForLiveTurn,
} from "@/lib/sessionThreadModel";
import {
  formatSessionTurnActivity,
  type SessionTurnActivityPhase,
} from "@/lib/sessionTurnActivity";
import { useTicketBroadcastChannel } from "@/lib/useTicketBroadcastChannel";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";
import {
  answerThreadAsk,
  emptyThreadStream,
  getThreadMessages,
  getThreadSnapshot,
  interruptThread,
  pendingAskQuestion,
  reduceThreadStream,
  sendThreadMessage,
  type ThreadSseFrame,
  type ThreadStreamState,
  type ThreadV2Message,
  viewText,
  viewToolCalls,
} from "@/lib/threadV2";

function turnFinishedLabel(stopReason: string, message?: string): string {
  const detail = message?.trim();
  switch (stopReason) {
    case "DONE":
      return "Turn finished — Naoki is idle. Send another message when ready.";
    case "AWAITING_USER":
      return "Naoki is waiting for your answer.";
    case "PROVIDER_ERROR":
      return detail
        ? `Turn ended — LLM provider error: ${detail}`
        : "Turn ended — LLM provider error (no detail from provider).";
    case "TOOL_ERROR":
      return detail ? `Turn ended — tool error: ${detail}` : "Turn ended — tool error stopped the loop.";
    case "STALLED":
      return "Turn ended — agent stalled.";
    case "BUDGET_ITERATIONS":
    case "BUDGET_WALL_CLOCK":
    case "BUDGET_TOKENS":
      return detail ? `Turn ended — budget: ${detail}` : "Turn ended — session budget reached.";
    case "CANCELLED":
      return "Turn cancelled.";
    case "PERSISTENCE_ERROR":
      return detail ? `Turn ended — persistence error: ${detail}` : "Turn ended — persistence error.";
    default:
      if (detail) {
        return `Turn finished (${stopReason}): ${detail}`;
      }
      return stopReason
        ? `Turn finished (${stopReason}).`
        : "Turn finished — Naoki is idle.";
  }
}

type PreviewTarget = {
  environmentId: string;
  slug: string;
  origin: string;
};

function parsePreviewFromEnvsJSON(json: unknown): PreviewTarget | null {
  if (!json || typeof json !== "object") {
    return null;
  }
  const body = json as Record<string, unknown>;
  const rawItems = Array.isArray(body.items) ? body.items : [];
  for (const raw of rawItems) {
    if (!raw || typeof raw !== "object") continue;
    const o = raw as Record<string, unknown>;
    if (o.status !== "RUNNING" || typeof o.id !== "string") continue;
    const endpoints = parseEnvironmentEndpoints(o.endpoints);
    const entry = pickEntryEndpoint(endpoints);
    if (!entry?.url) continue;
    return {
      environmentId: o.id,
      slug: entry.containerName,
      origin: entry.url,
    };
  }
  return null;
}

function parseMessageItems(messages: ThreadV2Message[], authors: Record<string, { email: string }>): SessionThreadItem[] {
  const items: SessionThreadItem[] = [];
  for (const message of messages) {
    const createdAt = message.createdAt;
    const publishedAt = message.publishedAt;
    if (message.type === "tool_result") { items.push({ type: "tool_result", id: message.id, toolCallId: message.toolCallId ?? message.id, toolName: typeof message.view.name === "string" ? message.view.name : "tool", content: viewText(message), error: message.status === "error" ? viewText(message) : undefined, createdAt, publishedAt }); continue; }
    if (message.type === "assistant") {
      const text = viewText(message); const calls = viewToolCalls(message);
      if (text || calls.length === 0) items.push({ type: "prose", id: message.id, role: "assistant", text, createdAt, publishedAt, author: message.author.kind === "agent" ? "Agent" : "System" });
      if (calls.length) items.push({ type: "assistant_tools", id: `${message.id}-tools`, text: "", toolCalls: calls.map((call) => ({ id: call.id, name: call.name, status: call.status, preview: call.preview })), createdAt, publishedAt });
      continue;
    }
    if (message.type !== "event") items.push({ type: "prose", id: message.id, role: message.author.kind === "user" ? "user" : "system", text: viewText(message), createdAt, publishedAt, attachments: message.attachments, author: message.author.kind === "user" && message.author.id ? authors[message.author.id]?.email : undefined });
  }
  return items;
}

export function AppSessionPage() {
  const { projectId = "", trackerId = "", ticketId = "" } = useParams();
  const { useProxy, apiBaseUrl, bearerToken, organizationId, signedIn, orgReady } = useWorkbenchSession();
  const [name, setName] = useState("Session");
  const [status, setStatus] = useState("");
  const [items, setItems] = useState<SessionThreadItem[]>([]);
  const [messagesHasMore, setMessagesHasMore] = useState(false);
  const [oldestPosition, setOldestPosition] = useState<number | null>(null);
  /**
   * Message ids present when this tab started the SSE turn. While set, hide mid-turn
   * assistant/tool rows from realtime (stream paints them). USER rows claimed mid-turn
   * paint after sealed/live stream so they never jump above content already on screen.
   */
  const [turnBaselineIds, setTurnBaselineIds] = useState<Set<string> | null>(null);
  /** Prior stream segments sealed when inbound is claimed mid-SSE (after_turn / pressure). */
  const [draft, setDraft] = useState("");
  const [busy, setBusy] = useState(false);
  const [stream, setStream] = useState<ThreadStreamState>(emptyThreadStream);
  const [activity, setActivity] = useState<string | null>(null);
  const activityPhaseRef = useRef<SessionTurnActivityPhase | null>(null);
  const activityToolRef = useRef("");
  const turnStartedAtRef = useRef<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [pendingUser, setPendingUser] = useState<string | null>(null);
  const [pendingUserAt, setPendingUserAt] = useState<string | null>(null);
  const [pendingUserAttachments, setPendingUserAttachments] = useState<PendingAttachment[]>([]);
  const [turnNote, setTurnNote] = useState<string | null>(null);
  const [pendingQuestion, setPendingQuestion] = useState<ReturnType<typeof pendingAskQuestion>>(null);
  const [chatThreadId, setChatThreadId] = useState("");
  const [pendingAttachments, setPendingAttachments] = useState<PendingAttachment[]>([]);
  const [attachmentError, setAttachmentError] = useState<string | null>(null);
  const [inboundPending, setInboundPending] = useState<SessionInboundItem[]>([]);
  const [editingInboundId, setEditingInboundId] = useState<string | null>(null);
  const [editingInboundDraft, setEditingInboundDraft] = useState("");
  const [inboundBusy, setInboundBusy] = useState(false);
  /** Brief highlight when queued inbound is claimed (realtime or SSE). */
  const [highlightMessageIds, setHighlightMessageIds] = useState<Set<string>>(() => new Set());
  const pendingInboundMessageIdsRef = useRef<Set<string>>(new Set());
  const thinkingAfterAcceptRef = useRef(false);
  /** After text_delta, ignore thinking keepalives so the chip does not flap mid-stream. */
  const activityPausedForStreamRef = useRef(false);
  const [preview, setPreview] = useState<PreviewTarget | null>(null);
  const threadScrollRef = useRef<HTMLDivElement | null>(null);
  const threadEndRef = useRef<HTMLDivElement | null>(null);
  const busyRef = useRef(false);
  const serverBusyRef = useRef(false);
  /** True only while this tab owns the live SSE turn (freeze baseline). Lease-watch after refresh is busy without this. */
  const localTurnRef = useRef(false);
  const [leaseWatching, setLeaseWatching] = useState(false);

  const canLoad = signedIn && orgReady && Boolean(ticketId);

  const paintTurnActivity = useCallback(() => {
    const phase = activityPhaseRef.current;
    if (!phase || turnStartedAtRef.current == null) {
      return;
    }
    const elapsedSec = Math.floor((Date.now() - turnStartedAtRef.current) / 1000);
    setActivity(formatSessionTurnActivity(phase, elapsedSec, activityToolRef.current));
  }, []);

  /** Start or update phase. Clock anchors once per turn unless resetClock is true. */
  const beginTurnActivity = useCallback(
    (phase: SessionTurnActivityPhase, toolName = "", resetClock = false) => {
      activityPausedForStreamRef.current = false;
      activityPhaseRef.current = phase;
      activityToolRef.current = toolName;
      if (resetClock || turnStartedAtRef.current == null) {
        turnStartedAtRef.current = Date.now();
      }
      paintTurnActivity();
    },
    [paintTurnActivity],
  );

  /** Hide the chip without resetting the turn clock (e.g. while tokens stream). */
  const hideTurnActivity = useCallback(() => {
    activityPausedForStreamRef.current = true;
    activityPhaseRef.current = null;
    activityToolRef.current = "";
    setActivity(null);
  }, []);

  /** End of turn / error — clear chip and clock. */
  const clearTurnActivity = useCallback(() => {
    activityPausedForStreamRef.current = false;
    activityPhaseRef.current = null;
    activityToolRef.current = "";
    turnStartedAtRef.current = null;
    setActivity(null);
  }, []);

  useEffect(() => {
    if (!busy && !leaseWatching) {
      return;
    }
    const id = window.setInterval(() => {
      if (!activityPhaseRef.current) {
        return;
      }
      paintTurnActivity();
    }, 1000);
    return () => window.clearInterval(id);
  }, [busy, leaseWatching, paintTurnActivity]);

  const markMessageAccepted = useCallback(
    (messageId: string) => {
      if (!messageId) {
        return;
      }
      setHighlightMessageIds((prev) => new Set(prev).add(messageId));
      beginTurnActivity("queued_next", "", false);
      thinkingAfterAcceptRef.current = true;
      window.setTimeout(() => {
        setHighlightMessageIds((prev) => {
          const next = new Set(prev);
          next.delete(messageId);
          return next;
        });
      }, 5000);
    },
    [beginTurnActivity],
  );

  useEffect(() => {
    pendingInboundMessageIdsRef.current = new Set(
      inboundPending.map((row) => row.messageId).filter((id): id is string => Boolean(id)),
    );
  }, [inboundPending]);

  const refreshSessionMeta = useCallback(async (): Promise<string | undefined> => {
    if (!canLoad) {
      return undefined;
    }
    const sess = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: `/v1/sessions/${encodeURIComponent(ticketId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (!sess.ok) {
      setError(apiErrorMessage(sess));
      return undefined;
    }
    const s = sess.json && typeof sess.json === "object" ? (sess.json as Record<string, unknown>) : {};
    if (typeof s.name === "string") {
      setName(s.name);
    }
    if (typeof s.status === "string") {
      setStatus(s.status);
    }
    const threadId = typeof s.chatThreadId === "string" ? s.chatThreadId : "";
    if (threadId) {
      setChatThreadId(threadId);
    }
    if (s.sendInProgress === true) {
      if (!localTurnRef.current) {
        serverBusyRef.current = true;
        setLeaseWatching(true);
        setBusy(true);
        busyRef.current = true;
        beginTurnActivity("remote", "", true);
      }
      return threadId || undefined;
    }
    if (serverBusyRef.current) {
      serverBusyRef.current = false;
      setLeaseWatching(false);
      if (!localTurnRef.current) {
        busyRef.current = false;
        setBusy(false);
        clearTurnActivity();
        setTurnNote("Turn finished — Naoki is idle. Send another message when ready.");
      }
      return threadId || undefined;
    }
    if (!busyRef.current) {
      setTurnNote((prev) => prev ?? "Naoki is idle. Send a message when ready.");
    }
    return threadId || undefined;
  }, [canLoad, useProxy, apiBaseUrl, bearerToken, organizationId, ticketId]);

  const refreshPreview = useCallback(async () => {
    if (!canLoad) {
      return;
    }
    const envs = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: `/v1/environments?ticket_id=${encodeURIComponent(ticketId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (!envs.ok) {
      return;
    }
    setPreview(parsePreviewFromEnvsJSON(envs.json));
  }, [canLoad, useProxy, apiBaseUrl, bearerToken, organizationId, ticketId]);

  const refreshMessages = useCallback(
    async (_opts?: { whileBusy?: boolean }) => {
      if (!canLoad) {
        return;
      }
      if (!chatThreadId) return;
      const page = await getThreadMessages({ useProxy, apiBaseUrl, bearerToken, organizationId, threadId: chatThreadId, limit: 200 });
      const next = parseMessageItems(page.messages, page.authors);
      setItems(next);
      setMessagesHasMore(page.hasMore);
      setOldestPosition(page.messages[0]?.position ?? null);
      // Drop optimistic bubble once the server USER row is in history.
      setPendingUser((prev) => {
        if (prev === null) {
          return prev;
        }
        const matched = next.some(
          (item) => item.type === "prose" && item.role === "user" && item.text.trim() === prev.trim(),
        );
        if (matched) {
          setPendingUserAttachments([]);
          setPendingUserAt(null);
          return null;
        }
        return prev;
      });
    },
    [canLoad, useProxy, apiBaseUrl, bearerToken, organizationId, chatThreadId],
  );

  const loadOlderMessages = useCallback(async () => {
    if (!canLoad || !chatThreadId || !oldestPosition) return;
    try {
      const page = await getThreadMessages({ useProxy, apiBaseUrl, bearerToken, organizationId, threadId: chatThreadId, before: oldestPosition, limit: 200 });
      setItems((current) => [...parseMessageItems(page.messages, page.authors), ...current]);
      setMessagesHasMore(page.hasMore);
      setOldestPosition(page.messages[0]?.position ?? null);
    } catch (cause) { setError(cause instanceof Error ? cause.message : String(cause)); }
  }, [canLoad, chatThreadId, oldestPosition, useProxy, apiBaseUrl, bearerToken, organizationId]);

  const refreshInbound = useCallback(async () => {
    if (!canLoad) {
      return;
    }
    const res = await listSessionInbound({
      useProxy,
      apiBaseUrl,
      bearerToken,
      organizationId,
      ticketId,
    });
    if (!res.ok) {
      return;
    }
    setInboundPending(res.items);
  }, [canLoad, useProxy, apiBaseUrl, bearerToken, organizationId, ticketId]);

  const refresh = useCallback(async () => {
    if (!canLoad) {
      return;
    }
    setError(null);
    const threadID = await refreshSessionMeta();
    if (threadID) {
      try {
        const snapshot = await getThreadSnapshot({ useProxy, apiBaseUrl, bearerToken, organizationId, threadId: threadID });
        setPendingQuestion(snapshot.pendingAsk ? pendingAskQuestion(snapshot.pendingAsk) : null);
      } catch {
        // Message loading still reports usable transcript errors independently.
      }
    }
    await Promise.all([refreshMessages(), refreshPreview(), refreshInbound()]);
  }, [canLoad, refreshSessionMeta, refreshMessages, refreshPreview, refreshInbound]);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  // Watch lease after refresh / other tab: poll until sendInProgress clears.
  useEffect(() => {
    if (!canLoad || !leaseWatching) {
      return;
    }
    const id = window.setInterval(() => {
      void (async () => {
        await refreshSessionMeta();
        await refreshInbound();
        await refreshMessages();
      })();
    }, 3000);
    return () => window.clearInterval(id);
  }, [canLoad, leaseWatching, refreshSessionMeta, refreshInbound, refreshMessages]);

  // Realtime: committed messages + inbound queue sync (works with or without local SSE).
  useTicketBroadcastChannel({
    ticketId,
    accessToken: bearerToken,
    enabled: canLoad && isSupabaseRealtimeConfigured(),
    onBroadcast: (kind, data) => {
      if (kind === BROADCAST_KIND_ENVIRONMENT_CHANGED) {
        void refreshPreview();
        return;
      }
      if (kind !== BROADCAST_KIND_MESSAGE_UPSERT) {
        return;
      }
      const msg = data as MessageUpsertBroadcastData;
      if (chatThreadId && msg.thread_id && msg.thread_id !== chatThreadId) {
        return;
      }
      if (msg.message_id && pendingInboundMessageIdsRef.current.has(msg.message_id)) {
        markMessageAccepted(msg.message_id);
      }
      if (msg.message_id && msg.message_created_at) {
        setItems((prev) => patchMessagePublishedAt(prev, msg.message_id, msg.message_created_at));
      }
      void (async () => {
        await refreshInbound();
        await refreshMessages({ whileBusy: true });
        await refreshSessionMeta();
      })();
    },
  });

  function scrollThreadToEnd() {
    const el = threadScrollRef.current;
    if (!el) {
      return;
    }
    // Scroll the thread pane only — never window.scrollIntoView (that jumps to the composer/queue).
    el.scrollTop = el.scrollHeight;
  }

  async function onSend(e: React.FormEvent) {
    e.preventDefault();
    const content = draft.trim();
    if ((!content && pendingAttachments.length === 0) || !canLoad || pendingQuestion || inboundBusy) {
      return;
    }
    scrollThreadToEnd();
    if (busy) {
      await enqueueWhileBusy(content);
      return;
    }
    await submitSession(content);
  }

  async function enqueueWhileBusy(content: string) {
    if ((!content.trim() && pendingAttachments.length === 0) || !canLoad) {
      return;
    }
    setInboundBusy(true);
    setError(null);
    const attachmentIds = pendingAttachments.map((a) => a.objectId);
    const res = await enqueueSessionInbound({
      useProxy,
      apiBaseUrl,
      bearerToken,
      organizationId,
      ticketId,
      content,
      attachmentIds: attachmentIds.length ? attachmentIds : undefined,
    });
    if (!res.ok) {
      setInboundBusy(false);
      setError(res.message);
      return;
    }
    setInboundBusy(false);
    setDraft("");
    setPendingAttachments([]);
    setAttachmentError(null);
    setTurnNote("Queued for after this turn — use Pressure (next iteration) to steer sooner.");
    await Promise.all([refreshInbound(), refreshMessages({ whileBusy: true })]);
  }

  function handleSessionFrame(
    frame: ThreadSseFrame,
    state: { stopReason: string; stopMessage: string; lastAsk: ReturnType<typeof pendingAskQuestion> },
  ) {
    setStream((prev) => reduceThreadStream(prev, frame));
    if (frame.event === "thinking") {
      if (activityPausedForStreamRef.current) {
        return;
      }
      const phase = activityPhaseRef.current;
      if (phase === "queued_next" || phase === "checking_queue" || phase === "workspace" || phase === "tool") {
        paintTurnActivity();
        return;
      }
      beginTurnActivity("thinking", "", false);
    }
    if (frame.event === "inbound_injected" && frame.data && typeof frame.data === "object") {
      const data = frame.data as {
        inbound_id?: string;
        message_id?: string;
        content?: string;
        delivery?: string;
      };
      setStream(emptyThreadStream);
      if (data.message_id) {
        markMessageAccepted(data.message_id);
        setItems((prev) => patchMessagePublishedAt(prev, data.message_id!, new Date().toISOString()));
      }
      if (data.inbound_id) {
        setInboundPending((prev) => prev.filter((row) => row.id !== data.inbound_id));
      }
      beginTurnActivity("queued_next", "", false);
      thinkingAfterAcceptRef.current = true;
      scrollThreadToEnd();
      void refreshMessages({ whileBusy: true });
      void refreshInbound();
    }
    if (frame.event === "environment_booting") {
      beginTurnActivity("workspace");
    }
    if (frame.event === "environment_ready") {
      beginTurnActivity("thinking");
      void refreshPreview();
      void refreshSessionMeta();
    }
    if (frame.event === "environment_failed" && frame.data && typeof frame.data === "object") {
      const msg = (frame.data as { message?: string }).message;
      setError(msg || "Workspace failed");
      clearTurnActivity();
    }
    if (frame.event === "session_summary_updated" && frame.data && typeof frame.data === "object") {
      const data = frame.data as { name?: string; description?: string };
      if (typeof data.name === "string" && data.name.trim()) {
        setName(data.name.trim());
      }
    }
    if (frame.event === "text_delta") {
      if (thinkingAfterAcceptRef.current) {
        thinkingAfterAcceptRef.current = false;
      }
      // Tokens are visible — hide chip but keep the turn clock for the next gap.
      hideTurnActivity();
    }
    if (frame.event === "tool_call_started") {
      const data = frame.data && typeof frame.data === "object" ? (frame.data as { name?: string }) : null;
      const toolName = typeof data?.name === "string" ? data.name : "tool";
      beginTurnActivity("tool", toolName);
    }
    if (frame.event === "tool_call_finished") {
      beginTurnActivity("thinking");
    }
    if (frame.event === "error" && frame.data && typeof frame.data === "object") {
      const msg = (frame.data as { message?: string }).message;
      if (msg) {
        setError(msg);
      }
      clearTurnActivity();
    }
    if (frame.event === "done") {
      // Intermediate done can fire before after_turn chain / PrepareHistory — do not mark idle yet.
      if (frame.data && typeof frame.data === "object") {
        const data = frame.data as { stop_reason?: string; message?: string };
        if (typeof data.stop_reason === "string" && data.stop_reason) {
          state.stopReason = data.stop_reason;
        }
        if (typeof data.message === "string" && data.message.trim()) {
          state.stopMessage = data.message.trim();
        }
      }
      if (state.stopReason === "DONE") {
        beginTurnActivity("checking_queue");
      } else if (state.stopReason === "CANCELLED") {
        clearTurnActivity();
      } else {
        clearTurnActivity();
      }
    }
  }

  async function submitSession(content: string) {
    if ((!content.trim() && pendingAttachments.length === 0) || busy || !canLoad) {
      return;
    }
    const attachmentIds = pendingAttachments.map((a) => a.objectId);
    localTurnRef.current = true;
    setLeaseWatching(false);
    serverBusyRef.current = false;
    busyRef.current = true;
    setTurnBaselineIds(new Set(items.map((i) => i.id)));
    setBusy(true);
    setStream(emptyThreadStream);
    beginTurnActivity("thinking", "", true);
    setError(null);
    setTurnNote(null);
    setPendingQuestion(null);
    setPendingUser(content);
    setPendingUserAt(new Date().toISOString());
    setPendingUserAttachments([...pendingAttachments]);
    setDraft("");
    setPendingAttachments([]);
    setAttachmentError(null);

    const state = { stopReason: "DONE", stopMessage: "", lastAsk: null as ReturnType<typeof pendingAskQuestion> };
    const result = await sendThreadMessage({
      useProxy,
      apiBaseUrl,
      bearerToken,
      organizationId,
      threadId: chatThreadId,
      clientMessageId: crypto.randomUUID(),
      text: content,
      attachmentIds: attachmentIds.length ? attachmentIds : undefined,
      onFrame: (frame) => handleSessionFrame(frame, state),
    });

    setPendingUser(null);
    setPendingUserAt(null);
    setPendingUserAttachments([]);
    setStream(emptyThreadStream);
    clearTurnActivity();
    localTurnRef.current = false;
    busyRef.current = false;
    setBusy(false);

    if (!result.ok) {
      setError(result.message);
      setTurnNote(null);
      setTurnBaselineIds(null);
      return;
    }
    setTurnNote(turnFinishedLabel(state.stopReason, state.stopMessage));
    if (state.stopReason === "PROVIDER_ERROR" && state.stopMessage) {
      setError(state.stopMessage);
    }
    await refresh();
    setTurnBaselineIds(null);
    if (state.stopReason === "AWAITING_USER") {
      setPendingQuestion((prev) => prev ?? state.lastAsk);
    }
  }

  async function answerAskUser(text: string) {
    const answer = text.trim();
    const ask = pendingQuestion;
    if (!answer || busy || !canLoad || !ask) {
      return;
    }
    scrollThreadToEnd();
    localTurnRef.current = true;
    setLeaseWatching(false);
    serverBusyRef.current = false;
    busyRef.current = true;
    setTurnBaselineIds(new Set(items.map((i) => i.id)));
    setBusy(true);
    setStream(emptyThreadStream);
    beginTurnActivity("thinking", "", true);
    setError(null);
    setTurnNote(null);
    setPendingQuestion(null);
    setPendingUser(null);
    setPendingUserAt(null);

    const state = { stopReason: "DONE", stopMessage: "", lastAsk: null as ReturnType<typeof pendingAskQuestion> };
    const result = await answerThreadAsk({
      useProxy,
      apiBaseUrl,
      bearerToken,
      organizationId,
      threadId: chatThreadId,
      messageId: ask.messageId,
      callId: ask.callId,
      answer,
      onFrame: (frame) => handleSessionFrame(frame, state),
    });

    setPendingUser(null);
    setPendingUserAt(null);
    setPendingUserAttachments([]);
    setStream(emptyThreadStream);
    clearTurnActivity();
    localTurnRef.current = false;
    busyRef.current = false;
    setBusy(false);

    if (!result.ok) {
      setError(result.message);
      setTurnNote(null);
      setTurnBaselineIds(null);
      setPendingQuestion(ask);
      return;
    }
    setTurnNote(turnFinishedLabel(state.stopReason, state.stopMessage));
    if (state.stopReason === "PROVIDER_ERROR" && state.stopMessage) {
      setError(state.stopMessage);
    }
    await refresh();
    setTurnBaselineIds(null);
    if (state.stopReason === "AWAITING_USER") {
      setPendingQuestion((prev) => prev ?? state.lastAsk);
    }
  }

  async function onInterrupt() {
    if (!canLoad || !busy || inboundBusy) {
      return;
    }
    setInboundBusy(true);
    setError(null);
    const res = await interruptThread({
      useProxy,
      apiBaseUrl,
      bearerToken,
      organizationId,
      threadId: chatThreadId,
    });
    setInboundBusy(false);
    if (!res.ok) {
      setError(res.message);
      return;
    }
    clearTurnActivity();
    setActivity("Interrupt signalled…");
    await Promise.all([refreshSessionMeta(), refreshInbound(), refreshMessages()]);
  }

  async function onPressure(mode: "next_iteration" | "after_turn") {
    if (!canLoad || inboundPending.length === 0) {
      return;
    }
    setError(null);
    const res = await pressureSessionInbound({
      useProxy,
      apiBaseUrl,
      bearerToken,
      organizationId,
      ticketId,
      mode,
    });
    if (!res.ok) {
      setError(res.message);
      return;
    }
    setTurnNote(
      mode === "next_iteration"
        ? "Armed next iteration — queued bubbles updated in thread."
        : "Relaxed to after turn — queued bubbles updated in thread.",
    );
    await Promise.all([refreshInbound(), refreshMessages({ whileBusy: true })]);
  }

  async function onSaveInboundEdit() {
    if (!editingInboundId || inboundBusy) {
      return;
    }
    const content = editingInboundDraft.trim();
    if (!content) {
      setError("Queued message content required");
      return;
    }
    setInboundBusy(true);
    setError(null);
    const res = await updateSessionInbound({
      useProxy,
      apiBaseUrl,
      bearerToken,
      organizationId,
      ticketId,
      inboundId: editingInboundId,
      content,
    });
    setInboundBusy(false);
    if (!res.ok) {
      setError(res.message);
      return;
    }
    setEditingInboundId(null);
    setEditingInboundDraft("");
    await refreshInbound();
  }

  async function onDeleteInbound(inboundId: string) {
    if (!canLoad || inboundBusy) {
      return;
    }
    const row = inboundPending.find((i) => i.id === inboundId);
    setInboundBusy(true);
    setError(null);
    setInboundPending((prev) => prev.filter((i) => i.id !== inboundId));
    if (row?.messageId) {
      const drop = (list: SessionThreadItem[]) => list.filter((i) => i.id !== row.messageId);
      setItems(drop);
    }
    const res = await deleteSessionInbound({
      useProxy,
      apiBaseUrl,
      bearerToken,
      organizationId,
      ticketId,
      inboundId,
    });
    setInboundBusy(false);
    if (!res.ok) {
      setError(res.message);
      await Promise.all([refreshInbound(), refreshMessages({ whileBusy: true })]);
      return;
    }
    if (editingInboundId === inboundId) {
      setEditingInboundId(null);
      setEditingInboundDraft("");
    }
    await Promise.all([refreshInbound(), refreshMessages({ whileBusy: true })]);
  }

  async function onTransition(next: string) {
    if (!canLoad || busy) {
      return;
    }
    setBusy(true);
    busyRef.current = true;
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: `/v1/sessions/${encodeURIComponent(ticketId)}/transition`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body: { status: next },
    });
    busyRef.current = false;
    setBusy(false);
    if (!res.ok) {
      setError(apiErrorMessage(res));
      return;
    }
    await refresh();
  }

  function onOpenPreview() {
    if (!preview) {
      return;
    }
    try {
      openEnvironment(
        preview.environmentId,
        useProxy,
        apiBaseUrl,
        bearerToken,
        preview.slug,
        "_blank",
        "/",
      );
    } catch (err) {
      setError(err instanceof Error ? err.message : "Could not open preview");
    }
  }

  const localTurn = busy && !leaseWatching;
  const { beforeStream, claimedUsers } = splitItemsForLiveTurn(
    items,
    localTurn ? turnBaselineIds : null,
  );
  const threadBefore = sortByPublishedAt(beforeStream);
  const threadClaimedUsers = sortByPublishedAt(claimedUsers);
  const threadItemCount = threadBefore.length + threadClaimedUsers.length + stream.messages.length;

  useEffect(() => {
    if (!localTurn && !leaseWatching) {
      return;
    }
    scrollThreadToEnd();
  }, [
    localTurn,
    leaseWatching,
    threadItemCount,
    stream.messages.length,
    pendingUser,
    activity,
  ]);

  if (!signedIn) {
    return <SessionGate requirement="bearer" />;
  }
  if (!orgReady) {
    return <SessionGate requirement="org" />;
  }

  const trackerBase = `/app/projects/${encodeURIComponent(projectId)}/trackers/${encodeURIComponent(trackerId)}`;
  const terminal = status === "DONE" || status === "CANCELLED";
  const showStream = localTurn && stream.messages.length > 0;
  const pendingUserPainted =
    pendingUser !== null &&
    [...threadBefore, ...threadClaimedUsers].some(
      (item) => item.type === "prose" && item.role === "user" && item.text.trim() === pendingUser.trim(),
    );

  function renderThreadItem(item: SessionThreadItem) {
    if (item.type === "prose") {
      return (
        <SessionProseBubble
          key={item.id}
          role={item.role === "system" ? "system" : item.role}
          text={item.text}
          displayAt={item.publishedAt || item.createdAt}
          attachments={item.attachments}
          author={item.author}
          highlight={highlightMessageIds.has(item.id)}
        />
      );
    }
    if (item.type === "assistant_tools") {
      return (
        <SessionToolGroup
          key={item.id}
          text={item.text}
          createdAt={item.publishedAt || item.createdAt}
          toolCalls={item.toolCalls.map((tc) => ({
            id: tc.id,
            name: tc.name,
            arguments: tc.arguments,
            status: tc.status || "ok",
            preview: tc.preview,
          }))}
        />
      );
    }
    return <SessionToolResultRow key={item.id} item={item} />;
  }

  function renderStreamPaint(s: ThreadStreamState, keyPrefix: string, streaming: boolean) {
    return <>{s.messages.map((message) => message.toolCalls.length > 0 ? <SessionLiveTools key={`${keyPrefix}-${message.id}`} live={streaming && !message.committedPosition} toolCalls={message.toolCalls} /> : <SessionProseBubble key={`${keyPrefix}-${message.id}`} role="assistant-stream" text={message.text} streaming={streaming && !message.committedPosition} />)}</>;
  }

  return (
    <div className="wb-stack-sm">
      <GuidedBreadcrumb
        items={[
          { label: "Projects", to: "/app/projects" },
          { label: "Project", to: `/app/projects/${encodeURIComponent(projectId)}` },
          { label: "Tracker", to: trackerBase },
          { label: name, current: true },
        ]}
      />
      <div className="flex flex-wrap items-center gap-2">
        <span className="wb-kanban-chip wb-kanban-chip-accent">SESSION</span>
        {status ? <span className="wb-kanban-chip">{status}</span> : null}
        <Link className="text-sm underline" to={`${trackerBase}/tickets/${encodeURIComponent(ticketId)}`}>
          Ticket detail
        </Link>
        {preview ? (
          <WbButton type="button" onClick={onOpenPreview}>
            Open preview
          </WbButton>
        ) : null}
        <WbButton type="button" disabled={busy || terminal} onClick={() => void onTransition("IN_REVIEW")}>
          Mark in review
        </WbButton>
        <WbButton type="button" disabled={busy || terminal} onClick={() => void onTransition("DONE")}>
          Mark done
        </WbButton>
        {busy || leaseWatching ? (
          <WbButton type="button" disabled={inboundBusy || terminal} onClick={() => void onInterrupt()}>
            Stop
          </WbButton>
        ) : null}
      </div>

      {leaseWatching ? (
        <Callout tone="warning" title="Turn running elsewhere">
          This tab is not attached to the live agent stream. History still loads; use Interrupt to stop the
          server turn, or wait until it finishes.
        </Callout>
      ) : null}

      {preview ? (
        <p className="wb-session-preview-hint text-sm text-ink-muted">
          Environment preview (protected): open via <strong>Open preview</strong> — not localhost.
        </p>
      ) : null}

      <GuidedSection>
        {error ? (
          <Callout tone="warning" title="Request failed">
            {error}
          </Callout>
        ) : null}
        <div ref={threadScrollRef} className="wb-session-thread space-y-3">
          {messagesHasMore ? <WbButton type="button" onClick={() => void loadOlderMessages()}>Load earlier messages</WbButton> : null}
          {threadBefore.map((item) => renderThreadItem(item))}

          {(pendingUser !== null && !pendingUserPainted) || pendingUserAttachments.length > 0 ? (
            <SessionProseBubble
              role="user"
              text={pendingUser ?? ""}
              displayAt={pendingUserAt ?? undefined}
              attachments={pendingUserAttachments}
            />
          ) : null}

          {threadClaimedUsers.map((item) => renderThreadItem(item))}

          {activity ? (
            <div className="wb-session-activity" role="status" aria-label={`Elapsed ${activity}`}>
              <span className="wb-chat-streaming-dot" aria-hidden />
              <span>{activity}</span>
            </div>
          ) : null}

          {showStream ? renderStreamPaint(stream, "live", localTurn) : null}

          {stream.turnEnds.map((turn, index) => <div key={`${turn.turnId}-${index}`} className="wb-session-turn-done" role="status">Turn {turn.status}{turn.stopReason ? ` · ${turn.stopReason}` : ""}</div>)}

          {stream.error ? (
            <p className="text-sm text-red-800" role="alert">
              {stream.error}
            </p>
          ) : null}

          {turnNote && !busy ? (
            <div className="wb-session-turn-done" role="status">
              {turnNote}
            </div>
          ) : null}

          {pendingQuestion && !busy ? (
            <ChatAskPanel
              question={pendingQuestion}
              disabled={!canLoad || terminal}
              onAnswer={(text) => void answerAskUser(text)}
            />
          ) : null}

          <div ref={threadEndRef} />
        </div>

        {inboundPending.length > 0 ? (
          <div className="wb-inbound-holder" role="region" aria-label="Queued messages">
            <div className="wb-inbound-toolbar">
              <span className="text-sm font-medium">
                Holding {inboundPending.length} — not in chat until Naoki reads{" "}
                {busy || leaseWatching ? "them" : "them (send another message to start a turn)"}
              </span>
              <WbButton
                type="button"
                disabled={inboundBusy || terminal || inboundPending.length === 0}
                onClick={() => void onPressure("next_iteration")}
              >
                Pressure (next iteration)
              </WbButton>
              <WbButton
                type="button"
                disabled={inboundBusy || terminal || inboundPending.length === 0}
                onClick={() => void onPressure("after_turn")}
              >
                Relax (after turn)
              </WbButton>
            </div>
            <ul className="wb-inbound-holder-list">
              {inboundPending.map((row) => (
                <li key={row.id} className="wb-inbound-holder-item">
                  {editingInboundId === row.id ? (
                    <div className="space-y-2">
                      <WbTextarea
                        rows={2}
                        value={editingInboundDraft}
                        onChange={(e) => setEditingInboundDraft(e.target.value)}
                        disabled={inboundBusy}
                      />
                      <div className="flex flex-wrap gap-2">
                        <WbButton
                          type="button"
                          variant="primary"
                          disabled={inboundBusy}
                          onClick={() => void onSaveInboundEdit()}
                        >
                          Save
                        </WbButton>
                        <WbButton
                          type="button"
                          disabled={inboundBusy}
                          onClick={() => {
                            setEditingInboundId(null);
                            setEditingInboundDraft("");
                          }}
                        >
                          Cancel
                        </WbButton>
                      </div>
                    </div>
                  ) : (
                    <div className="space-y-1">
                      <p
                        className={
                          row.delivery === "next_iteration"
                            ? "wb-inbound-badge wb-inbound-badge-armed"
                            : "wb-inbound-badge wb-inbound-badge-queued"
                        }
                      >
                        {inboundStateLabel(row)}
                      </p>
                      <p className="whitespace-pre-wrap text-sm">{row.content || "(attachment)"}</p>
                      <div className="wb-inbound-actions">
                        <button
                          type="button"
                          disabled={inboundBusy || terminal}
                          onClick={() => {
                            setEditingInboundId(row.id);
                            setEditingInboundDraft(row.content);
                          }}
                        >
                          Edit
                        </button>
                        <button
                          type="button"
                          disabled={inboundBusy || terminal}
                          onClick={() => void onDeleteInbound(row.id)}
                        >
                          Retract
                        </button>
                      </div>
                    </div>
                  )}
                </li>
              ))}
            </ul>
          </div>
        ) : null}

        <form className="mt-4 space-y-3" onSubmit={(e) => void onSend(e)}>
          <ComposerAttachments
            session={{ useProxy, apiBaseUrl, bearerToken, organizationId, withOrgHeader: true }}
            threadId={chatThreadId}
            attachments={pendingAttachments}
            onChange={setPendingAttachments}
            onError={setAttachmentError}
            disabled={terminal || Boolean(pendingQuestion) || inboundBusy || Boolean(localTurn && stream.streamEnded)}
          />
          <WbTextarea
            rows={3}
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            placeholder={
              pendingQuestion
                ? "Answer the question above…"
                : busy
                  ? "Queue a message for this turn…"
                  : "Message Naoki…"
            }
            disabled={terminal || Boolean(pendingQuestion) || inboundBusy}
          />
          <div className="flex flex-wrap items-center gap-3">
            <WbButton
              type="submit"
              variant="primary"
              disabled={
                terminal ||
                inboundBusy ||
                (draft.trim() === "" && pendingAttachments.length === 0) ||
                Boolean(pendingQuestion)
              }
            >
              {busy ? (inboundBusy ? "Queuing…" : "Queue") : "Send"}
            </WbButton>
            {busy || leaseWatching ? (
              <WbButton
                type="button"
                disabled={inboundBusy || terminal}
                onClick={() => void onInterrupt()}
              >
                Stop
              </WbButton>
            ) : null}
            {leaseWatching ? (
              <span className="text-sm text-ink-muted" role="status">
                Watching server lease — Queue still works; live tokens won&apos;t stream here
              </span>
            ) : busy ? (
              <span className="text-sm text-ink-muted" role="status">
                Agent turn in progress — Queue holds outside the chat until Naoki reads it
              </span>
            ) : (
              <span className="text-sm text-ink-muted" role="status">
                Idle — ready for input
              </span>
            )}
          </div>
          {attachmentError ? (
            <p className="text-sm text-red-800" role="alert">
              {attachmentError}
            </p>
          ) : null}
        </form>
      </GuidedSection>
    </div>
  );
}
