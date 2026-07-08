import { useEffect, useRef, useState } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";

import { apiErrorMessage, apiFetch } from "@/lib/api";
import { clearPendingMcpOAuth, readPendingMcpOAuth } from "@/lib/mcpServers";
import { useWorkbenchStore } from "@/store/workbenchStore";

// McpOAuthCallbackPage is where the MCP authorization server (via the public
// /v1/mcp/oauth/callback bounce) redirects the browser after the user approves.
// It POSTs code+state to the org/project-scoped complete endpoint — the project,
// server and org were stashed in sessionStorage when "Connect" started the flow —
// then hops back to the project's MCP servers page with the outcome.
export function McpOAuthCallbackPage() {
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const code = params.get("code") ?? "";
  const state = params.get("state") ?? "";

  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);

  const [message, setMessage] = useState("Exchanging the authorization code…");

  // OAuth codes are single-use; guard against StrictMode double-invocation.
  const firedRef = useRef(false);

  useEffect(() => {
    if (firedRef.current) return;
    firedRef.current = true;

    const pending = readPendingMcpOAuth();

    const done = (qs: string) => {
      clearPendingMcpOAuth();
      navigate(`/app/mcp-servers?${qs}`, { replace: true });
    };

    if (!code || !state) {
      done("mcp_oauth=error&reason=missing-params");
      return;
    }
    if (!bearerToken.trim()) {
      done("mcp_oauth=error&reason=missing-bearer");
      return;
    }
    if (!pending) {
      setMessage("Authorization context expired. Re-open the MCP servers page and try Connect again.");
      return;
    }

    void (async () => {
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        bearerToken,
        organizationId: pending.organizationId,
        withOrgHeader: true,
        method: "POST",
        path: `/v1/mcp-servers/${encodeURIComponent(pending.name)}/oauth/complete`,
        body: { code, state },
      });
      if (!res.ok) {
        console.error("mcp oauth complete failed:", apiErrorMessage(res));
        done("mcp_oauth=error");
        return;
      }
      done(`mcp_oauth=ok&server=${encodeURIComponent(pending.name)}`);
    })();
  }, [apiBaseUrl, bearerToken, code, navigate, state, useProxy]);

  return (
    <div className="space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-ink">Completing MCP authorization…</h2>
      <p className="text-sm text-ink-muted">{message}</p>
    </div>
  );
}
