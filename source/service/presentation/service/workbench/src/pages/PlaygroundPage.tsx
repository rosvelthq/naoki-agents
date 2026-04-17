import { useEffect, useMemo, useState } from "react";
import { useSearchParams } from "react-router-dom";

import { presetById, ROUTE_PRESETS, type RoutePreset } from "@/data/routePresets";
import { formatBodyText } from "@/lib/formatJson";
import { useWorkbenchStore } from "@/store/workbenchStore";

const HTTP_METHODS = ["GET", "POST", "PATCH", "PUT", "DELETE", "HEAD"] as const;

function groupLabel(preset: RoutePreset): string {
  const part = preset.label.split(" — ")[0];
  return part ?? preset.label;
}

export function PlaygroundPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const [filter, setFilter] = useState("");

  const method = useWorkbenchStore((s) => s.method);
  const path = useWorkbenchStore((s) => s.path);
  const body = useWorkbenchStore((s) => s.body);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);
  const organizationId = useWorkbenchStore((s) => s.organizationId);
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const lastResponse = useWorkbenchStore((s) => s.lastResponse);
  const lastError = useWorkbenchStore((s) => s.lastError);
  const sending = useWorkbenchStore((s) => s.sending);
  const setMethod = useWorkbenchStore((s) => s.setMethod);
  const setPath = useWorkbenchStore((s) => s.setPath);
  const setBody = useWorkbenchStore((s) => s.setBody);
  const setBearerToken = useWorkbenchStore((s) => s.setBearerToken);
  const setOrganizationId = useWorkbenchStore((s) => s.setOrganizationId);
  const applyPreset = useWorkbenchStore((s) => s.applyPreset);
  const sendRequest = useWorkbenchStore((s) => s.sendRequest);

  const presetId = searchParams.get("preset");
  useEffect(() => {
    if (!presetId) {
      return;
    }
    const preset = presetById(presetId);
    if (preset) {
      applyPreset(preset);
    }
    setSearchParams({}, { replace: true });
  }, [presetId, applyPreset, setSearchParams]);

  const filtered = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) {
      return ROUTE_PRESETS;
    }
    return ROUTE_PRESETS.filter(
      (p) =>
        p.label.toLowerCase().includes(q) ||
        p.path.toLowerCase().includes(q) ||
        p.method.toLowerCase().includes(q),
    );
  }, [filter]);

  const grouped = useMemo(() => {
    const m = new Map<string, RoutePreset[]>();
    for (const p of filtered) {
      const g = groupLabel(p);
      const list = m.get(g) ?? [];
      list.push(p);
      m.set(g, list);
    }
    return [...m.entries()].sort(([a], [b]) => a.localeCompare(b));
  }, [filtered]);

  const responseDisplay = lastResponse ? formatBodyText(lastResponse.bodyText) : "";

  return (
    <div className="flex min-h-[calc(100vh-4rem)] flex-col gap-6 lg:flex-row">
      <section className="flex w-full shrink-0 flex-col gap-3 lg:max-w-sm">
        <h2 className="text-xl font-semibold tracking-tight text-ink">Presets</h2>
        <input
          type="search"
          placeholder="Filter routes…"
          value={filter}
          onChange={(e) => setFilter(e.target.value)}
          className="wb-input w-full"
        />
        <div className="wb-card max-h-[70vh] space-y-4 overflow-y-auto p-3 sm:p-4">
          {grouped.map(([group, presets]) => (
            <div key={group}>
              <div className="mb-2 text-xs font-semibold uppercase tracking-wide text-ink-muted">
                {group}
              </div>
              <ul className="space-y-1">
                {presets.map((p) => (
                  <li key={p.id}>
                    <button
                      type="button"
                      onClick={() => applyPreset(p)}
                      className="w-full rounded-md px-2 py-1.5 text-left text-sm text-ink-secondary hover:bg-surface-secondary"
                    >
                      <span className="font-mono text-xs text-primary">{p.method}</span>{" "}
                      <span className="text-ink-secondary">{p.label}</span>
                    </button>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </div>
      </section>

      <section className="flex min-w-0 flex-1 flex-col gap-4">
        <h2 className="text-xl font-semibold tracking-tight text-ink">Request</h2>

        <div className="grid gap-3 sm:grid-cols-[minmax(0,8rem)_1fr] sm:items-end">
          <div className="space-y-1">
            <label className="text-xs font-medium text-ink-secondary">Method</label>
            <select
              className="wb-input w-full py-2"
              value={method}
              onChange={(e) => setMethod(e.target.value)}
            >
              {HTTP_METHODS.map((m) => (
                <option key={m} value={m}>
                  {m}
                </option>
              ))}
            </select>
          </div>
          <div className="space-y-1 sm:col-span-1">
            <label className="text-xs font-medium text-ink-secondary">Path</label>
            <input
              className="wb-input w-full font-mono text-sm"
              value={path}
              onChange={(e) => setPath(e.target.value)}
              placeholder="/v1/..."
            />
          </div>
        </div>

        <div className="grid gap-3 sm:grid-cols-2">
          <div className="space-y-1">
            <label className="text-xs font-medium text-ink-secondary">Bearer (override)</label>
            <input
              className="wb-input w-full font-mono text-xs"
              value={bearerToken}
              onChange={(e) => setBearerToken(e.target.value)}
              placeholder="Same as Settings"
              autoComplete="off"
            />
          </div>
          <div className="space-y-1">
            <label className="text-xs font-medium text-ink-secondary">X-Organization-Id (override)</label>
            <input
              className="wb-input w-full font-mono text-xs"
              value={organizationId}
              onChange={(e) => setOrganizationId(e.target.value)}
              autoComplete="off"
            />
          </div>
        </div>

        <div className="space-y-1">
          <label className="text-xs font-medium text-ink-secondary">JSON body</label>
          <textarea
            rows={12}
            className="wb-input w-full font-mono text-xs leading-relaxed"
            value={body}
            onChange={(e) => setBody(e.target.value)}
            spellCheck={false}
          />
          <p className="text-xs text-ink-muted">
            {useProxy ? (
              <>
                Target: <code className="rounded bg-surface-secondary px-1">/api</code> on this dev server
                → Vite proxy → API
              </>
            ) : (
              <>
                Target: <code className="rounded bg-surface-secondary px-1">{apiBaseUrl}</code> (ensure
                CORS is allowed on the API if you use this mode)
              </>
            )}
          </p>
        </div>

        <div>
          <button
            type="button"
            onClick={() => void sendRequest()}
            disabled={sending}
            className="rounded-lg bg-primary px-4 py-2 text-sm font-medium text-white shadow-sm hover:bg-primary-hover disabled:cursor-not-allowed disabled:opacity-60"
          >
            {sending ? "Sending…" : "Send request"}
          </button>
        </div>

        <div className="min-h-[12rem] flex-1 space-y-2">
          <h3 className="text-sm font-semibold text-ink-secondary">Response</h3>
          {lastError ? (
            <div className="rounded-md border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-900">
              {lastError}
            </div>
          ) : null}
          {lastResponse ? (
            <div className="wb-card wb-card-pad space-y-2">
              <div className="flex flex-wrap items-baseline gap-2 text-sm">
                <span
                  className={
                    lastResponse.status >= 400
                      ? "font-semibold text-red-700"
                      : "font-semibold text-primary"
                  }
                >
                  {lastResponse.status} {lastResponse.statusText}
                </span>
                <span className="text-ink-muted">
                  {lastResponse.method} · {lastResponse.durationMs}ms
                </span>
              </div>
              <div className="break-all font-mono text-xs text-ink-secondary">{lastResponse.requestUrl}</div>
              <pre className="max-h-[480px] overflow-auto rounded-md bg-surface p-3 text-xs leading-relaxed text-ink-secondary">
                {responseDisplay || "(empty body)"}
              </pre>
            </div>
          ) : (
            <p className="text-sm text-ink-muted">Send a request to see the response here.</p>
          )}
        </div>
      </section>
    </div>
  );
}
