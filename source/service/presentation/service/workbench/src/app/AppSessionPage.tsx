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
import { parseAskUserFrame, type AskUserQuestion } from "@/lib/chatAsk";
import {
  openEnvironment,
  parseEnvironmentEndpoints,
  pickEntryEndpoint,
} from "@/lib/environmentSession";
import { parseSessionThreadItems, findPendingAskFromSessionItems, parseSessionMessageRows, type SessionThreadItem } from "@/lib/sessionContent";
import { sendSessionMessage, answerSessionAsk } from "@/lib/sessionSse";
import {
  emptySessionStream,
  reduceSessionStream,
  sessionStreamVisible,
  type SessionStreamState,
} from "@/lib/sessionStreamState";
import type { PendingAttachment } from "@/lib/threadAttachments";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";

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

function parseMessageItems(json: unknown): SessionThreadItem[] {
  return parseSessionThreadItems(parseSessionMessageRows(json));
}

export function AppSessionPage() {
  const { projectId = "", trackerId = "", ticketId = "" } = useParams();
  const { useProxy, apiBaseUrl, bearerToken, organizationId, signedIn, orgReady } = useWorkbenchSession();
  const [name, setName] = useState("Session");
  const [status, setStatus] = useState("");
  const [items, setItems] = useState<SessionThreadItem[]>([]);
  /** Frozen history for the in-flight turn — never merge mid-stream persisted rows into this. */
  const [baselineItems, setBaselineItems] = useState<SessionThreadItem[]>([]);
  const [draft, setDraft] = useState("");
  const [busy, setBusy] = useState(false);
  const [stream, setStream] = useState<SessionStreamState>(emptySessionStream);
  const [activity, setActivity] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [pendingUser, setPendingUser] = useState<string | null>(null);
  const [pendingUserAttachments, setPendingUserAttachments] = useState<PendingAttachment[]>([]);
  const [turnNote, setTurnNote] = useState<string | null>(null);
  const [pendingQuestion, setPendingQuestion] = useState<AskUserQuestion | null>(null);
  const [chatThreadId, setChatThreadId] = useState("");
  const [pendingAttachments, setPendingAttachments] = useState<PendingAttachment[]>([]);
  const [attachmentError, setAttachmentError] = useState<string | null>(null);
  const [preview, setPreview] = useState<PreviewTarget | null>(null);
  const threadEndRef = useRef<HTMLDivElement | null>(null);
  const busyRef = useRef(false);
  const serverBusyRef = useRef(false);

  const canLoad = signedIn && orgReady && Boolean(ticketId);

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
      if (!busyRef.current) {
        serverBusyRef.current = true;
        setBusy(true);
        busyRef.current = true;
        setActivity("Agent turn in progress (reconnecting…)");
      }
      return threadId || undefined;
    }
    if (serverBusyRef.current) {
      serverBusyRef.current = false;
      busyRef.current = false;
      setBusy(false);
      setActivity(null);
      setTurnNote("Turn finished — Naoki is idle. Send another message when ready.");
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
    async (threadId?: string) => {
      if (!canLoad) {
        return;
      }
      const resolvedThreadId = threadId?.trim() || chatThreadId.trim();
      const path = resolvedThreadId
        ? `/v1/threads/${encodeURIComponent(resolvedThreadId)}/messages?limit=200`
        : `/v1/sessions/${encodeURIComponent(ticketId)}/messages?limit=200`;
      const msgs = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path,
        bearerToken,
        organizationId,
        withOrgHeader: true,
      });
      if (!msgs.ok) {
        return;
      }
      if (busyRef.current) {
        return;
      }
      const next = parseMessageItems(msgs.json);
      setItems(next);
      setPendingQuestion(findPendingAskFromSessionItems(next));
    },
    [canLoad, useProxy, apiBaseUrl, bearerToken, organizationId, ticketId, chatThreadId],
  );

  const refresh = useCallback(async () => {
    if (!canLoad) {
      return;
    }
    setError(null);
    const threadId = await refreshSessionMeta();
    await Promise.all([refreshMessages(threadId), refreshPreview()]);
  }, [canLoad, refreshSessionMeta, refreshMessages, refreshPreview]);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  // While a server-side send lease is held (e.g. after SSE disconnect), poll until idle.
  useEffect(() => {
    if (!canLoad || !serverBusyRef.current) {
      return;
    }
    const id = window.setInterval(() => {
      void (async () => {
        await refreshSessionMeta();
        if (!serverBusyRef.current) {
          await refreshMessages();
        }
      })();
    }, 3000);
    return () => window.clearInterval(id);
  }, [canLoad, busy, refreshSessionMeta, refreshMessages]);

  useEffect(() => {
    threadEndRef.current?.scrollIntoView({ behavior: "smooth", block: "end" });
  }, [items, baselineItems, stream, activity, pendingUser, turnNote, busy]);

  async function onSend(e: React.FormEvent) {
    e.preventDefault();
    const content = draft.trim();
    if ((!content && pendingAttachments.length === 0) || busy || !canLoad || pendingQuestion) {
      return;
    }
    await submitSession(content);
  }

  function handleSessionFrame(
    frame: import("@/lib/chatSse").ChatSseFrame,
    state: { stopReason: string; stopMessage: string; lastAsk: AskUserQuestion | null },
  ) {
    setStream((prev) => reduceSessionStream(prev, frame));
    const question = parseAskUserFrame(frame);
    if (question) {
      state.lastAsk = question;
      setPendingQuestion(question);
    }
    if (frame.event === "environment_booting") {
      setActivity("Preparing workspace…");
    }
    if (frame.event === "environment_ready") {
      setActivity(null);
      void refreshPreview();
      void refreshSessionMeta();
    }
    if (frame.event === "environment_failed" && frame.data && typeof frame.data === "object") {
      const msg = (frame.data as { message?: string }).message;
      setError(msg || "Workspace failed");
      setActivity(null);
    }
    if (frame.event === "session_summary_updated" && frame.data && typeof frame.data === "object") {
      const data = frame.data as { name?: string; description?: string };
      if (typeof data.name === "string" && data.name.trim()) {
        setName(data.name.trim());
      }
    }
    if (frame.event === "tool_call_started") {
      setActivity(null);
    }
    if (frame.event === "error" && frame.data && typeof frame.data === "object") {
      const msg = (frame.data as { message?: string }).message;
      if (msg) {
        setError(msg);
      }
      setActivity(null);
    }
    if (frame.event === "done") {
      setActivity(null);
      if (frame.data && typeof frame.data === "object") {
        const data = frame.data as { stop_reason?: string; message?: string };
        if (typeof data.stop_reason === "string" && data.stop_reason) {
          state.stopReason = data.stop_reason;
        }
        if (typeof data.message === "string" && data.message.trim()) {
          state.stopMessage = data.message.trim();
        }
      }
      setTurnNote(turnFinishedLabel(state.stopReason, state.stopMessage));
    }
  }

  async function submitSession(content: string) {
    if ((!content.trim() && pendingAttachments.length === 0) || busy || !canLoad) {
      return;
    }
    const attachmentIds = pendingAttachments.map((a) => a.objectId);
    busyRef.current = true;
    setBaselineItems(items);
    setBusy(true);
    setStream(emptySessionStream);
    setActivity(null);
    setError(null);
    setTurnNote(null);
    setPendingQuestion(null);
    setPendingUser(content);
    setPendingUserAttachments([...pendingAttachments]);
    setDraft("");
    setPendingAttachments([]);
    setAttachmentError(null);

    const state = { stopReason: "DONE", stopMessage: "", lastAsk: null as AskUserQuestion | null };
    const result = await sendSessionMessage({
      useProxy,
      apiBaseUrl,
      ticketId,
      bearerToken,
      organizationId,
      content,
      attachmentIds: attachmentIds.length ? attachmentIds : undefined,
      onFrame: (frame) => handleSessionFrame(frame, state),
    });

    setPendingUser(null);
    setPendingUserAttachments([]);
    setStream(emptySessionStream);
    setActivity(null);
    busyRef.current = false;
    setBusy(false);

    if (!result.ok) {
      setError(result.message);
      setTurnNote(null);
      setBaselineItems([]);
      return;
    }
    setTurnNote(turnFinishedLabel(state.stopReason, state.stopMessage));
    if (state.stopReason === "PROVIDER_ERROR" && state.stopMessage) {
      setError(state.stopMessage);
    }
    await refresh();
    setBaselineItems([]);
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
    busyRef.current = true;
    setBaselineItems(items);
    setBusy(true);
    setStream(emptySessionStream);
    setActivity(null);
    setError(null);
    setTurnNote(null);
    setPendingQuestion(null);
    setPendingUser(null);

    const state = { stopReason: "DONE", stopMessage: "", lastAsk: null as AskUserQuestion | null };
    const result = await answerSessionAsk({
      useProxy,
      apiBaseUrl,
      ticketId,
      bearerToken,
      organizationId,
      answer,
      toolCallId: ask.toolCallId,
      onFrame: (frame) => handleSessionFrame(frame, state),
    });

    setPendingUser(null);
    setPendingUserAttachments([]);
    setStream(emptySessionStream);
    setActivity(null);
    busyRef.current = false;
    setBusy(false);

    if (!result.ok) {
      setError(result.message);
      setTurnNote(null);
      setBaselineItems([]);
      setPendingQuestion(ask);
      return;
    }
    setTurnNote(turnFinishedLabel(state.stopReason, state.stopMessage));
    if (state.stopReason === "PROVIDER_ERROR" && state.stopMessage) {
      setError(state.stopMessage);
    }
    await refresh();
    setBaselineItems([]);
    if (state.stopReason === "AWAITING_USER") {
      setPendingQuestion((prev) => prev ?? state.lastAsk);
    }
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

  if (!signedIn) {
    return <SessionGate requirement="bearer" />;
  }
  if (!orgReady) {
    return <SessionGate requirement="org" />;
  }

  const trackerBase = `/app/projects/${encodeURIComponent(projectId)}/trackers/${encodeURIComponent(trackerId)}`;
  const terminal = status === "DONE" || status === "CANCELLED";
  const showStream = sessionStreamVisible(stream, busy);
  const threadItems = busy ? baselineItems : items;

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
      </div>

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
        <div className="wb-session-thread space-y-3">
          {threadItems.map((item) => {
            if (item.type === "prose") {
              return (
                <SessionProseBubble
                  key={item.id}
                  role={item.role === "system" ? "system" : item.role}
                  text={item.text}
                  createdAt={item.createdAt}
                  attachments={item.attachments}
                />
              );
            }
            if (item.type === "assistant_tools") {
              return (
                <SessionToolGroup
                  key={item.id}
                  text={item.text}
                  createdAt={item.createdAt}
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
          })}

          {pendingUser !== null || pendingUserAttachments.length > 0 ? (
            <SessionProseBubble
              role="user"
              text={pendingUser ?? ""}
              attachments={pendingUserAttachments}
            />
          ) : null}

          {activity ? (
            <div className="wb-session-activity" role="status">
              <span className="wb-chat-streaming-dot" aria-hidden />
              <span>{activity}</span>
            </div>
          ) : null}

          {showStream ? (
            <>
              {stream.blocks.map((block) => {
                if (block.type === "prose") {
                  return <SessionProseBubble key={block.id} role="assistant" text={block.text} />;
                }
                return <SessionLiveTools key={block.id} toolCalls={block.toolCalls} />;
              })}
              {(stream.text ||
                (busy && !stream.done && stream.blocks.length === 0 && !activity)) && (
                <SessionProseBubble
                  role="assistant-stream"
                  text={stream.text}
                  streaming={busy && !stream.done}
                />
              )}
            </>
          ) : null}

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

        <form className="mt-4 space-y-3" onSubmit={(e) => void onSend(e)}>
          <ComposerAttachments
            session={{ useProxy, apiBaseUrl, bearerToken, organizationId, withOrgHeader: true }}
            threadId={chatThreadId}
            attachments={pendingAttachments}
            onChange={setPendingAttachments}
            onError={setAttachmentError}
            disabled={busy || terminal || Boolean(pendingQuestion)}
          />
          <WbTextarea
            rows={3}
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            placeholder={pendingQuestion ? "Answer the question above…" : "Message Naoki…"}
            disabled={busy || terminal || Boolean(pendingQuestion)}
          />
          <div className="flex flex-wrap items-center gap-3">
            <WbButton
              type="submit"
              variant="primary"
              disabled={
                busy ||
                terminal ||
                (draft.trim() === "" && pendingAttachments.length === 0) ||
                Boolean(pendingQuestion)
              }
            >
              {busy ? (stream.done ? "Finishing…" : "Working…") : "Send"}
            </WbButton>
            {busy ? (
              <span className="text-sm text-ink-muted" role="status">
                Agent turn in progress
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
