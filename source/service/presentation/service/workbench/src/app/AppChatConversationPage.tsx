import { useCallback, useEffect, useRef, useState } from "react";
import { Link, useParams } from "react-router-dom";

import { AsyncFeedback } from "@/components/workbench/AsyncFeedback";
import { ChatAskPanel } from "@/components/workbench/ChatAskPanel";
import { ChatMessageBubble } from "@/components/workbench/ChatMessageBubble";
import { ChatCard } from "@/components/workbench/ChatCard";
import { ComposerAttachments } from "@/components/workbench/ComposerAttachments";
import { FormField, WbInput, WbTextarea } from "@/components/workbench/FormField";
import { GuidedBreadcrumb } from "@/components/workbench/GuidedBreadcrumb";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { SessionGate } from "@/components/workbench/SessionGate";
import { WbButton } from "@/components/workbench/WbButton";
import { PlanCanvasCard, type CreateProjectResult } from "@/components/workbench/PlanCanvasCard";
import { apiErrorMessage, apiFetch } from "@/lib/api";
import { parseThreadResultCard, type CreateProjectFromBacklogBody } from "@/lib/chatCards";
import type { PendingAttachment } from "@/lib/threadAttachments";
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
  viewToolCalls,
  type ThreadMessagesPage,
  type ThreadStreamState,
  type ThreadV2Message,
} from "@/lib/threadV2";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";

function mergeMessages(current: ThreadV2Message[], incoming: ThreadV2Message[]): ThreadV2Message[] {
  const byID = new Map(current.map((message) => [message.id, message]));
  for (const message of incoming) byID.set(message.id, message);
  return [...byID.values()].sort((a, b) => a.position - b.position);
}

