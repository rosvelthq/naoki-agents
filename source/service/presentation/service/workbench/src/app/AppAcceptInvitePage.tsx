import { useState } from "react";
import { Link, useSearchParams } from "react-router-dom";

import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { WbButton } from "@/components/workbench/WbButton";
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
    <div className="wb-stack">
      <GuidedPageIntro
        title="Accept invitation"
        description={
          token ? (
            <code className="break-all text-xs">{token}</code>
          ) : (
            "Add ?token=… to the URL from your invite email."
          )
        }
      />

      {state === "ok" ? (
        <div className="space-y-3 text-sm">
          <p className="font-medium text-primary">Invitation accepted.</p>
          {orgId ? (
            <Link
              to={`/app/organizations/${encodeURIComponent(orgId)}`}
              className="font-medium text-primary hover:underline"
            >
              Go to organization →
            </Link>
          ) : (
            <Link to="/app/organizations" className="font-medium text-primary hover:underline">
              Go to organizations →
            </Link>
          )}
        </div>
      ) : (
        <>
          <p className="text-sm text-ink-secondary">
            {!bearerToken.trim()
              ? "Sign in from the workspace bar, then accept."
              : "Join the organization tied to this invite token."}
          </p>
          <WbButton
            type="button"
            disabled={state === "busy" || !bearerToken.trim() || !token.trim()}
            onClick={() => void accept()}
            variant="primary"
            className="w-fit"
          >
            {state === "busy" ? "Accepting…" : "Accept invitation"}
          </WbButton>
        </>
      )}

      {state === "err" && error ? <p className="text-sm text-red-700">{error}</p> : null}
    </div>
  );
}
