export function OverviewPage() {
  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-xl font-semibold tracking-tight text-ink">Overview</h2>
        <div className="wb-card wb-card-pad mt-4 space-y-4 text-sm leading-relaxed text-ink-secondary">
          <p>
            This workbench is a small developer UI for the Go presentation service HTTP API. Use{" "}
            <span className="font-medium text-ink">Guided app</span> for sign-in, projects, and tickets without editing
            JSON, or the <span className="font-medium text-ink">HTTP playground</span> for raw requests.
          </p>
          <p>
            Implementation and OpenAPI live under{" "}
            <code className="rounded-md bg-mint-100 px-1.5 py-0.5 text-xs">
              source/service/presentation/service
            </code>{" "}
            and{" "}
            <code className="rounded-md bg-mint-100 px-1.5 py-0.5 text-xs">
              source/service/adapters/httpapi/platform/docs/openapi.yaml
            </code>
            . Docs next to this folder describe E2E coverage and how to run the API locally.
          </p>
        </div>
      </div>
      <div className="rounded-xl border border-amber-200/80 bg-amber-50/90 px-4 py-3 text-sm text-amber-950 shadow-sm">
        Org-scoped routes expect a bearer access token and{" "}
        <code className="rounded bg-amber-100/90 px-1.5 py-0.5 text-xs">X-Organization-Id</code> (set both in{" "}
        <span className="font-medium">Settings</span> or the playground header helpers).
      </div>
    </div>
  );
}
