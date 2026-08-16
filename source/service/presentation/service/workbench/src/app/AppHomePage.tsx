import { useEffect, useState } from "react";
import { Link } from "react-router-dom";

import { GuidedSection } from "@/components/workbench/GuidedSection";
import { SessionGate } from "@/components/workbench/SessionGate";
import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";

const flowSteps = [
  { to: "/app/account", label: "Sign in or pick a saved account" },
  { to: "/app/organizations", label: "Confirm or create an organization" },
  { to: "/app/projects", label: "Create or open a project" },
] as const;

export function AppHomePage() {
  const { useProxy, apiBaseUrl, signedIn, orgReady, organizationId } = useWorkbenchSession();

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
      if (cancelled) return;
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

  return (
    <div className="wb-stack">
      {!signedIn ? <SessionGate requirement="bearer" /> : null}

      <GuidedSection divided>
        <p className="text-sm text-ink-muted">
          API{" "}
          {health === "idle" ? (
            <span>checking…</span>
          ) : health === "ok" ? (
            <span className="font-medium text-primary">reachable</span>
          ) : (
            <span className="font-medium text-red-700">unreachable</span>
          )}
        </p>
        {health === "err" && healthDetail ? (
          <pre className="max-h-20 overflow-auto text-xs leading-relaxed text-ink-subtle">{healthDetail}</pre>
        ) : null}
      </GuidedSection>

      <GuidedSection title="Start here" divided>
        <ol className="space-y-3 text-sm leading-relaxed text-ink-secondary">
          {flowSteps.map((step, index) => (
            <li key={step.to} className="flex gap-3">
              <span className="w-4 shrink-0 tabular-nums text-ink-subtle">{index + 1}.</span>
              <Link to={step.to} className="text-primary hover:underline">
                {step.label}
              </Link>
            </li>
          ))}
        </ol>
      </GuidedSection>

      {orgReady ? (
        <GuidedSection title="Shortcuts">
          <nav className="flex flex-wrap gap-x-6 gap-y-2 text-sm">
            <Link
              to={`/app/organizations/${encodeURIComponent(organizationId)}/members`}
              className="font-medium text-primary hover:underline"
            >
              Members
            </Link>
            <Link to="/app/billing" className="font-medium text-primary hover:underline">
              Billing
            </Link>
            <Link to="/app/projects" className="font-medium text-primary hover:underline">
              Projects
            </Link>
            <Link to="/app/agents" className="font-medium text-primary hover:underline">
              Agents
            </Link>
            <Link to="/app/chat" className="font-medium text-primary hover:underline">
              Chat
            </Link>
            <Link to="/app/skills" className="font-medium text-primary hover:underline">
              Skills
            </Link>
            <Link to="/app/directives" className="font-medium text-primary hover:underline">
              Directives
            </Link>
            <Link to="/app/templates" className="font-medium text-primary hover:underline">
              Templates
            </Link>
          </nav>
        </GuidedSection>
      ) : signedIn ? (
        <SessionGate requirement="org" />
      ) : null}
    </div>
  );
}
