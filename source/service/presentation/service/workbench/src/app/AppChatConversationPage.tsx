import { useCallback, useEffect, useRef, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";

import { AsyncFeedback } from "@/components/workbench/AsyncFeedback";
import { ChatAskPanel } from "@/components/workbench/ChatAskPanel";
import { ChatCard } from "@/components/workbench/ChatCard";
import { ChatMessageBubble } from "@/components/workbench/ChatMessageBubble";
import {
  PlanCanvasCard,
  type CreateProjectResult,
} from "@/components/workbench/PlanCanvasCard";
import { IntegrationSetupCard } from "@/components/workbench/IntegrationSetupCard";
import { SessionRedirectCard } from "@/components/workbench/SessionRedirectCard";
import { FormField, WbInput, WbTextarea } from "@/components/workbench/FormField";
import { GuidedBreadcrumb } from "@/components/workbench/GuidedBreadcrumb";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { SessionGate } from "@/components/workbench/SessionGate";
import { WbButton } from "@/components/workbench/WbButton";
import { parseAskUserFrame, type AskUserQuestion } from "@/lib/chatAsk";
import {
  parseChatCardFrame,
  type ChatCard as ChatCardModel,
  type CreateProjectFromBacklogBody,
} from "@/lib/chatCards";
import { CHAT_MODES, DEFAULT_CHAT_MODE, chatModeHint, type ChatMode } from "@/lib/chatModes";
import { chatMessagePreview } from "@/lib/chatContent";
import { parseChatConversation, parseChatMessages } from "@/lib/chatParsers";
import { sendChatMessage } from "@/lib/chatSse";
import {
  emptyChatStream,
  reduceChatStream,
  streamBubbleVisible,
  type ChatStreamState,
} from "@/lib/chatStreamState";
import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useAsyncList } from "@/lib/useAsyncList";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";

