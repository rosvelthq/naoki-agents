import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import type { Chunk, TicketRelation, TicketSummaryRow } from "@/app/types";
import { TicketStateBadge } from "@/components/TicketStateBadge";
import { apiErrorMessage, apiFetch } from "@/lib/api";

/** Mirrors `source/service/core/domain/ticket/relation.go`. */
export const TICKET_RELATION_TYPES = ["CHILD_OF", "BLOCKED_BY"] as const;

const RELATIONS_LIMIT = 100;
const TRACKER_TICKETS_LIMIT = 200;
const SUGGESTION_CAP = 20;

type Props = {
  ticketId: string;
  /** When set, tickets from this tracker populate the autocomplete for `toTicketId`. */
  trackerId?: string;
  useProxy: boolean;
  apiBaseUrl: string;
  bearerToken: string;
  organizationId: string;
};

function asTicketChunk(json: unknown): Chunk<TicketSummaryRow> | null {
  if (!json || typeof json !== "object") {
    return null;
  }
  const o = json as Record<string, unknown>;
  if (!Array.isArray(o.items)) {
    return null;
  }
  const items: TicketSummaryRow[] = [];
  for (const raw of o.items) {
    if (!raw || typeof raw !== "object") {
      continue;
    }
    const t = raw as Record<string, unknown>;
    if (typeof t.id === "string" && typeof t.name === "string") {
      const status = typeof t.status === "string" ? t.status : "";
      items.push({
        id: t.id,
        name: t.name,
        status,
        subStatus: typeof t.subStatus === "string" ? t.subStatus : status,
        agentic:
          typeof t.agentic === "string"
            ? t.agentic
            : t.agentic === null
              ? null
              : undefined,
        priority: typeof t.priority === "number" ? t.priority : 0,
      });
    }
  }
  return {
    offset: typeof o.offset === "number" ? o.offset : 0,
    limit: typeof o.limit === "number" ? o.limit : items.length,
    total: typeof o.total === "number" ? o.total : items.length,
    items,
  };
}

function isTicketRelation(x: unknown): x is TicketRelation {
  if (!x || typeof x !== "object") {
    return false;
  }
  const o = x as Record<string, unknown>;
  return (
    typeof o.id === "string" &&
    typeof o.fromTicketId === "string" &&
    typeof o.toTicketId === "string" &&
    typeof o.type === "string"
  );
}

function isRelationChunk(json: unknown): json is Chunk<TicketRelation> {
  if (!json || typeof json !== "object") {
    return false;
  }
  const o = json as Record<string, unknown>;
  if (!Array.isArray(o.items)) {
    return false;
  }
  return o.items.every(isTicketRelation);
}

function isIdResponse(json: unknown): json is { id: string } {
  if (!json || typeof json !== "object") {
    return false;
  }
  const id = (json as Record<string, unknown>).id;
  return typeof id === "string" && id.trim() !== "";
}

async function copyText(label: string, text: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    window.prompt(`Copy ${label}`, text);
  }
}

function relationSummary(currentTicketId: string, r: TicketRelation): string {
  if (r.type === "CHILD_OF" && r.fromTicketId === currentTicketId) {
    return "This ticket is a child of (parent →)";
  }
  if (r.type === "CHILD_OF" && r.toTicketId === currentTicketId) {
    return "Child ticket (→ this ticket as parent)";
  }
  if (r.type === "BLOCKED_BY" && r.fromTicketId === currentTicketId) {
    return "Blocked by (blocker →)";
  }
  if (r.type === "BLOCKED_BY" && r.toTicketId === currentTicketId) {
    return "Blocks (this ticket blocks →)";
  }
  return "Relation";
}

