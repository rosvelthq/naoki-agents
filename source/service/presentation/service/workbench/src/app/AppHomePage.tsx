import { useEffect, useState } from "react";
import { Link } from "react-router-dom";

import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useWorkbenchStore } from "@/store/workbenchStore";

export function AppHomePage() {
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);
  const organizationId = useWorkbenchStore((s) => s.organizationId);
  const userEmail = useWorkbenchStore((s) => s.userEmail);
  const userId = useWorkbenchStore((s) => s.userId);

  const [health, setHealth] = useState<"idle" | "ok" | "err">("idle");
  const [healthDetail, setHealthDetail] = useState("");

  useEffect(() => {
    let cancelled = false;
    void (async () => {
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path: "/healthz",
        withOrgHeader: false,
      });
      if (cancelled) {
        return;
      }
      if (res.ok && res.status === 200) {
        setHealth("ok");
        setHealthDetail(JSON.stringify(res.json));
      } else {
        setHealth("err");
        setHealthDetail(res.ok ? String(res.status) : apiErrorMessage(res));
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [useProxy, apiBaseUrl]);

  const signedIn = Boolean(bearerToken);
  const orgReady = Boolean(organizationId.trim());

  return (
    <div className="space-y-8">
      <section className="wb-card wb-card-pad">
        <h3 className="text-sm font-semibold text-ink-secondary">API reachability</h3>
        <p className="mt-2 text-sm text-ink-secondary">
          Status:{" "}
          {health === "idle" ? (
            <span className="text-ink-muted">Checking…</span>
          ) : health === "ok" ? (
            <span className="font-medium text-primary">OK</span>
          ) : (
            <span className="font-medium text-red-700">Unreachable</span>
          )}
        </p>
        {healthDetail ? (
          <pre className="mt-2 max-h-24 overflow-auto rounded bg-surface p-2 text-xs text-ink-secondary">
            {healthDetail}
          </pre>
        ) : null}
      </section>

      <section className="grid gap-4 sm:grid-cols-2">
        <div className="wb-card wb-card-pad">
          <h3 className="text-sm font-semibold text-ink-secondary">Session</h3>
          {signedIn ? (
            <ul className="mt-2 space-y-1 text-sm text-ink-secondary">
              <li>
                <span className="text-ink-muted">User</span>{" "}
                {userEmail || userId || "(id only)"}
              </li>
              <li>
                <span className="text-ink-muted">Organization</span>{" "}
                {orgReady ? (
                  <span className="font-mono text-xs">{organizationId}</span>
                ) : (
                  <span className="text-amber-800">Not set</span>
                )}
              </li>
            </ul>
          ) : (
            <p className="mt-2 text-sm text-ink-secondary">Not signed in.</p>
          )}
          {orgReady ? (
            <Link
              to={`/app/organizations/${encodeURIComponent(organizationId)}/members`}
              className="mt-3 inline-block text-sm font-medium text-primary hover:underline"
            >
              Manage members →
            </Link>
          ) : null}
          <Link
            to="/app/account"
            className="mt-3 inline-block text-sm font-medium text-primary hover:underline"
          >
            Go to Account →
          </Link>
        </div>

        <div className="wb-card wb-card-pad">
          <h3 className="text-sm font-semibold text-ink-secondary">Next steps</h3>
          <ol className="mt-2 list-decimal space-y-1 pl-5 text-sm text-ink-secondary">
            <li>
              <Link to="/app/account" className="text-primary hover:underline">
                Sign in or sign up
              </Link>
            </li>
            <li>
              <Link to="/app/organizations" className="text-primary hover:underline">
                Pick your organization
              </Link>{" "}
              (loaded automatically after sign-in)
            </li>
            <li>
              <Link to="/app/projects" className="text-primary hover:underline">
                Create or open a project
              </Link>{" "}
              by UUID
            </li>
          </ol>
        </div>
      </section>
    </div>
  );
}
