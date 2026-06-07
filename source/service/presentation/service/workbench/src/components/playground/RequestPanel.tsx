import { ApiScopeBadge } from "@/components/workbench/ApiScopeBadge";
import type { RouteScope } from "@/data/routePresets";
import { ROUTE_SCOPE_META } from "@/lib/routeScope";

const HTTP_METHODS = ["GET", "POST", "PATCH", "PUT", "DELETE", "HEAD"] as const;

type RequestPanelProps = {
  method: string;
  path: string;
  body: string;
  bearerToken: string;
  organizationId: string;
  useProxy: boolean;
  apiBaseUrl: string;
  scope?: RouteScope;
  sending: boolean;
  onMethodChange: (method: string) => void;
  onPathChange: (path: string) => void;
  onBodyChange: (body: string) => void;
  onBearerChange: (token: string) => void;
  onOrganizationChange: (orgId: string) => void;
  onSend: () => void;
};

export function RequestPanel({
  method,
  path,
  body,
  bearerToken,
  organizationId,
  useProxy,
  apiBaseUrl,
  scope,
  sending,
  onMethodChange,
  onPathChange,
  onBodyChange,
  onBearerChange,
  onOrganizationChange,
  onSend,
}: RequestPanelProps) {
  const scopeMeta = scope ? ROUTE_SCOPE_META[scope] : null;

  return (
    <section className="flex min-w-0 flex-1 flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-sm font-semibold text-ink-secondary">Request</h3>
        {scope ? (
          <div className="flex items-center gap-2 text-xs text-ink-muted">
            <ApiScopeBadge scope={scope} />
            <span>{scopeMeta?.description}</span>
          </div>
        ) : null}
      </div>

      <div className="grid gap-3 sm:grid-cols-[minmax(0,8rem)_1fr] sm:items-end">
        <div className="space-y-1">
          <label htmlFor="playground-method" className="text-xs font-medium text-ink-secondary">
            Method
          </label>
          <select
            id="playground-method"
            className="wb-input w-full py-2"
            value={method}
            onChange={(e) => onMethodChange(e.target.value)}
          >
            {HTTP_METHODS.map((m) => (
              <option key={m} value={m}>
                {m}
              </option>
            ))}
          </select>
        </div>
        <div className="space-y-1">
          <label htmlFor="playground-path" className="text-xs font-medium text-ink-secondary">
            Path
          </label>
          <input
            id="playground-path"
            className="wb-input w-full font-mono text-sm"
            value={path}
            onChange={(e) => onPathChange(e.target.value)}
            placeholder="/v1/..."
            spellCheck={false}
          />
        </div>
      </div>

      <div className="grid gap-3 sm:grid-cols-2">
        <div className="space-y-1">
          <label htmlFor="playground-bearer" className="text-xs font-medium text-ink-secondary">
            Bearer (override)
          </label>
          <input
            id="playground-bearer"
            className="wb-input w-full font-mono text-xs"
            value={bearerToken}
            onChange={(e) => onBearerChange(e.target.value)}
            placeholder="Uses workspace session when empty"
            autoComplete="off"
          />
        </div>
        <div className="space-y-1">
          <label htmlFor="playground-org" className="text-xs font-medium text-ink-secondary">
            X-Organization-Id (override)
          </label>
          <input
            id="playground-org"
            className="wb-input w-full font-mono text-xs"
            value={organizationId}
            onChange={(e) => onOrganizationChange(e.target.value)}
            autoComplete="off"
          />
        </div>
      </div>

      <div className="space-y-1">
        <label htmlFor="playground-body" className="text-xs font-medium text-ink-secondary">
          JSON body
        </label>
        <textarea
          id="playground-body"
          rows={12}
          className="wb-input w-full font-mono text-xs leading-relaxed"
          value={body}
          onChange={(e) => onBodyChange(e.target.value)}
          spellCheck={false}
        />
        <p className="text-xs text-ink-muted">
          {useProxy ? (
            <>
              Target: <code className="rounded bg-surface-secondary px-1">/api</code> via Vite proxy →{" "}
              {apiBaseUrl}
            </>
          ) : (
            <>
              Target: <code className="rounded bg-surface-secondary px-1">{apiBaseUrl}</code> (enable CORS on the
              API for direct mode)
            </>
          )}
        </p>
      </div>

      <div>
        <button
          type="button"
          onClick={onSend}
          disabled={sending}
          className="wb-button wb-button-primary disabled:cursor-not-allowed disabled:opacity-60"
        >
          {sending ? "Sending…" : "Send request"}
        </button>
      </div>
    </section>
  );
}
