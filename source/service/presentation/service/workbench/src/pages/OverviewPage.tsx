import { Link } from "react-router-dom";

import { ApiScopeBadge } from "@/components/workbench/ApiScopeBadge";
import { CodePath } from "@/components/workbench/CodePath";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { PageHeader } from "@/components/workbench/PageHeader";

const links = [
  { to: "/app", title: "Guided app", description: "Orgs, projects, trackers, tickets, templates." },
  { to: "/playground", title: "HTTP playground", description: "Raw requests with presets and response inspector." },
  { to: "/api", title: "API reference", description: "Searchable route catalog — open any row in the playground." },
  { to: "/integrations/github/oauth", title: "GitHub OAuth", description: "User OAuth and repository linking." },
] as const;

const steps = [
  {
    title: "Start the API",
    body: "From repo root: go run -C scripts/service/start .",
  },
  {
    title: "Launch the workbench",
    body: "go run -C scripts/service/workbench . — merges .env and Supabase into VITE_SUPABASE_*.",
  },
  {
    title: "Authenticate",
    body: "Workspace bar → session → OTP tab. Seeded users: Impersonate tab. Optional Password tab when INTERNAL__AUTH__* flags are true.",
  },
  {
    title: "Explore",
    body: "Guided app for flows; playground or API reference for raw HTTP.",
  },
];

const authTiers = [
  { scope: "public" as const, text: "Health, OTP auth, refresh, webhooks — no headers." },
  { scope: "bearer" as const, text: "Me, templates, GitHub install — Bearer only." },
  { scope: "org" as const, text: "Projects, tickets, members — Bearer + X-Organization-Id." },
];

export function OverviewPage() {
  return (
    <div className="wb-stack">
      <PageHeader
        title="Developer workbench"
        description="Local UI for the Go presentation service."
      />

      <GuidedSection title="Jump to" divided>
        <ul className="space-y-5">
          {links.map((link) => (
            <li key={link.to}>
              <Link to={link.to} className="group block max-w-xl">
                <div className="font-medium text-primary group-hover:underline">{link.title}</div>
                <p className="mt-1 text-sm leading-relaxed text-ink-muted">{link.description}</p>
              </Link>
            </li>
          ))}
        </ul>
      </GuidedSection>

      <GuidedSection title="Getting started" divided>
        <ol className="space-y-4">
          {steps.map((step, index) => (
            <li key={step.title} className="flex gap-4">
              <span className="w-5 shrink-0 tabular-nums text-sm text-ink-subtle">{index + 1}.</span>
              <div className="min-w-0 space-y-1">
                <div className="font-medium text-ink">{step.title}</div>
                <p className="text-sm leading-relaxed text-ink-secondary">{step.body}</p>
              </div>
            </li>
          ))}
        </ol>
      </GuidedSection>

      <GuidedSection title="Auth tiers" divided>
        <ul className="space-y-4">
          {authTiers.map((tier) => (
            <li key={tier.scope} className="flex flex-col gap-2 sm:flex-row sm:items-start sm:gap-4">
              <ApiScopeBadge scope={tier.scope} />
              <p className="text-sm leading-relaxed text-ink-secondary">{tier.text}</p>
            </li>
          ))}
        </ul>
        <p className="text-sm text-ink-muted">
          Org-scoped routes need <code className="text-xs">X-Organization-Id</code> in the workspace bar.
        </p>
      </GuidedSection>

      <GuidedSection title="Source of truth">
        <ul className="space-y-2 text-sm text-ink-secondary">
          <li>
            Routes: <CodePath path="source/service/adapters/httpapi/platform/routes.go" />
          </li>
          <li>
            OpenAPI: <CodePath path="source/service/adapters/httpapi/platform/docs/openapi.yaml" />
          </li>
          <li>
            Env: <CodePath path="docs/source/service/presentation/service/configuration.md" />
          </li>
        </ul>
      </GuidedSection>
    </div>
  );
}
