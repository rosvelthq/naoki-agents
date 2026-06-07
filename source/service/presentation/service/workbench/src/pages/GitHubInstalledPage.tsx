import { useSearchParams } from "react-router-dom";

import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";

export function GitHubInstalledPage() {
  const [params] = useSearchParams();
  const status = params.get("status") ?? "";
  const account = params.get("account") ?? "";
  const ok = status === "ok";

  return (
    <div className="wb-stack">
      <GuidedPageIntro
        title="GitHub install"
        description="Landing screen after the GitHub App install flow. Repo linking happens later via per-user OAuth."
      />

      {ok ? (
        <GuidedSection title="Installation registered" divided>
          {account ? (
            <p className="text-sm text-ink-secondary">
              GitHub account: <code className="text-xs">{account}</code>
            </p>
          ) : null}
          <p className="text-sm text-ink-muted">
            You can now link repositories to projects from each project (per-user OAuth required).
          </p>
        </GuidedSection>
      ) : (
        <p className="text-sm text-amber-900">
          Install could not be completed. Try again from the start of the flow; if the problem persists, check the
          server logs for state validation or GitHub API errors.
        </p>
      )}
    </div>
  );
}
