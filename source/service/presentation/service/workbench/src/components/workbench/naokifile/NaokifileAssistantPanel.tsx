import { useEffect, useState } from "react";

import { WbButton } from "@/components/workbench/WbButton";
import { apiErrorMessage } from "@/lib/api";
import {
  createNaokifileThread,
  createNaokifileThreadMessage,
  listNaokifileThreadMessages,
  listNaokifileThreads,
  type NaokifileApiEnv,
} from "@/lib/naokifileApi";

type ThreadRow = { thread_id: string; created_at?: string };
type MessageRow = {
  id: string;
  role?: string;
  message?: string;
  content?: string;
  created_at?: string;
};

type Props = {
  env: NaokifileApiEnv;
  projectId: string;
  repositoryId: string;
};

function messageText(row: MessageRow): string {
  if (typeof row.message === "string" && row.message.trim()) return row.message;
  if (typeof row.content === "string" && row.content.trim()) return row.content;
  return "";
}

export function NaokifileAssistantPanel({ env, projectId, repositoryId }: Props) {
  const [threads, setThreads] = useState<ThreadRow[]>([]);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [messages, setMessages] = useState<MessageRow[]>([]);
  const [composer, setComposer] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState<"create" | "load" | "send" | null>(null);

  const loadThreads = async (preferId?: string) => {
    setBusy("load");
    setError(null);
    try {
      const result = await listNaokifileThreads(env, projectId, repositoryId);
      if (!result.ok) {
        setError(apiErrorMessage(result));
        return;
      }
      const list =
        result.json && typeof result.json === "object" && Array.isArray((result.json as { threads?: unknown }).threads)
          ? ((result.json as { threads: ThreadRow[] }).threads ?? [])
          : [];
      setThreads(list);
      const nextId = preferId ?? selectedId ?? list[0]?.thread_id ?? null;
      setSelectedId(nextId);
      if (nextId) await loadMessages(nextId);
      else setMessages([]);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Could not load threads.");
    } finally {
      setBusy(null);
    }
  };

  const loadMessages = async (threadId: string) => {
    const result = await listNaokifileThreadMessages(env, projectId, repositoryId, threadId);
    if (!result.ok) {
      setError(apiErrorMessage(result));
      setMessages([]);
      return;
    }
    const payload = result.json;
    const rows = Array.isArray(payload)
      ? payload
      : payload && typeof payload === "object" && Array.isArray((payload as { messages?: unknown }).messages)
        ? (payload as { messages: MessageRow[] }).messages
        : payload && typeof payload === "object" && Array.isArray((payload as { items?: unknown }).items)
          ? (payload as { items: MessageRow[] }).items
          : [];
    setMessages(rows as MessageRow[]);
  };

  useEffect(() => {
    void loadThreads();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [projectId, repositoryId, env.organizationId, env.bearerToken]);

  const handleCreate = async () => {
    setBusy("create");
    setError(null);
    try {
      const result = await createNaokifileThread(env, projectId, repositoryId, "Lab assistant");
      if (!result.ok) {
        setError(apiErrorMessage(result));
        return;
      }
      const threadId =
        result.json && typeof result.json === "object"
          ? String((result.json as { thread_id?: unknown }).thread_id ?? "")
          : "";
      if (!threadId) {
        setError("Thread created but response had no thread_id.");
        return;
      }
      await loadThreads(threadId);
      setComposer("Help me improve this NAOKIFILE for the current repository.");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Could not create thread.");
    } finally {
      setBusy(null);
    }
  };

  const handleSend = async () => {
    const text = composer.trim();
    if (!selectedId || !text) return;
    setBusy("send");
    setError(null);
    try {
      const result = await createNaokifileThreadMessage(env, projectId, repositoryId, selectedId, text);
      if (!result.ok) {
        setError(apiErrorMessage(result));
        return;
      }
      setComposer("");
      await loadMessages(selectedId);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : "Could not send message.");
    } finally {
      setBusy(null);
    }
  };

  return (
    <section className="wb-card wb-card-pad space-y-3">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div>
          <h3 className="font-semibold text-ink">Assistant</h3>
          <p className="text-sm text-ink-muted">
            Threads are durable. New thread opens a composer here — post notes now; agentic SSE can attach later on the same thread.
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <WbButton type="button" disabled={busy !== null} onClick={() => void loadThreads()}>
            Refresh
          </WbButton>
          <WbButton type="button" variant="primary" disabled={busy !== null} onClick={() => void handleCreate()}>
            {busy === "create" ? "Creating…" : "New thread"}
          </WbButton>
        </div>
      </div>

      {error ? <p role="alert" className="text-sm text-red-700">{error}</p> : null}

      {threads.length === 0 ? (
        <p className="text-sm text-ink-muted">No threads yet. Create one to start the conversation surface.</p>
      ) : (
        <div className="flex flex-wrap gap-2">
          {threads.map((thread) => (
            <button
              key={thread.thread_id}
              type="button"
              className={`rounded-md border px-2 py-1 text-xs ${
                selectedId === thread.thread_id ? "border-primary bg-mint-50 text-ink" : "border-border text-ink-secondary"
              }`}
              onClick={() => {
                setSelectedId(thread.thread_id);
                void loadMessages(thread.thread_id);
              }}
            >
              <code>{thread.thread_id.slice(0, 8)}</code>
              {thread.created_at ? <span className="ml-1 text-ink-muted">{thread.created_at.slice(0, 10)}</span> : null}
            </button>
          ))}
        </div>
      )}

      {selectedId ? (
        <>
          <div className="max-h-72 space-y-2 overflow-y-auto rounded-md border border-border bg-surface p-3">
            {messages.length === 0 ? (
              <p className="text-sm text-ink-muted">No messages yet. Write below and send.</p>
            ) : (
              messages.map((row) => (
                <article key={row.id} className="rounded-md border border-border bg-white p-2 text-sm">
                  <div className="mb-1 text-xs font-medium uppercase tracking-wide text-ink-muted">
                    {row.role ?? "message"}
                  </div>
                  <p className="whitespace-pre-wrap text-ink">{messageText(row) || "(empty)"}</p>
                </article>
              ))
            )}
          </div>
          <label className="block space-y-1">
            <span className="text-xs font-medium text-ink-secondary">Message</span>
            <textarea
              value={composer}
              onChange={(event) => setComposer(event.target.value)}
              rows={3}
              className="w-full rounded-md border border-border bg-surface p-2 text-sm text-ink outline-none focus:ring-2 focus:ring-ring/30"
              placeholder="Describe the change you want in the NAOKIFILE…"
            />
          </label>
          <WbButton type="button" variant="primary" disabled={busy !== null || !composer.trim()} onClick={() => void handleSend()}>
            {busy === "send" ? "Sending…" : "Send message"}
          </WbButton>
        </>
      ) : null}
    </section>
  );
}
