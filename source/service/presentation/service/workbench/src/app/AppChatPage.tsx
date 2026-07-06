import { useCallback, useState } from "react";
import { Link, useNavigate } from "react-router-dom";

import { AsyncFeedback } from "@/components/workbench/AsyncFeedback";
import { Callout } from "@/components/workbench/Callout";
import { DataTable } from "@/components/workbench/DataTable";
import { FormField, WbInput } from "@/components/workbench/FormField";
import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { SessionGate } from "@/components/workbench/SessionGate";
import { WbButton } from "@/components/workbench/WbButton";
import { parseChatConversation, parseChatConversations } from "@/lib/chatParsers";
import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useAsyncList } from "@/lib/useAsyncList";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";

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

function conversationLabel(title: string | null, id: string): string {
  const t = title?.trim();
  if (t) {
    return t;
  }
  return `Conversation ${id.slice(0, 8)}…`;
}

export function AppChatPage() {
  const navigate = useNavigate();
  const { useProxy, apiBaseUrl, bearerToken, organizationId, signedIn, orgReady } =
    useWorkbenchSession();

  const [title, setTitle] = useState("");
  const [createBusy, setCreateBusy] = useState(false);
  const [createMsg, setCreateMsg] = useState<string | null>(null);
  const [showArchived, setShowArchived] = useState(false);

  const canLoad = signedIn && orgReady;

  const loadConversations = useCallback(async () => {
    const q = showArchived ? "?archived=true" : "";
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: `/v1/chat/conversations${q}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (!res.ok) {
      throw new Error(apiErrorMessage(res));
    }
    return parseChatConversations(res.json);
  }, [useProxy, apiBaseUrl, bearerToken, organizationId, showArchived]);

  const { items: conversations, status: listStatus, error, refresh, loading } = useAsyncList({
    enabled: canLoad,
    load: loadConversations,
  });

  const chatDisabled = listStatus === "err" && (error?.includes("404") ?? false);

  async function createConversation(e: React.FormEvent) {
    e.preventDefault();
    if (!canLoad) {
      setCreateMsg("Sign in and pick an organization.");
      return;
    }
    setCreateBusy(true);
    setCreateMsg(null);
    const trimmed = title.trim();
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: "/v1/chat/conversations",
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body: trimmed ? { title: trimmed } : {},
    });
    setCreateBusy(false);
    if (!res.ok) {
      setCreateMsg(apiErrorMessage(res));
      return;
    }
    const created = parseChatConversation(res.json);
    setTitle("");
    await refresh();
    if (created?.id) {
      navigate(`/app/chat/${encodeURIComponent(created.id)}`);
    }
  }

  return (
    <div className="wb-stack">
      <GuidedPageIntro
        title="Assistant chat"
        description="Conversations scoped to your organization. Pick one or start a new thread."
      />

      {chatDisabled ? (
        <Callout tone="warning">
          Chat routes returned 404 — enable <code className="text-xs">INTERNAL__CHAT__ENABLED=true</code> in the
          presentation service and restart the API.
        </Callout>
      ) : null}

      <GuidedSection title="New conversation" divided>
        <form className="grid max-w-2xl gap-4" onSubmit={(e) => void createConversation(e)}>
          <FormField label="Title (optional)" htmlFor="chat-title">
            <WbInput
              id="chat-title"
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder="Sprint planning"
            />
          </FormField>
          <WbButton type="submit" disabled={!canLoad || createBusy} variant="primary" className="w-fit">
            {createBusy ? "Creating…" : "Create conversation"}
          </WbButton>
        </form>
        {createMsg ? (
          <p className="text-sm text-ink-secondary" role="status">
            {createMsg}
          </p>
        ) : null}
      </GuidedSection>

      <GuidedSection
        title="Conversations"
        actions={
          <div className="flex flex-wrap items-center gap-2">
            <label className="flex items-center gap-2 text-sm text-ink-secondary">
              <input
                type="checkbox"
                checked={showArchived}
                onChange={(e) => setShowArchived(e.target.checked)}
              />
              Archived
            </label>
            <RefreshButton loading={loading} disabled={!canLoad} onClick={() => void refresh()} />
          </div>
        }
      >
        <AsyncFeedback
          canLoad={canLoad}
          gate={<SessionGate requirement="org" />}
          status={listStatus}
          error={error}
          empty={
            conversations.length === 0 ? (
              <p className="text-sm text-ink-secondary">No conversations yet.</p>
            ) : undefined
          }
        />

        {conversations.length > 0 ? (
          <DataTable>
            <thead>
              <tr>
                <th>Title</th>
                <th>Updated</th>
                <th>Id</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {conversations.map((row) => (
                <tr key={row.id}>
                  <td className="font-medium text-ink">
                    {conversationLabel(row.title, row.id)}
                  </td>
                  <td className="text-sm text-ink-muted">
                    <time dateTime={row.updatedAt}>{formatWhen(row.updatedAt)}</time>
                  </td>
                  <td>
                    <code className="text-xs text-ink-subtle">{row.id}</code>
                  </td>
                  <td className="text-right">
                    <Link
                      to={`/app/chat/${encodeURIComponent(row.id)}`}
                      className="font-medium text-primary hover:underline"
                    >
                      Open
                    </Link>
                  </td>
                </tr>
              ))}
            </tbody>
          </DataTable>
        ) : null}
      </GuidedSection>
    </div>
  );
}
