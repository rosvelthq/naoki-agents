import { useCallback, useEffect, useMemo, useState } from "react";
import { ExternalLink, RotateCw } from "lucide-react";

import { GuidedSection } from "@/components/workbench/GuidedSection";
import { InputStyleWrapper } from "@/components/workbench/InputStyleWrapper";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { WbButton } from "@/components/workbench/WbButton";
import { InputGroupInput } from "@/components/ui/input-group";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { apiErrorMessage, apiFetch } from "@/lib/api";
import {
  BROADCAST_KIND_ENVIRONMENT_CHANGED,
  type EnvironmentChangedBroadcastData,
} from "@/lib/broadcastEvents";
import {
  endpointKey,
  environmentOriginPrefix,
  environmentPathDraft,
  environmentPathFromDraft,
  openEnvironment,
  parseEnvironmentEndpoints,
  pickEntryEndpoint,
  type EnvironmentEndpoint,
} from "@/lib/environmentSession";
import { usePolling } from "@/lib/usePolling";
import { useTicketBroadcastChannel } from "@/lib/useTicketBroadcastChannel";

const POLL_INTERVAL_MS = 4_000;

type EnvironmentRow = {
  id: string;
  status: string;
  url: string;
  endpoints: EnvironmentEndpoint[];
  expiresAt?: string | null;
  createdAt: string;
  lastError?: string;
  errorSummary?: string;
};

type Props = {
  ticketId: string;
  useProxy: boolean;
  apiBaseUrl: string;
  bearerToken: string;
  organizationId: string;
};

function parseEnvironment(raw: unknown): EnvironmentRow | null {
  if (!raw || typeof raw !== "object") {
    return null;
  }
  const o = raw as Record<string, unknown>;
  const id = typeof o.id === "string" ? o.id : "";
  if (!id) {
    return null;
  }
  const lastError = typeof o.last_error === "string" ? o.last_error : undefined;
  const errorSummary =
    typeof o.error_summary === "string"
      ? o.error_summary
      : lastError
        ? lastError.split(/\r?\n/)[0]?.slice(0, 240)
        : undefined;
  return {
    id,
    status: typeof o.status === "string" ? o.status : "",
    url: typeof o.url === "string" ? o.url : "",
    endpoints: parseEnvironmentEndpoints(o.endpoints),
    expiresAt:
      typeof o.expires_at === "string"
        ? o.expires_at
        : o.expires_at === null
          ? null
          : undefined,
    createdAt:
      typeof o.created_at === "string"
        ? o.created_at
        : typeof o.createdAt === "string"
          ? o.createdAt
          : "",
    lastError,
    errorSummary,
  };
}

function mergeEnvironmentBroadcast(
  rows: EnvironmentRow[],
  data: EnvironmentChangedBroadcastData,
): EnvironmentRow[] {
  const idx = rows.findIndex((r) => r.id === data.environment_id);
  if (idx < 0) {
    return rows;
  }
  const next = [...rows];
  next[idx] = {
    ...next[idx],
    status: data.status || next[idx].status,
    lastError: data.last_error ?? (data.status === "ERROR" ? next[idx].lastError : undefined),
    errorSummary:
      data.error_summary ??
      (data.last_error ? data.last_error.split(/\r?\n/)[0]?.slice(0, 240) : undefined),
  };
  if (data.status !== "ERROR") {
    next[idx].lastError = data.last_error || undefined;
    next[idx].errorSummary = data.error_summary || undefined;
  }
  return next;
}

