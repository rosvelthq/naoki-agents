import { useWorkbenchStore } from "@/store/workbenchStore";

export function SettingsPage() {
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);
  const organizationId = useWorkbenchStore((s) => s.organizationId);
  const setUseProxy = useWorkbenchStore((s) => s.setUseProxy);
  const setApiBaseUrl = useWorkbenchStore((s) => s.setApiBaseUrl);
  const setBearerToken = useWorkbenchStore((s) => s.setBearerToken);
  const setOrganizationId = useWorkbenchStore((s) => s.setOrganizationId);

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-xl font-semibold tracking-tight text-ink">Settings</h2>
        <p className="mt-1 max-w-xl text-sm text-ink-muted">
          Values are stored in <code className="rounded-md bg-mint-100 px-1.5 py-0.5 text-xs">localStorage</code> for
          the next session. Toggle the dev-server proxy to avoid browser CORS against a local API.
        </p>
      </div>

      <div className="wb-card wb-card-pad max-w-xl space-y-6">
        <label className="flex cursor-pointer items-center gap-3">
          <input
            type="checkbox"
            className="size-4 rounded border-border-strong text-primary focus:ring-accent"
            checked={useProxy}
            onChange={(e) => setUseProxy(e.target.checked)}
          />
          <span className="text-sm font-medium text-ink-secondary">
            Use Vite proxy (<code className="rounded bg-mint-100 px-1 text-xs">/api → API</code>)
          </span>
        </label>

        <div className="space-y-1">
          <label htmlFor="base" className="text-sm font-medium text-ink-secondary">
            API base URL (direct mode)
          </label>
          <input
            id="base"
            className="wb-input w-full"
            value={apiBaseUrl}
            disabled={useProxy}
            onChange={(e) => setApiBaseUrl(e.target.value)}
            placeholder="http://127.0.0.1:8080"
          />
          <p className="text-xs text-ink-muted">
            When the proxy is on, requests go to this origin’s <code className="rounded bg-mint-100 px-1">/api</code>{" "}
            path; Vite forwards to the process API (override with{" "}
            <code className="rounded bg-mint-100 px-1">VITE_PROXY_TARGET</code>).
          </p>
        </div>

        <div className="space-y-1">
          <label htmlFor="token" className="text-sm font-medium text-ink-secondary">
            Bearer access token
          </label>
          <textarea
            id="token"
            rows={3}
            className="wb-input w-full font-mono text-xs"
            value={bearerToken}
            onChange={(e) => setBearerToken(e.target.value)}
            placeholder="Paste accessToken after login or signup"
            autoComplete="off"
          />
        </div>

        <div className="space-y-1">
          <label htmlFor="org" className="text-sm font-medium text-ink-secondary">
            Organization ID
          </label>
          <input
            id="org"
            className="wb-input w-full font-mono text-sm"
            value={organizationId}
            onChange={(e) => setOrganizationId(e.target.value)}
            placeholder="UUID for X-Organization-Id"
            autoComplete="off"
          />
        </div>
      </div>
    </div>
  );
}
