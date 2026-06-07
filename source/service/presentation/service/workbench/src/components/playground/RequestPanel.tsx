import { ApiScopeBadge } from "@/components/workbench/ApiScopeBadge";
import { WbInput, WbSelect, WbTextarea } from "@/components/workbench/FormField";
import { WbButton } from "@/components/workbench/WbButton";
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
          <WbSelect id="playground-method" value={method} onChange={(e) => onMethodChange(e.target.value)}>
            {HTTP_METHODS.map((m) => (
              <option key={m} value={m}>
                {m}
              </option>
            ))}
          </WbSelect>
        </div>
        <div className="space-y-1">
          <label htmlFor="playground-path" className="text-xs font-medium text-ink-secondary">
            Path
          </label>
          <WbInput
            id="playground-path"
            className="font-mono text-sm"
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
          <WbInput
            id="playground-bearer"
            className="font-mono text-xs"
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
          <WbInput
            id="playground-org"
            className="font-mono text-xs"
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
        <WbTextarea
          id="playground-body"
          rows={12}
          className="font-mono text-xs leading-relaxed"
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
        <WbButton type="button" onClick={onSend} disabled={sending} variant="primary">
          {sending ? "Sending…" : "Send request"}
        </WbButton>
      </div>
    </section>
  );
}
