import { useEffect, useRef } from "react";
import { useNavigate, useSearchParams } from "react-router-dom";

import { apiErrorMessage, apiFetch } from "@/lib/api";
import { useWorkbenchStore } from "@/store/workbenchStore";

// GitHubOAuthCallbackPage is where GitHub redirects the browser after the
// user approves the OAuth request. It never renders anything durable: its
// sole job is to POST `code`+`state` (with the bearer already in the store)
// to /v1/integrations/github/oauth/complete, then hop to the OAuth page with
// `status=ok|error` so the user sees the outcome in the normal UI.
export function GitHubOAuthCallbackPage() {
  const [params] = useSearchParams();
  const navigate = useNavigate();
  const code = params.get("code") ?? "";
  const state = params.get("state") ?? "";

  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);

  // Guard against React 18 StrictMode double-invocation in dev — the OAuth
  // code is single-use, so firing twice would make the second call fail
  // noisily.
  const firedRef = useRef(false);

  useEffect(() => {
    if (firedRef.current) return;
    firedRef.current = true;

    const go = (qs: string) => {
      navigate(`/integrations/github/oauth?${qs}`, { replace: true });
    };

    if (!code || !state) {
      go("status=error");
      return;
    }
    if (!bearerToken.trim()) {
      go("status=error&reason=missing-bearer");
      return;
    }

    void (async () => {
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        bearerToken,
        organizationId: "",
        withOrgHeader: false,
        method: "POST",
        path: "/v1/integrations/github/oauth/complete",
        body: { code, state },
      });
      if (!res.ok) {
        console.error("oauth complete failed:", apiErrorMessage(res));
        go("status=error");
        return;
      }
      const r = res.json as
        | { login?: string; organization_id?: string }
        | undefined;
      const out = new URLSearchParams({ status: "ok" });
      if (r?.login) out.set("login", r.login);
      if (r?.organization_id) out.set("organization_id", r.organization_id);
      go(out.toString());
    })();
  }, [apiBaseUrl, bearerToken, code, navigate, state, useProxy]);

  return (
    <div className="space-y-4">
      <h2 className="text-xl font-semibold tracking-tight text-ink">
        Completing GitHub OAuth…
      </h2>
      <p className="text-sm text-ink-muted">
        Exchanging the authorization code. You'll be redirected in a moment.
      </p>
    </div>
  );
}
