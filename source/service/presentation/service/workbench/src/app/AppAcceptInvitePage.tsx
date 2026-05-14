import { useState } from "react";
import { Link, useSearchParams } from "react-router-dom";

import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useWorkbenchStore } from "@/store/workbenchStore";

export function AppAcceptInvitePage() {
  const [searchParams] = useSearchParams();
  const token = searchParams.get("token") ?? "";
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);

  const [state, setState] = useState<"idle" | "busy" | "ok" | "err">("idle");
  const [orgId, setOrgId] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);

  async function accept() {
    if (!token.trim()) {
      setError("Missing invite token.");
      return;
    }
    if (!bearerToken.trim()) {
      setError("You must be signed in to accept an invite.");
      return;
    }
    setState("busy");
    setError(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: `/v1/invites/${encodeURIComponent(token)}/accept`,
      bearerToken,
      withOrgHeader: false,
    });
    if (!res.ok) {
      setError(apiErrorMessage(res));
      setState("err");
      return;
    }
    const body = res.json && typeof res.json === "object" ? (res.json as Record<string, unknown>) : {};
    const id = typeof body.organizationId === "string" ? body.organizationId : "";
    setOrgId(id);
    setState("ok");
  }

  return (
    <div className="space-y-8">
      <div>
        <h1 className="text-xl font-semibold tracking-tight text-ink">Accept invitation</h1>
        <p className="mt-1 font-mono text-xs text-ink-muted break-all">{token}</p>
      </div>

      {state === "idle" || state === "busy" ? (
        <section className="wb-card wb-card-pad">
          <p className="text-sm text-ink-secondary">
            {!bearerToken.trim()
              ? "Sign in using the header bar above, then accept the invitation."
              : "Click accept to join the organization."}
          </p>
          <button
            type="button"
            disabled={state === "busy" || !bearerToken.trim()}
            onClick={() => void accept()}
            className="mt-4 rounded-md bg-primary px-4 py-2 text-sm font-medium text-white hover:bg-primary-hover disabled:opacity-50"
          >
            {state === "busy" ? "Accepting…" : "Accept invitation"}
          </button>
        </section>
      ) : null}

      {state === "err" && error ? (
        <div className="rounded-md border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-900">{error}</div>
      ) : null}

      {state === "ok" ? (
        <section className="wb-card wb-card-pad">
          <p className="text-sm font-medium text-green-800">Invitation accepted!</p>
          {orgId ? (
            <Link
              to={`/app/organizations/${encodeURIComponent(orgId)}`}
              className="mt-3 inline-block text-sm font-medium text-primary hover:underline"
            >
              Go to organization →
            </Link>
          ) : (
            <Link to="/app/organizations" className="mt-3 inline-block text-sm font-medium text-primary hover:underline">
              Go to organizations →
            </Link>
          )}
        </section>
      ) : null}
    </div>
  );
}