export function AppChatConversationPage() {
  const { conversationId: rawID } = useParams();
  const conversationId = rawID?.trim() ?? "";
  const session = useWorkbenchSession();
  const canLoad = session.signedIn && session.orgReady && Boolean(conversationId);
  const abortRef = useRef<AbortController | null>(null);
  const endRef = useRef<HTMLDivElement | null>(null);
  const [messages, setMessages] = useState<ThreadV2Message[]>([]);
  const [page, setPage] = useState<ThreadMessagesPage | null>(null);
  const [title, setTitle] = useState<string | null>(null);
  const [pendingAsk, setPendingAsk] = useState<ReturnType<typeof pendingAskQuestion>>(null);
  const [loading, setLoading] = useState(false);
  const [loadingOlder, setLoadingOlder] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [composer, setComposer] = useState("");
  const [model, setModel] = useState("");
  const [mode, setMode] = useState<"plan" | "default">("default");
  const [attachments, setAttachments] = useState<PendingAttachment[]>([]);
  const [attachmentError, setAttachmentError] = useState<string | null>(null);
  const [streaming, setStreaming] = useState(false);
  const [stream, setStream] = useState<ThreadStreamState>(emptyThreadStream);
  const [dismissedCards, setDismissedCards] = useState<Set<string>>(() => new Set());

  const base = { useProxy: session.useProxy, apiBaseUrl: session.apiBaseUrl, bearerToken: session.bearerToken, organizationId: session.organizationId };
  const reload = useCallback(async () => {
    if (!canLoad) return;
    setLoading(true); setError(null);
    try {
      const [snapshot, next] = await Promise.all([getThreadSnapshot({ ...base, threadId: conversationId }), getThreadMessages({ ...base, threadId: conversationId, limit: 50 })]);
      setTitle(snapshot.thread.title ?? snapshot.thread.name ?? null);
      setPendingAsk(snapshot.pendingAsk ? pendingAskQuestion(snapshot.pendingAsk) : null);
      setMessages(next.messages); setPage(next);
    } catch (cause) { setError(cause instanceof Error ? cause.message : String(cause)); }
    finally { setLoading(false); }
  }, [canLoad, conversationId, session.useProxy, session.apiBaseUrl, session.bearerToken, session.organizationId]);

  useEffect(() => { void reload(); }, [reload]);
  useEffect(() => () => abortRef.current?.abort(), []);
  useEffect(() => { endRef.current?.scrollIntoView({ behavior: "smooth", block: "end" }); }, [messages, stream]);

  async function loadOlder() {
    const before = messages[0]?.position;
    if (!before || !canLoad) return;
    setLoadingOlder(true);
    try {
      const next = await getThreadMessages({ ...base, threadId: conversationId, before, limit: 50 });
      setMessages((previous) => mergeMessages(previous, next.messages));
      setPage((previous) => previous ? { ...previous, hasMore: next.hasMore, authors: { ...next.authors, ...previous.authors } } : next);
    } catch (cause) { setError(cause instanceof Error ? cause.message : String(cause)); }
    finally { setLoadingOlder(false); }
  }

  async function submit(text: string, ask?: NonNullable<ReturnType<typeof pendingAskQuestion>>) {
    if (!canLoad || streaming || !text.trim()) return;
    const controller = new AbortController(); abortRef.current = controller;
    setStreaming(true); setError(null); setStream(emptyThreadStream);
    const onFrame = (frame: Parameters<typeof reduceThreadStream>[1]) => setStream((previous) => reduceThreadStream(previous, frame));
    const result = ask
      ? await answerThreadAsk({ ...base, threadId: conversationId, messageId: ask.messageId, callId: ask.callId, answer: text, model: model.trim() || undefined, signal: controller.signal, onFrame })
      : await sendThreadMessage({ ...base, threadId: conversationId, clientMessageId: crypto.randomUUID(), text, attachmentIds: attachments.map((attachment) => attachment.objectId), model: model.trim() || undefined, mode, signal: controller.signal, onFrame });
    abortRef.current = null; setStreaming(false);
    if (!result.ok) { setError(result.message); return; }
    setComposer(""); setAttachments([]); setPendingAsk(null); await reload();
  }

  async function stop() {
    if (!canLoad) return;
    const result = await interruptThread({ ...base, threadId: conversationId });
    if (!result.ok) setError(result.message);
  }

  const createProjectFromPlan = useCallback(async (body: CreateProjectFromBacklogBody): Promise<CreateProjectResult> => {
    const result = await apiFetch({ ...base, method: "POST", path: "/v1/projects/from-backlog", withOrgHeader: true, body });
    if (!result.ok) return { ok: false, error: apiErrorMessage(result) };
    const value = result.json && typeof result.json === "object" ? result.json as Record<string, unknown> : {};
    return {
      ok: true,
      projectId: typeof value.project_id === "string" ? value.project_id : "",
      name: typeof value.project_name === "string" ? value.project_name : "",
      tracker: typeof value.tracker_id === "string" ? value.tracker_id : "",
      ticketsCreated: typeof value.tickets_created === "number" ? value.tickets_created : 0,
      repositoriesCreated: Array.isArray(value.repositories_initialized) ? value.repositories_initialized.length : 0,
    };
  }, [session.useProxy, session.apiBaseUrl, session.bearerToken, session.organizationId]);

  const heading = title?.trim() || (conversationId ? `Conversation ${conversationId.slice(0, 8)}…` : "Conversation");
  return <div className="wb-stack wb-stack-sm">
    <div className="flex flex-wrap items-center justify-between gap-3">
      <GuidedBreadcrumb items={[{ label: "Chat", to: "/app/chat" }, { label: heading, current: true }]} />
      <RefreshButton loading={loading} disabled={!canLoad} onClick={() => void reload()} />
    </div>
    {!canLoad ? <SessionGate requirement={session.signedIn ? "org" : "bearer"} /> : null}
    {error ? <p className="text-sm text-red-800" role="alert">{error}</p> : null}
    <div className="wb-chat"><div className="wb-chat-thread" aria-live="polite" aria-relevant="additions text">
      <AsyncFeedback canLoad={canLoad} status={loading ? "loading" : error ? "err" : "ok"} error={error ?? ""} empty={messages.length === 0 && !streaming ? <p className="wb-chat-empty">Start the conversation.</p> : undefined} />
      {page?.hasMore ? <WbButton type="button" disabled={loadingOlder} onClick={() => void loadOlder()}>{loadingOlder ? "Loading…" : "Load earlier messages"}</WbButton> : null}
      {messages.map((message) => {
        const card = message.type === "tool_result" ? parseThreadResultCard(message.view) : null;
        return <div key={message.id}>
          <ChatMessageBubble role={message.type === "user" ? "user" : message.type === "tool_result" ? "tool_result" : "assistant"} content={viewText(message)} attachments={message.attachments} createdAt={message.publishedAt ?? message.createdAt} toolCalls={viewToolCalls(message)} author={message.author.kind === "user" ? (message.author.id ? page?.authors[message.author.id]?.email ?? "User" : "User") : message.author.kind === "agent" ? "Agent" : "System"} />
          {card && !dismissedCards.has(message.id) ? card.kind === "plan_backlog" ? <PlanCanvasCard card={card} disabled={streaming} onCreateProject={createProjectFromPlan} onDismiss={() => setDismissedCards((previous) => new Set(previous).add(message.id))} /> : <ChatCard card={card} disabled={streaming} onAnswer={(answer) => void submit(answer)} /> : null}
        </div>;
      })}
      {stream.messages.map((message) => <ChatMessageBubble key={message.id} role="assistant-stream" content={message.text} toolCalls={message.toolCalls} streaming={!message.committedPosition && streaming} />)}
      {stream.turnEnds.map((turn, index) => <p key={`${turn.turnId}-${index}`} className="wb-session-turn-done" role="status">Turn {turn.status}{turn.stopReason ? ` · ${turn.stopReason}` : ""}</p>)}
      {stream.error ? <p className="text-sm text-red-800" role="alert">{stream.error}</p> : null}
      {pendingAsk && !streaming ? <ChatAskPanel question={pendingAsk} disabled={!canLoad} onAnswer={(answer) => void submit(answer, pendingAsk)} /> : null}
      <div ref={endRef} className="h-px" />
    </div><div className="wb-chat-composer"><form className="wb-chat-composer-form" onSubmit={(event) => { event.preventDefault(); void submit(composer); }}>
      <div className="wb-chat-modes" role="radiogroup" aria-label="Chat mode">
        {(["default", "plan"] as const).map((value) => <button key={value} type="button" role="radio" aria-checked={mode === value} className={`wb-chat-mode${mode === value ? " wb-chat-mode-active" : ""}`} disabled={streaming} onClick={() => setMode(value)}>{value === "default" ? "Default" : "Plan"}</button>)}
      </div>
      <ComposerAttachments session={{ ...base, withOrgHeader: true }} threadId={conversationId} attachments={attachments} onChange={setAttachments} onError={setAttachmentError} disabled={!canLoad || streaming} />
      <div className="wb-chat-composer-row"><WbTextarea id="chat-composer" className="wb-chat-composer-input" rows={2} value={composer} onChange={(event) => setComposer(event.target.value)} placeholder="Message…" disabled={!canLoad || streaming || Boolean(pendingAsk)} /><div className="flex shrink-0 flex-col gap-2"><WbButton type="submit" variant="primary" disabled={!canLoad || streaming || Boolean(pendingAsk) || !composer.trim()}>Send</WbButton>{streaming ? <WbButton type="button" onClick={() => void stop()}>Stop</WbButton> : null}</div></div>
      <details className="wb-chat-advanced"><summary>Model override</summary><FormField label="Model" htmlFor="chat-model"><WbInput id="chat-model" value={model} onChange={(event) => setModel(event.target.value)} disabled={streaming} /></FormField></details>
      {attachmentError ? <p className="text-sm text-red-800" role="alert">{attachmentError}</p> : null}
    </form></div></div>
    <p className="text-xs text-ink-subtle"><Link to="/app/chat" className="font-medium text-primary hover:underline">← All conversations</Link></p>
  </div>;
}
