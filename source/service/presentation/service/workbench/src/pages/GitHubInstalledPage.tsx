import { useSearchParams } from "react-router-dom";

export function GitHubInstalledPage() {
  const [params] = useSearchParams();
  const status = params.get("status") ?? "";
  const account = params.get("account") ?? "";
  const ok = status === "ok";

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-xl font-semibold tracking-tight text-ink">GitHub install</h2>
        <p className="mt-1 max-w-xl text-sm text-ink-muted">
          Neutral landing screen shown after the GitHub App install flow. It does not list installations and does not
          link them to any project — repo selection happens later via per-user OAuth.
        </p>
      </div>

      {ok ? (
        <div className="wb-card wb-card-pad max-w-xl space-y-2">
          <p className="text-sm font-medium text-ink">Installation registered.</p>
          {account && (
            <p className="text-xs text-ink-muted">
              GitHub account: <code className="rounded bg-mint-100 px-1.5 py-0.5">{account}</code>
            </p>
          )}
          <p className="text-xs text-ink-muted">
            You can now link repositories to projects from each project (per-user OAuth required).
          </p>
        </div>
      ) : (
        <div className="rounded-xl border border-amber-200/80 bg-amber-50/90 px-4 py-3 text-sm text-amber-950 shadow-sm">
          Install could not be completed. Try again from the start of the flow; if the problem persists, check the
          server logs for state validation or GitHub API errors.
        </div>
      )}
    </div>
  );
}