export function AppChatConversationPage() {
  const { conversationId: rawId } = useParams();
  const conversationId = rawId?.trim() ?? "";
  const navigate = useNavigate();

  const openSession = useCallback(
    (projectId: string, trackerId: string, ticketId: string) => {
      if (!projectId || !trackerId || !ticketId) {
        return;
      }
      navigate(
        `/app/projects/${encodeURIComponent(projectId)}/trackers/${encodeURIComponent(trackerId)}/sessions/${encodeURIComponent(ticketId)}`,
      );
    },
    [navigate],
  );

  const { useProxy, apiBaseUrl, bearerToken, organizationId, signedIn, orgReady } =
    useWorkbenchSession();

  const canLoad = signedIn && orgReady && conversationId !== "";
  const abortRef = useRef<AbortController | null>(null);
  const threadEndRef = useRef<HTMLDivElement | null>(null);

  const [conversationTitle, setConversationTitle] = useState<string | null>(null);
  const [metaError, setMetaError] = useState<string | null>(null);
  const [composer, setComposer] = useState("");
  const [model, setModel] = useState("");
  const [mode, setMode] = useState<ChatMode>(DEFAULT_CHAT_MODE);
  const [streaming, setStreaming] = useState(false);
  const [sendError, setSendError] = useState<string | null>(null);
  const [stream, setStream] = useState<ChatStreamState>(emptyChatStream);
  const [pendingUserText, setPendingUserText] = useState<string | null>(null);
  const [pendingQuestion, setPendingQuestion] = useState<AskUserQuestion | null>(null);
  const [pendingCard, setPendingCard] = useState<ChatCardModel | null>(null);

  const loadConversation = useCallback(async () => {
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: `/v1/chat/conversations/${encodeURIComponent(conversationId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (!res.ok) {
      throw new Error(apiErrorMessage(res));
    }
    const row = parseChatConversation(res.json);
    if (!row) {
      throw new Error("Invalid conversation response.");
    }
    setConversationTitle(row.title);
    return row;
  }, [useProxy, apiBaseUrl, bearerToken, organizationId, conversationId]);

  useEffect(() => {
    if (!canLoad) {
      setMetaError(null);
      setConversationTitle(null);
      return;
    }
    let cancelled = false;
    void (async () => {
      try {
        await loadConversation();
        if (!cancelled) {
          setMetaError(null);
        }
      } catch (err) {
        if (!cancelled) {
          setMetaError(err instanceof Error ? err.message : String(err));
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [canLoad, loadConversation]);

  const loadMessages = useCallback(async () => {
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: `/v1/chat/conversations/${encodeURIComponent(conversationId)}/messages?limit=200`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (!res.ok) {
      throw new Error(apiErrorMessage(res));
    }
    return parseChatMessages(res.json);
  }, [useProxy, apiBaseUrl, bearerToken, organizationId, conversationId]);

  const { items: messages, status: listStatus, error, refresh, loading } = useAsyncList({
    enabled: canLoad,
    load: loadMessages,
  });

  const createProjectFromPlan = useCallback(
    async (body: CreateProjectFromBacklogBody): Promise<CreateProjectResult> => {
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "POST",
        path: "/v1/projects/from-backlog",
        bearerToken,
        organizationId,
        withOrgHeader: true,
        body,
      });
      if (!res.ok) {
        return { ok: false, error: apiErrorMessage(res) };
      }
      const row = (res.json ?? {}) as Record<string, unknown>;
      const repositories = Array.isArray(row.repositories_initialized) ? row.repositories_initialized : [];
      return {
        ok: true,
        projectId: typeof row.project_id === "string" ? row.project_id : "",
        name: typeof row.project_name === "string" ? row.project_name : "",
        tracker: typeof row.tracker_id === "string" ? row.tracker_id : "",
        ticketId: typeof row.ticket_id === "string" ? row.ticket_id : "",
        ticketKind: typeof row.ticket_kind === "string" ? row.ticket_kind : "",
        ticketsCreated: typeof row.tickets_created === "number" ? row.tickets_created : 0,
        repositoriesCreated: repositories.length,
      };
    },
    [useProxy, apiBaseUrl, bearerToken, organizationId],
  );

  const showPendingUser =
    pendingUserText !== null &&
    !messages.some(
      (m) => m.role === "user" && chatMessagePreview(m.content, m.role).trim() === pendingUserText,
    );

  const showStreamBubble = streaming || streamBubbleVisible(stream, streaming);

  useEffect(() => {
    threadEndRef.current?.scrollIntoView({ behavior: "smooth", block: "end" });
  }, [
    messages,
    showPendingUser,
    showStreamBubble,
    stream.text,
    stream.toolCalls.length,
    pendingQuestion,
    pendingCard,
  ]);

  useEffect(() => {
    return () => {
      abortRef.current?.abort();
    };
  }, []);

  function handleSend(e: React.FormEvent) {
    e.preventDefault();
    void submit(composer.trim());
  }

  async function submit(text: string) {
    if (!canLoad || !text || streaming) {
      return;
    }

    abortRef.current?.abort();
    const ac = new AbortController();
    abortRef.current = ac;

    setStreaming(true);
    setSendError(null);
    setPendingUserText(text);
    setPendingQuestion(null);
    setPendingCard(null);
    setComposer("");
    setStream(emptyChatStream);

    const result = await sendChatMessage({
      useProxy,
      apiBaseUrl,
      conversationId,
      bearerToken,
      organizationId,
      content: text,
      model: model.trim() || undefined,
      mode,
      signal: ac.signal,
      onFrame: (frame) => {
        setStream((prev) => reduceChatStream(prev, frame));
        const question = parseAskUserFrame(frame);
        if (question) {
          setPendingQuestion(question);
        }
        const card = parseChatCardFrame(frame);
        if (card) {
          setPendingCard(card);
        }
        if (frame.event === "tool_call_started" || frame.event === "tool_call_finished") {
          void refresh();
        }
      },
    });

    setStreaming(false);
    abortRef.current = null;

    if (!result.ok) {
      if (ac.signal.aborted) {
        setSendError("Cancelled.");
      } else {
        setSendError(result.message);
      }
      setStream(emptyChatStream);
      setPendingUserText(null);
      setComposer(text);
      return;
    }

    setStream(emptyChatStream);
    setPendingUserText(null);
    await refresh();
    try {
      await loadConversation();
      setMetaError(null);
    } catch (err) {
      setMetaError(err instanceof Error ? err.message : String(err));
    }
  }

  function cancelSend() {
    abortRef.current?.abort();
  }

  const heading =
    conversationTitle?.trim() ||
    (conversationId ? `Conversation ${conversationId.slice(0, 8)}…` : "Conversation");

  return (
    <div className="wb-stack wb-stack-sm">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <GuidedBreadcrumb
          items={[
            { label: "Chat", to: "/app/chat" },
            { label: heading, current: true },
          ]}
        />
        <RefreshButton loading={loading} disabled={!canLoad} onClick={() => void refresh()} />
      </div>

      {!conversationId ? (
        <p className="text-sm text-red-800" role="alert">
          Missing conversation id.
        </p>
      ) : null}

      {metaError ? (
        <p className="text-sm text-red-800" role="alert">
          {metaError}
        </p>
      ) : null}

      {!canLoad ? <SessionGate requirement={signedIn ? "org" : "bearer"} /> : null}

      <div className="wb-chat">
        <div className="wb-chat-thread" aria-live="polite" aria-relevant="additions text">
          <AsyncFeedback
            canLoad={canLoad}
            status={listStatus}
            error={error}
            empty={
              messages.length === 0 && !showPendingUser && !showStreamBubble ? (
                <p className="wb-chat-empty">
                  Start the conversation — ask about your workspace, or have the assistant create, update, and move
                  tickets, projects, agents, and directives.
                </p>
              ) : undefined
            }
          />

          {messages.map((m) => (
            <ChatMessageBubble
              key={m.id}
              role={m.role}
              content={chatMessagePreview(m.content, m.role)}
              createdAt={m.createdAt}
              interrupted={m.interrupted}
            />
          ))}

          {showPendingUser && pendingUserText ? (
            <ChatMessageBubble role="user" content={pendingUserText} />
          ) : null}

          {showStreamBubble ? (
            <ChatMessageBubble
              role="assistant-stream"
              content={stream.text}
              streaming={streaming}
              toolCalls={stream.toolCalls}
              error={stream.error}
            />
          ) : null}

          {pendingCard ? (
            pendingCard.kind === "plan_backlog" ? (
              <PlanCanvasCard
                card={pendingCard}
                disabled={!canLoad || streaming}
                onCreateProject={createProjectFromPlan}
                onOpenSession={openSession}
                onDismiss={() => setPendingCard(null)}
              />
            ) : pendingCard.kind === "session_redirect" ? (
              <SessionRedirectCard card={pendingCard} onOpen={openSession} />
            ) : pendingCard.kind === "integration_setup" ? (
              <IntegrationSetupCard
                card={pendingCard}
                env={{ useProxy, apiBaseUrl, bearerToken, organizationId }}
                disabled={!canLoad || streaming}
                onDismiss={() => setPendingCard(null)}
              />
            ) : (
              <ChatCard
                card={pendingCard}
                disabled={!canLoad || streaming}
                onAnswer={(text) => void submit(text)}
              />
            )
          ) : null}

          {pendingQuestion && !streaming ? (
            <ChatAskPanel
              question={pendingQuestion}
              disabled={!canLoad}
              onAnswer={(text) => void submit(text)}
            />
          ) : null}

          <div ref={threadEndRef} className="h-px shrink-0" aria-hidden />
        </div>

        <div className="wb-chat-composer">
          <form className="wb-chat-composer-form" onSubmit={(e) => void handleSend(e)}>
            <div className="wb-chat-modes" role="radiogroup" aria-label="Chat mode">
              {CHAT_MODES.map((m) => (
                <button
                  key={m.value}
                  type="button"
                  role="radio"
                  aria-checked={mode === m.value}
                  title={m.hint}
                  className={`wb-chat-mode${mode === m.value ? " wb-chat-mode-active" : ""}`}
                  disabled={streaming}
                  onClick={() => setMode(m.value)}
                >
                  {m.label}
                </button>
              ))}
              <span className="wb-chat-mode-hint">{chatModeHint(mode)}</span>
            </div>
            <div className="wb-chat-composer-row">
              <WbTextarea
                id="chat-composer"
                className="wb-chat-composer-input"
                rows={2}
                value={composer}
                onChange={(e) => setComposer(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter" && !e.shiftKey) {
                    e.preventDefault();
                    void handleSend(e);
                  }
                }}
                placeholder="Message… (Enter to send, Shift+Enter for newline)"
                disabled={!canLoad || streaming}
              />
              <div className="flex shrink-0 flex-col gap-2">
                <WbButton
                  type="submit"
                  variant="primary"
                  disabled={!canLoad || streaming || composer.trim() === ""}
                >
                  {streaming ? "…" : "Send"}
                </WbButton>
                {streaming ? (
                  <WbButton type="button" onClick={cancelSend}>
                    Stop
                  </WbButton>
                ) : null}
              </div>
            </div>

            <details className="wb-chat-advanced">
              <summary>Model override</summary>
              <FormField
                label="Model"
                htmlFor="chat-model"
                hint="Provider-prefixed id. Empty uses INTERNAL__CHAT__DEFAULT_MODEL."
              >
                <WbInput
                  id="chat-model"
                  value={model}
                  onChange={(e) => setModel(e.target.value)}
                  placeholder="deepseek/deepseek-v4-flash"
                  disabled={!canLoad || streaming}
                />
              </FormField>
            </details>

            {sendError ? (
              <p className="text-sm text-red-800" role="alert">
                {sendError}
              </p>
            ) : null}
          </form>
        </div>
      </div>

      <p className="text-xs text-ink-subtle">
        <Link to="/app/chat" className="font-medium text-primary hover:underline">
          ← All conversations
        </Link>
      </p>
    </div>
  );
}
