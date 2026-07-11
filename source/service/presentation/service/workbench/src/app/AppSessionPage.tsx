import { useCallback, useEffect, useRef, useState } from "react";
import { Link, useParams } from "react-router-dom";

import { Callout } from "@/components/workbench/Callout";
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
  openEnvironment,
  parseEnvironmentEndpoints,
  pickEntryEndpoint,
} from "@/lib/environmentSession";
import { parseSessionThreadItems, type SessionThreadItem } from "@/lib/sessionContent";
import { sendSessionMessage } from "@/lib/sessionSse";
import {
  emptySessionStream,
  reduceSessionStream,
  sessionStreamVisible,
  type SessionStreamState,
} from "@/lib/sessionStreamState";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";

function turnFinishedLabel(stopReason: string, message?: string): string {
  const detail = message?.trim();
  switch (stopReason) {
    case "DONE":
      return "Turn finished — Naoki is idle. Send another message when ready.";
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
  hostPort: number;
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
      hostPort: entry.port,
      origin: entry.url,
    };
  }
  return null;
}

function parseMessageItems(json: unknown): SessionThreadItem[] {
  if (!json || typeof json !== "object") {
    return [];
  }
  const body = json as Record<string, unknown>;
  const rawItems = Array.isArray(body.items) ? body.items : [];
  const rows: Array<{ id: string; author: string; message: string; createdAt: string }> = [];
  for (const raw of rawItems) {
    if (!raw || typeof raw !== "object") continue;
    const m = raw as Record<string, unknown>;
    if (typeof m.id === "string" && typeof m.message === "string") {
      rows.push({
        id: m.id,
        author: typeof m.author === "string" ? m.author : "AGENT",
        message: m.message,
        createdAt: typeof m.createdAt === "string" ? m.createdAt : "",
      });
    }
  }
  return parseSessionThreadItems(rows);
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
  const [turnNote, setTurnNote] = useState<string | null>(null);
  const [preview, setPreview] = useState<PreviewTarget | null>(null);
  const threadEndRef = useRef<HTMLDivElement | null>(null);
  const busyRef = useRef(false);
  const serverBusyRef = useRef(false);

  const canLoad = signedIn && orgReady && Boolean(ticketId);

  const refreshSessionMeta = useCallback(async () => {
    if (!canLoad) {
      return;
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
      return;
    }
    const s = sess.json && typeof sess.json === "object" ? (sess.json as Record<string, unknown>) : {};
    if (typeof s.name === "string") {
      setName(s.name);
    }
    if (typeof s.status === "string") {
      setStatus(s.status);
    }
    if (s.sendInProgress === true) {
      if (!busyRef.current) {
        serverBusyRef.current = true;
        setBusy(true);
        busyRef.current = true;
        setActivity("Agent turn in progress (reconnecting…)");
      }
      return;
    }
    if (serverBusyRef.current) {
      serverBusyRef.current = false;
      busyRef.current = false;
      setBusy(false);
      setActivity(null);
      setTurnNote("Turn finished — Naoki is idle. Send another message when ready.");
      return;
    }
    if (!busyRef.current) {
      setTurnNote((prev) => prev ?? "Naoki is idle. Send a message when ready.");
    }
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

  const refreshMessages = useCallback(async () => {
    if (!canLoad) {
      return;
    }
    const msgs = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: `/v1/sessions/${encodeURIComponent(ticketId)}/messages?limit=200`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (!msgs.ok) {
      return;
    }
    // Never replace the thread with server rows while the live turn is on screen.
    if (busyRef.current) {
      return;
    }
    setItems(parseMessageItems(msgs.json));
  }, [canLoad, useProxy, apiBaseUrl, bearerToken, organizationId, ticketId]);

  const refresh = useCallback(async () => {
    if (!canLoad) {
      return;
    }
    setError(null);
    await Promise.all([refreshSessionMeta(), refreshMessages(), refreshPreview()]);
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
    if (!content || busy || !canLoad) {
      return;
    }
    busyRef.current = true;
    setBaselineItems(items);
    setBusy(true);
    setStream(emptySessionStream);
    setActivity(null);
    setError(null);
    setTurnNote(null);
    setPendingUser(content);
    setDraft("");

    let stopReason = "DONE";
    let stopMessage = "";
    const result = await sendSessionMessage({
      useProxy,
      apiBaseUrl,
      ticketId,
      bearerToken,
      organizationId,
      content,
      onFrame: (frame) => {
        setStream((prev) => reduceSessionStream(prev, frame));
        if (frame.event === "environment_booting") {
          setActivity("Preparing workspace…");
        }
        if (frame.event === "environment_ready") {
          setActivity(null);
          // Preview only — never reload messages mid-turn (that duplicated the thread).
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
              stopReason = data.stop_reason;
            }
            if (typeof data.message === "string" && data.message.trim()) {
              stopMessage = data.message.trim();
            }
          }
          setTurnNote(turnFinishedLabel(stopReason, stopMessage));
        }
      },
    });

    // Drop live overlays before hydrating from the server — one timeline only.
    setPendingUser(null);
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
    setTurnNote(turnFinishedLabel(stopReason, stopMessage));
    if (stopReason === "PROVIDER_ERROR" && stopMessage) {
      setError(stopMessage);
    }
    await refresh();
    setBaselineItems([]);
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
        preview.hostPort,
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

          {pendingUser ? <SessionProseBubble role="user" text={pendingUser} /> : null}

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

          <div ref={threadEndRef} />
        </div>

        <form className="mt-4 space-y-3" onSubmit={(e) => void onSend(e)}>
          <WbTextarea
            rows={3}
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            placeholder="Message Naoki…"
            disabled={busy || terminal}
          />
          <div className="flex flex-wrap items-center gap-3">
            <WbButton type="submit" variant="primary" disabled={busy || terminal || !draft.trim()}>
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
        </form>
      </GuidedSection>
    </div>
  );
}