export function TicketEnvironmentsSection({
  ticketId,
  useProxy,
  apiBaseUrl,
  bearerToken,
  organizationId,
}: Props) {
  const [rows, setRows] = useState<EnvironmentRow[]>([]);
  const [loading, setLoading] = useState(false);
  const [acting, setActing] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [selectedEndpointKey, setSelectedEndpointKey] = useState<string | null>(null);
  const [uriDraft, setUriDraft] = useState("");
  const [uriApplied, setUriApplied] = useState("/");

  const environmentIframeName = useMemo(
    () => (selectedId ? `naoki-environment-${selectedId}` : "naoki-environment"),
    [selectedId],
  );

  const runningRows = useMemo(
    () => rows.filter((p) => p.status === "RUNNING" && p.endpoints.length > 0),
    [rows],
  );

  // STOPPING runs for over a minute. Without it here a destroy leaves the row frozen
  // on screen until the user reloads, which reads as the button having done nothing.
  const shouldPoll = useMemo(
    () =>
      rows.some(
        (p) => p.status === "BOOTING" || p.status === "REBOOTING" || p.status === "STOPPING",
      ),
    [rows],
  );

  const load = useCallback(async () => {
    if (!ticketId || !organizationId) {
      return;
    }
    setLoading(true);
    setError(null);
    try {
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path: `/v1/environments?ticket_id=${encodeURIComponent(ticketId)}`,
        bearerToken,
        organizationId,
        withOrgHeader: true,
      });
      if (!res.ok) {
        setError(apiErrorMessage(res));
        return;
      }
      const json = res.json;
      const items =
        json && typeof json === "object" && Array.isArray((json as { items?: unknown }).items)
          ? (json as { items: unknown[] }).items
          : [];
      const parsed = items.map(parseEnvironment).filter((r): r is EnvironmentRow => r !== null);
      setRows(parsed);
      setSelectedId((prev) => {
        if (prev && parsed.some((p) => p.id === prev && p.status === "RUNNING")) {
          return prev;
        }
        const first = parsed.find((p) => p.status === "RUNNING");
        return first?.id ?? null;
      });
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setLoading(false);
    }
  }, [ticketId, useProxy, apiBaseUrl, bearerToken, organizationId]);

  useEffect(() => {
    void load();
  }, [load]);

  usePolling(() => void load(), POLL_INTERVAL_MS, { enabled: shouldPoll });

  useTicketBroadcastChannel({
    ticketId,
    accessToken: bearerToken,
    enabled: Boolean(ticketId.trim() && bearerToken.trim()),
    onBroadcast: (kind, data) => {
      if (kind !== BROADCAST_KIND_ENVIRONMENT_CHANGED) {
        return;
      }
      setRows((prev) => mergeEnvironmentBroadcast(prev, data as EnvironmentChangedBroadcastData));
      const env = data as EnvironmentChangedBroadcastData;
      if (env.status === "RUNNING") {
        void load();
      }
      if (env.status !== "RUNNING") {
        setSelectedId((prev) => (prev === env.environment_id ? null : prev));
      }
    },
  });

  const selected = runningRows.find((p) => p.id === selectedId) ?? runningRows[0] ?? null;

  const activeEndpoint = useMemo(() => {
    if (!selected) {
      return null;
    }
    if (selectedEndpointKey) {
      const match = selected.endpoints.find((ep) => endpointKey(ep) === selectedEndpointKey);
      if (match) {
        return match;
      }
    }
    return pickEntryEndpoint(selected.endpoints);
  }, [selected, selectedEndpointKey]);

  useEffect(() => {
    if (!selected) {
      setSelectedEndpointKey(null);
      return;
    }
    const initial = pickEntryEndpoint(selected.endpoints);
    setSelectedEndpointKey(initial ? endpointKey(initial) : null);
  }, [selected?.id]);

  useEffect(() => {
    setUriDraft("");
    setUriApplied("/");
  }, [selected?.id, activeEndpoint?.port]);

  const loadEnvironmentInIframe = useCallback(
    (uri: string) => {
      if (!selected?.id || !activeEndpoint || !bearerToken.trim()) {
        return;
      }
      try {
        openEnvironment(
          selected.id,
          useProxy,
          apiBaseUrl,
          bearerToken,
          activeEndpoint.containerName,
          environmentIframeName,
          uri,
        );
      } catch (e) {
        setError(e instanceof Error ? e.message : String(e));
      }
    },
    [
      selected?.id,
      activeEndpoint,
      bearerToken,
      useProxy,
      apiBaseUrl,
      environmentIframeName,
    ],
  );

  useEffect(() => {
    loadEnvironmentInIframe(uriApplied);
  }, [loadEnvironmentInIframe, uriApplied]);

  const navigateEnvironment = useCallback(() => {
    const path = environmentPathFromDraft(uriDraft);
    setUriDraft(environmentPathDraft(path));
    setUriApplied(path);
  }, [uriDraft]);

  const openEnvironmentTab = useCallback(() => {
    if (!selected?.id || !activeEndpoint || !bearerToken.trim()) {
      return;
    }
    const path = environmentPathFromDraft(uriDraft);
    setUriDraft(environmentPathDraft(path));
    setUriApplied(path);
    try {
      openEnvironment(
        selected.id,
        useProxy,
        apiBaseUrl,
        bearerToken,
        activeEndpoint.containerName,
        "_blank",
        path,
      );
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    }
  }, [
    selected?.id,
    activeEndpoint,
    bearerToken,
    uriDraft,
    useProxy,
    apiBaseUrl,
  ]);

  const createEnvironment = async () => {
    setActing(true);
    setError(null);
    try {
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "POST",
        path: "/v1/environments",
        bearerToken,
        organizationId,
        withOrgHeader: true,
        body: { ticket_id: ticketId },
      });
      if (!res.ok) {
        setError(apiErrorMessage(res));
        return;
      }
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setActing(false);
    }
  };

  const destroyEnvironment = async (id: string) => {
    setActing(true);
    setError(null);
    try {
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "DELETE",
        path: `/v1/environments/${encodeURIComponent(id)}`,
        bearerToken,
        organizationId,
        withOrgHeader: true,
      });
      if (!res.ok) {
        setError(apiErrorMessage(res));
        return;
      }
      if (selectedId === id) {
        setSelectedId(null);
      }
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setActing(false);
    }
  };

  const rebootEnvironment = async (id: string, mode: "soft" | "hard") => {
    setActing(true);
    setError(null);
    try {
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "POST",
        path: `/v1/environments/${encodeURIComponent(id)}/reboot`,
        bearerToken,
        organizationId,
        withOrgHeader: true,
        body: { mode },
      });
      if (!res.ok) {
        setError(apiErrorMessage(res));
        return;
      }
      await load();
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e));
    } finally {
      setActing(false);
    }
  };

  return (
    <GuidedSection
      title="Environments"
      actions={
        <>
          <WbButton type="button" disabled={acting || !ticketId} onClick={() => void createEnvironment()}>
            Create environment
          </WbButton>
          <RefreshButton loading={loading} onClick={() => void load()} />
        </>
      }
    >
      {error ? <p className="wb-error">{error}</p> : null}

      {rows.length === 0 && !loading ? (
        <p className="text-sm text-ink-muted">No environments for this ticket.</p>
      ) : (
        <ul className="wb-list">
          {rows.map((p) => (
            <li key={p.id} className="mb-3 text-sm">
              <div className="flex flex-wrap items-center gap-2">
                <button
                  type="button"
                  className="text-left disabled:opacity-50"
                  disabled={p.status !== "RUNNING"}
                  onClick={() => p.status === "RUNNING" && setSelectedId(p.id)}
                >
                  <strong>{p.status}</strong>
                  <span className="wb-muted ml-2 font-mono text-xs">{p.id}</span>
                </button>
                {p.status === "RUNNING" ? (
                  <WbButton
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={acting}
                    onClick={() => void rebootEnvironment(p.id, "soft")}
                  >
                    Soft reboot
                  </WbButton>
                ) : null}
                {p.status === "ERROR" ? (
                  <>
                    <WbButton
                      type="button"
                      variant="ghost"
                      size="sm"
                      disabled={acting}
                      onClick={() => void rebootEnvironment(p.id, "soft")}
                    >
                      Soft reboot
                    </WbButton>
                    <WbButton
                      type="button"
                      variant="ghost"
                      size="sm"
                      disabled={acting}
                      onClick={() => void rebootEnvironment(p.id, "hard")}
                    >
                      Hard reboot
                    </WbButton>
                  </>
                ) : null}
                {p.status === "RUNNING" || p.status === "ERROR" ? (
                  <WbButton
                    type="button"
                    variant="ghost"
                    size="sm"
                    disabled={acting}
                    onClick={() => void destroyEnvironment(p.id)}
                  >
                    Destroy
                  </WbButton>
                ) : null}
              </div>
              {p.status === "ERROR" && (p.errorSummary || p.lastError) ? (
                <p className="wb-error mt-1 text-xs">{p.errorSummary || p.lastError}</p>
              ) : null}
            </li>
          ))}
        </ul>
      )}

      {selected && selected.endpoints.length > 0 && activeEndpoint ? (
        <div className="wb-card mt-3 overflow-hidden">
          <Tabs
            value={endpointKey(activeEndpoint)}
            onValueChange={(key) => setSelectedEndpointKey(key)}
          >
            <div className="border-b border-border/60 px-3 py-2">
              <TabsList className="h-auto w-full justify-start gap-1 bg-transparent p-0">
                {selected.endpoints.map((ep) => (
                  <TabsTrigger key={endpointKey(ep)} value={endpointKey(ep)} className="flex-none px-3">
                    {ep.containerName}:{ep.port}
                    {ep.isEntry ? " · entry" : ""}
                  </TabsTrigger>
                ))}
              </TabsList>
            </div>

            <div className="flex flex-wrap items-center gap-2 border-b border-border/40 bg-muted/20 px-3 py-2">
              <InputStyleWrapper label={environmentOriginPrefix(activeEndpoint.url)}>
                <InputGroupInput
                  id={`environment-uri-${selected.id}`}
                  value={uriDraft}
                  onChange={(e) => setUriDraft(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter") {
                      e.preventDefault();
                      navigateEnvironment();
                    }
                  }}
                  aria-label="Environment path"
                  spellCheck={false}
                />
              </InputStyleWrapper>
              <div className="flex shrink-0 items-center gap-0.5">
                <WbButton
                  type="button"
                  size="icon-sm"
                  variant="ghost"
                  disabled={acting || !bearerToken.trim() || !selected?.id || !activeEndpoint}
                  onClick={() => loadEnvironmentInIframe(uriApplied)}
                  aria-label="Reload"
                  title="Reload"
                >
                  <RotateCw />
                </WbButton>
                <WbButton
                  type="button"
                  size="icon-sm"
                  variant="ghost"
                  disabled={acting || !bearerToken.trim()}
                  onClick={openEnvironmentTab}
                  aria-label="Open in new tab"
                  title="Open in new tab"
                >
                  <ExternalLink />
                </WbButton>
              </div>
            </div>
          </Tabs>

          <iframe
            name={environmentIframeName}
            src="about:blank"
            title={activeEndpoint.containerName}
            sandbox="allow-scripts allow-same-origin allow-forms allow-popups allow-modals allow-downloads"
            className="block min-h-[28rem] w-full border-0 bg-white"
          />
        </div>
      ) : null}
    </GuidedSection>
  );
}