export function TicketRelationsSection({
  ticketId,
  trackerId = "",
  useProxy,
  apiBaseUrl,
  bearerToken,
  organizationId,
}: Props) {
  const [relations, setRelations] = useState<TicketRelation[]>([]);
  const [listError, setListError] = useState<string | null>(null);
  const [actionMsg, setActionMsg] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [addBusy, setAddBusy] = useState(false);
  const [removeBusyId, setRemoveBusyId] = useState<string | null>(null);

  const [peerTickets, setPeerTickets] = useState<TicketSummaryRow[]>([]);
  const [peersLoading, setPeersLoading] = useState(false);
  const [peersError, setPeersError] = useState<string | null>(null);

  const [pickerQuery, setPickerQuery] = useState("");
  const [pickerOpen, setPickerOpen] = useState(false);
  const [highlightIdx, setHighlightIdx] = useState(0);
  const [pickedPeer, setPickedPeer] = useState<TicketSummaryRow | null>(null);
  const [uuidOverride, setUuidOverride] = useState("");

  const [relationPreset, setRelationPreset] = useState<string>(TICKET_RELATION_TYPES[0]);
  const [relationCustomType, setRelationCustomType] = useState("");
  const useCustomRelationType = relationPreset === "__CUSTOM__";

  const blurTimeout = useRef<ReturnType<typeof setTimeout> | null>(null);
  const listboxId = "relation-ticket-suggestions";

  const authed = bearerToken.trim() !== "" && organizationId.trim() !== "";
  const trackerScoped = trackerId.trim() !== "";

  const filteredPeers = useMemo(() => {
    const q = pickerQuery.trim().toLowerCase();
    return peerTickets
      .filter((t) => t.id !== ticketId)
      .filter((t) => {
        if (!q) {
          return true;
        }
        return (
          t.name.toLowerCase().includes(q) ||
          t.id.toLowerCase().includes(q) ||
          t.status.toLowerCase().includes(q)
        );
      })
      .slice(0, SUGGESTION_CAP);
  }, [peerTickets, pickerQuery, ticketId]);

  useEffect(() => {
    setHighlightIdx(0);
  }, [pickerQuery, peerTickets]);

  const effectiveToTicketId = uuidOverride.trim() || pickedPeer?.id || "";

  const loadPeerTickets = useCallback(async () => {
    if (!authed || !trackerScoped) {
      setPeerTickets([]);
      setPeersLoading(false);
      return;
    }
    setPeersLoading(true);
    setPeersError(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: `/v1/ticket-trackers/${encodeURIComponent(trackerId)}/tickets?limit=${TRACKER_TICKETS_LIMIT}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    setPeersLoading(false);
    if (!res.ok) {
      setPeersError(apiErrorMessage(res));
      setPeerTickets([]);
      return;
    }
    const chunk = asTicketChunk(res.json);
    if (!chunk) {
      setPeersError("Unexpected ticket list response.");
      setPeerTickets([]);
      return;
    }
    setPeerTickets(chunk.items);
  }, [apiBaseUrl, authed, bearerToken, organizationId, trackerId, trackerScoped, useProxy]);

  useEffect(() => {
    void loadPeerTickets();
  }, [loadPeerTickets]);

  const loadRelations = useCallback(
    async (opts?: { silent?: boolean }) => {
      const silent = opts?.silent ?? false;
      if (!authed || !ticketId.trim()) {
        setRelations([]);
        setLoading(false);
        return;
      }
      if (!silent) {
        setLoading(true);
      }
      setListError(null);
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path: `/v1/tickets/${encodeURIComponent(ticketId)}/relations?limit=${RELATIONS_LIMIT}`,
        bearerToken,
        organizationId,
        withOrgHeader: true,
      });
      if (!silent) {
        setLoading(false);
      }
      if (!res.ok) {
        setListError(apiErrorMessage(res));
        setRelations([]);
        return;
      }
      if (!isRelationChunk(res.json)) {
        setListError("Unexpected relations response.");
        setRelations([]);
        return;
      }
      setRelations(res.json.items);
    },
    [apiBaseUrl, authed, bearerToken, organizationId, ticketId, useProxy],
  );

  useEffect(() => {
    void loadRelations();
  }, [loadRelations]);

  function schedulePickerClose() {
    if (blurTimeout.current) {
      clearTimeout(blurTimeout.current);
    }
    blurTimeout.current = setTimeout(() => setPickerOpen(false), 180);
  }

  function cancelPickerClose() {
    if (blurTimeout.current) {
      clearTimeout(blurTimeout.current);
      blurTimeout.current = null;
    }
  }

  function pickPeer(t: TicketSummaryRow) {
    setPickedPeer(t);
    setPickerQuery(`${t.name} · ${t.id}`);
    setUuidOverride("");
    setPickerOpen(false);
    setHighlightIdx(0);
  }

  function clearPeerTarget() {
    setPickedPeer(null);
    setPickerQuery("");
    setUuidOverride("");
    setHighlightIdx(0);
  }

  function onPickerInputChange(value: string) {
    setPickerQuery(value);
    setPickerOpen(true);
    if (pickedPeer && value !== `${pickedPeer.name} · ${pickedPeer.id}`) {
      setPickedPeer(null);
    }
  }

  async function addRelation() {
    const toId = effectiveToTicketId.trim();
    const type = useCustomRelationType ? relationCustomType.trim() : relationPreset.trim();
    if (!authed || !toId || !type) {
      return;
    }
    if (toId === ticketId) {
      setListError("Cannot relate a ticket to itself.");
      return;
    }
    setAddBusy(true);
    setListError(null);
    setActionMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: `/v1/tickets/${encodeURIComponent(ticketId)}/relations`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body: { toTicketId: toId, type },
    });
    setAddBusy(false);
    if (!res.ok) {
      setListError(apiErrorMessage(res));
      return;
    }
    if (!isIdResponse(res.json)) {
      setListError("Unexpected relation create response.");
      return;
    }
    setActionMsg(`Relation created (${type} → ${toId}).`);
    clearPeerTarget();
    await loadRelations({ silent: true });
  }

  async function removeRelation(relationId: string) {
    if (
      !authed ||
      !window.confirm(`Remove relation ${relationId}? This cannot be undone from the workbench.`)
    ) {
      return;
    }
    setRemoveBusyId(relationId);
    setListError(null);
    setActionMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "DELETE",
      path: `/v1/tickets/${encodeURIComponent(ticketId)}/relations/${encodeURIComponent(relationId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    setRemoveBusyId(null);
    if (!res.ok) {
      setListError(apiErrorMessage(res));
      return;
    }
    setActionMsg("Relation removed.");
    await loadRelations({ silent: true });
  }

  if (!authed) {
    return (
      <section className="wb-card wb-card-pad">
        <h2 className="text-lg font-semibold tracking-tight text-ink">Relations</h2>
        <p className="mt-2 text-sm text-ink-muted">Sign in and set organization id to use the relations API.</p>
      </section>
    );
  }

  const encTicket = encodeURIComponent(ticketId);

  function onPickerKeyDown(e: React.KeyboardEvent<HTMLInputElement>) {
    if (!pickerOpen && (e.key === "ArrowDown" || e.key === "ArrowUp")) {
      setPickerOpen(true);
      return;
    }
    if (e.key === "Escape") {
      setPickerOpen(false);
      return;
    }
    if (e.key === "ArrowDown") {
      e.preventDefault();
      setHighlightIdx((i) => Math.min(i + 1, Math.max(filteredPeers.length - 1, 0)));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setHighlightIdx((i) => Math.max(i - 1, 0));
    } else if (e.key === "Enter" && pickerOpen && filteredPeers.length > 0) {
      e.preventDefault();
      pickPeer(filteredPeers[highlightIdx] ?? filteredPeers[0]);
    }
  }

  return (
    <section className="wb-card wb-card-pad space-y-8">
      <div>
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0">
            <h2 className="text-lg font-semibold tracking-tight text-ink">Relations</h2>
            <p className="mt-1 max-w-2xl text-sm text-ink-muted">
              Connect this ticket to another. Search tickets in this tracker, or paste any ticket id manually.
            </p>
            <details className="wb-details wb-callout wb-callout-pad mt-4 space-y-2">
              <summary>HTTP API reference</summary>
              <ul className="mt-3 space-y-1 font-mono text-[10px] leading-relaxed text-ink-subtle">
                <li>
                  <span className="text-ink-muted">GET</span> /v1/tickets/{encTicket}/relations
                </li>
                <li>
                  <span className="text-ink-muted">POST</span> /v1/tickets/{encTicket}/relations — body{" "}
                  <code className="rounded bg-mint-100/80 px-1">{`{ toTicketId, type }`}</code>
                </li>
                <li>
                  <span className="text-ink-muted">DELETE</span> /v1/tickets/{encTicket}/relations/{"{"}relationId
                  {"}"}
                </li>
              </ul>
              <p className="text-[11px] leading-relaxed text-ink-muted">
                <span className="font-medium text-ink-secondary">CHILD_OF</span>: this ticket is the child, the other
                is the parent. <span className="font-medium text-ink-secondary">BLOCKED_BY</span>: this ticket is
                blocked; the other is the blocker.
              </p>
            </details>
          </div>
          <div className="flex shrink-0 flex-wrap gap-2">
            {trackerScoped ? (
              <button
                type="button"
                disabled={peersLoading}
                onClick={() => void loadPeerTickets()}
                className="rounded-lg border border-border bg-panel px-3 py-1.5 text-xs font-medium text-ink-secondary shadow-sm hover:bg-surface-secondary disabled:opacity-50"
              >
                {peersLoading ? "Loading tickets…" : "Reload tracker tickets"}
              </button>
            ) : null}
            <button
              type="button"
              disabled={loading}
              onClick={() => void loadRelations()}
              className="rounded-lg border border-border bg-panel px-3 py-1.5 text-xs font-medium text-ink-secondary shadow-sm hover:bg-surface-secondary disabled:opacity-50"
            >
              {loading ? "Refreshing…" : "Reload relations"}
            </button>
          </div>
        </div>
        {actionMsg ? (
          <p className="mt-3 text-sm text-mint-900" role="status">
            {actionMsg}
          </p>
        ) : null}
        {loading ? <p className="mt-2 text-sm text-ink-muted">Loading relations…</p> : null}
        {listError ? (
          <p className="mt-2 text-sm text-red-800" role="alert">
            {listError}
          </p>
        ) : null}
      </div>

      <div>
        <h3 className="text-sm font-semibold text-ink-secondary">Add relation</h3>

        {trackerScoped ? (
          <div className="mt-2">
            <label htmlFor="relation-peer-combobox" className="mb-1 block text-sm font-medium text-ink-secondary">
              Find ticket ({peerTickets.length} in tracker)
            </label>
            <div className="relative">
              <input
                id="relation-peer-combobox"
                type="text"
                role="combobox"
                aria-expanded={pickerOpen}
                aria-controls={listboxId}
                aria-autocomplete="list"
                className="wb-input w-full"
                value={pickerQuery}
                onChange={(e) => onPickerInputChange(e.target.value)}
                onFocus={() => {
                  cancelPickerClose();
                  setPickerOpen(true);
                }}
                onBlur={schedulePickerClose}
                onKeyDown={onPickerKeyDown}
                placeholder="Type to filter…"
                disabled={addBusy || !!uuidOverride.trim()}
                autoComplete="off"
              />
              {pickerOpen && !uuidOverride.trim() && filteredPeers.length > 0 ? (
                <ul
                  id={listboxId}
                  role="listbox"
                  className="absolute z-20 mt-1 max-h-60 w-full overflow-auto rounded-xl bg-panel py-1 shadow-lg ring-1 ring-black/8"
                >
                  {filteredPeers.map((t, idx) => (
                    <li key={t.id} role="presentation">
                      <button
                        type="button"
                        role="option"
                        aria-selected={pickedPeer?.id === t.id}
                        className={
                          idx === highlightIdx
                            ? "flex w-full flex-col items-start gap-0.5 bg-mint-100/70 px-3 py-2 text-left"
                            : "flex w-full flex-col items-start gap-0.5 px-3 py-2 text-left hover:bg-surface-secondary/50"
                        }
                        onMouseDown={(e) => e.preventDefault()}
                        onClick={() => pickPeer(t)}
                      >
                        <span className="text-sm font-medium text-ink">{t.name}</span>
                        <span className="font-mono text-[10px] text-ink-subtle">{t.id}</span>
                        <span className="mt-0.5">
                          <TicketStateBadge
                            status={t.status}
                            subStatus={t.subStatus}
                            agentic={t.agentic}
                          />
                        </span>
                        <span className="text-[10px] text-ink-muted">priority {t.priority}</span>
                      </button>
                    </li>
                  ))}
                </ul>
              ) : null}
            </div>
            {peersError ? (
              <p className="mt-1 text-xs text-red-800" role="alert">
                {peersError}
              </p>
            ) : null}
            {pickedPeer ? (
              <p className="mt-1 text-xs text-ink-muted">
                Selected <span className="font-medium text-ink-secondary">{pickedPeer.name}</span> —{" "}
                <code className="font-mono text-[10px]">{pickedPeer.id}</code>{" "}
                <button
                  type="button"
                  className="ml-1 text-primary hover:underline"
                  onClick={clearPeerTarget}
                  disabled={addBusy}
                >
                  Clear
                </button>
              </p>
            ) : null}
          </div>
        ) : (
          <p className="mt-2 text-xs text-ink-muted">
            No tracker id in the URL — use the manual <code className="font-mono text-[10px]">toTicketId</code> field
            below.
          </p>
        )}

        <div className="wb-callout wb-callout-pad mt-4">
          <label htmlFor="relation-uuid-override" className="text-sm font-medium text-ink-secondary">
            Manual ticket id (overrides search)
          </label>
          <input
            id="relation-uuid-override"
            type="text"
            className="wb-input mt-2 w-full font-mono text-sm"
            value={uuidOverride}
            onChange={(e) => {
              const v = e.target.value;
              setUuidOverride(v);
              if (v.trim()) {
                setPickedPeer(null);
                setPickerQuery("");
              }
            }}
            placeholder="Paste UUID (e.g. other tracker or not in loaded list)"
            disabled={addBusy}
            spellCheck={false}
            autoComplete="off"
          />
          <p className="mt-1 text-[10px] text-ink-muted">
            When this field is non-empty, it is sent as <code className="font-mono">toTicketId</code> and the
            autocomplete is disabled.
          </p>
        </div>

        {effectiveToTicketId ? (
          <p className="mt-2 font-mono text-[11px] text-ink-secondary">
            <span className="text-ink-muted">Request will use toTicketId:</span> {effectiveToTicketId}
          </p>
        ) : (
          <p className="mt-2 text-xs text-ink-muted">Pick a ticket or enter a manual UUID to enable Add relation.</p>
        )}

        <div className="mt-3 flex flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-end">
          <div className="min-w-0 flex-1 sm:max-w-[14rem]">
            <label htmlFor="relation-type" className="mb-1 block text-sm font-medium text-ink-secondary">
              Relation type
            </label>
            <select
              id="relation-type"
              className="wb-input w-full"
              value={relationPreset}
              onChange={(e) => setRelationPreset(e.target.value)}
              disabled={addBusy}
            >
              {TICKET_RELATION_TYPES.map((t) => (
                <option key={t} value={t}>
                  {t}
                </option>
              ))}
              <option value="__CUSTOM__">Custom type…</option>
            </select>
          </div>
          {useCustomRelationType ? (
            <div className="min-w-0 flex-1 sm:max-w-[12rem]">
              <label htmlFor="relation-custom-type" className="mb-1 block text-sm font-medium text-ink-secondary">
                Custom type
              </label>
              <input
                id="relation-custom-type"
                type="text"
                className="wb-input w-full font-mono text-sm"
                value={relationCustomType}
                onChange={(e) => setRelationCustomType(e.target.value)}
                placeholder="e.g. BLOCKED_BY"
                disabled={addBusy}
                spellCheck={false}
              />
            </div>
          ) : null}
          <button
            type="button"
            disabled={
              addBusy ||
              loading ||
              !effectiveToTicketId.trim() ||
              (useCustomRelationType && !relationCustomType.trim())
            }
            onClick={() => void addRelation()}
            className="rounded-lg bg-primary px-4 py-2 text-sm font-medium text-white shadow-sm hover:bg-primary-hover disabled:cursor-not-allowed disabled:opacity-50"
          >
            {addBusy ? "Adding…" : "Add relation"}
          </button>
        </div>
      </div>

      <div>
        <h3 className="text-sm font-semibold text-ink-secondary">Current relations</h3>
        {relations.length === 0 && !loading && !listError ? (
          <p className="mt-2 text-sm text-ink-muted">No relations yet.</p>
        ) : null}
        {relations.length > 0 ? (
          <ul className="mt-3 divide-y divide-border/40 overflow-hidden rounded-xl border border-border/50 bg-surface-secondary/25">
            {relations.map((r) => (
              <li key={r.id} className="px-4 py-4">
                <div className="flex flex-wrap items-start justify-between gap-2">
                  <div className="min-w-0 flex-1 space-y-1">
                    <p className="text-xs font-medium text-ink-secondary">{relationSummary(ticketId, r)}</p>
                    <p className="font-mono text-[11px] text-ink-subtle">
                      <span className="text-ink-muted">type</span> {r.type}
                    </p>
                    <p className="break-all font-mono text-[11px] text-ink">
                      <span className="text-ink-muted">from</span> {r.fromTicketId}
                    </p>
                    <p className="break-all font-mono text-[11px] text-ink">
                      <span className="text-ink-muted">to</span> {r.toTicketId}
                    </p>
                    <p className="break-all font-mono text-[10px] text-ink-subtle">
                      <span className="text-ink-muted">id</span> {r.id}
                    </p>
                  </div>
                  <div className="flex shrink-0 flex-col gap-1">
                    <button
                      type="button"
                      className="rounded-lg border border-border bg-panel px-2.5 py-1 text-[10px] font-medium text-ink-secondary shadow-sm hover:bg-surface-secondary"
                      onClick={() => void copyText("relation id", r.id)}
                    >
                      Copy relation id
                    </button>
                    <button
                      type="button"
                      disabled={removeBusyId !== null}
                      className="rounded-lg border border-red-200 bg-red-50 px-2.5 py-1 text-[10px] font-medium text-red-800 hover:bg-red-100 disabled:opacity-50"
                      onClick={() => void removeRelation(r.id)}
                    >
                      {removeBusyId === r.id ? "Removing…" : "Remove"}
                    </button>
                  </div>
                </div>
              </li>
            ))}
          </ul>
        ) : null}
      </div>
    </section>
  );
}
