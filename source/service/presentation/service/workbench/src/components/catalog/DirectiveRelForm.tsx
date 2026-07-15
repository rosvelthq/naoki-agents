import { useCallback, useEffect, useState } from "react";

import { FormField, WbInput } from "@/components/workbench/FormField";
import type { AgentRow, DirectiveRel, RepoLinkRow } from "@/app/types";
import { JOB_KINDS } from "@/app/types";
import { apiFetch } from "@/lib/api";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";

type ProjectOption = { id: string; name: string };

type DirectiveRelFormProps = {
  value: DirectiveRel;
  onChange: (rel: DirectiveRel) => void;
  agents: AgentRow[];
};

function toggleId(list: string[], id: string): string[] {
  return list.includes(id) ? list.filter((x) => x !== id) : [...list, id];
}

function parseRepoLinks(json: unknown): RepoLinkRow[] {
  if (!json || typeof json !== "object") return [];
  const o = json as Record<string, unknown>;
  if (!Array.isArray(o.items)) return [];
  const out: RepoLinkRow[] = [];
  for (const raw of o.items) {
    if (!raw || typeof raw !== "object") continue;
    const r = raw as Record<string, unknown>;
    if (typeof r.id !== "string") continue;
    out.push({
      id: r.id,
      project_id: typeof r.project_id === "string" ? r.project_id : "",
      installation_id: typeof r.installation_id === "string" ? r.installation_id : "",
      provider: typeof r.provider === "string" ? r.provider : "",
      repository_id: typeof r.repository_id === "string" ? r.repository_id : "",
      repo_id: typeof r.repo_id === "number" ? r.repo_id : 0,
      repo_full_name: typeof r.repo_full_name === "string" ? r.repo_full_name : "",
      default_branch: typeof r.default_branch === "string" ? r.default_branch : "",
      created_by_user_id: typeof r.created_by_user_id === "string" ? r.created_by_user_id : "",
      created_at: typeof r.created_at === "string" ? r.created_at : "",
    });
  }
  return out;
}

function parseProjects(json: unknown): ProjectOption[] {
  if (!json || typeof json !== "object") return [];
  const o = json as Record<string, unknown>;
  if (!Array.isArray(o.items)) return [];
  const out: ProjectOption[] = [];
  for (const raw of o.items) {
    if (!raw || typeof raw !== "object") continue;
    const r = raw as Record<string, unknown>;
    if (typeof r.id === "string" && typeof r.name === "string") {
      out.push({ id: r.id, name: r.name });
    }
  }
  return out;
}

function MultiCheckboxGroup({
  label,
  options,
  selected,
  onToggle,
}: {
  label: string;
  options: { id: string; label: string }[];
  selected: string[];
  onToggle: (id: string) => void;
}) {
  if (options.length === 0) {
    return (
      <div>
        <p className="text-xs font-medium text-ink-muted">{label}</p>
        <p className="mt-1 text-sm text-ink-secondary">None available.</p>
      </div>
    );
  }
  return (
    <fieldset>
      <legend className="text-xs font-medium text-ink-muted">{label}</legend>
      <ul className="mt-2 space-y-1.5 text-sm">
        {options.map((opt) => (
          <li key={opt.id}>
            <label className="flex cursor-pointer items-center gap-2">
              <input
                type="checkbox"
                checked={selected.includes(opt.id)}
                onChange={() => onToggle(opt.id)}
                className="rounded border-mint-300"
              />
              <span>{opt.label}</span>
            </label>
          </li>
        ))}
      </ul>
    </fieldset>
  );
}

export function DirectiveRelForm({ value, onChange, agents }: DirectiveRelFormProps) {
  const { useProxy, apiBaseUrl, bearerToken, organizationId } = useWorkbenchSession();
  const [projects, setProjects] = useState<ProjectOption[]>([]);
  const [repoLinks, setRepoLinks] = useState<RepoLinkRow[]>([]);

  const loadProjects = useCallback(async () => {
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: "/v1/projects?limit=100",
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (res.ok) {
      setProjects(parseProjects(res.json));
    }
  }, [useProxy, apiBaseUrl, bearerToken, organizationId]);

  useEffect(() => {
    void loadProjects();
  }, [loadProjects]);

  useEffect(() => {
    let cancelled = false;
    void (async () => {
      if (value.projects.length === 0) {
        setRepoLinks([]);
        return;
      }
      const all: RepoLinkRow[] = [];
      for (const projectId of value.projects) {
        const res = await apiFetch({
          useProxy,
          apiBaseUrl,
          method: "GET",
          path: `/v1/projects/${encodeURIComponent(projectId)}/repository-links`,
          bearerToken,
          organizationId,
          withOrgHeader: true,
        });
        if (res.ok) {
          all.push(...parseRepoLinks(res.json));
        }
      }
      if (!cancelled) {
        setRepoLinks(all);
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [value.projects, useProxy, apiBaseUrl, bearerToken, organizationId]);

  const globsText = value.globs.join(", ");

  return (
    <div className="grid gap-6 sm:grid-cols-2">
      <MultiCheckboxGroup
        label="Agents"
        options={agents.map((a) => ({ id: a.id, label: a.name }))}
        selected={value.agents}
        onToggle={(id) => onChange({ ...value, agents: toggleId(value.agents, id) })}
      />
      <MultiCheckboxGroup
        label="Projects"
        options={projects.map((p) => ({ id: p.id, label: p.name }))}
        selected={value.projects}
        onToggle={(id) => {
          const nextProjects = toggleId(value.projects, id);
          const repoSet = new Set(
            repoLinks.filter((r) => nextProjects.includes(r.project_id)).map((r) => r.id),
          );
          onChange({
            ...value,
            projects: nextProjects,
            repositories: value.repositories.filter((rid) => repoSet.has(rid)),
          });
        }}
      />
      <MultiCheckboxGroup
        label="Repositories"
        options={repoLinks.map((r) => ({
          id: r.id,
          label: r.repo_full_name || r.id,
        }))}
        selected={value.repositories}
        onToggle={(id) => onChange({ ...value, repositories: toggleId(value.repositories, id) })}
      />
      <MultiCheckboxGroup
        label="Job kinds"
        options={JOB_KINDS.map((k) => ({ id: k, label: k }))}
        selected={value.jobKinds}
        onToggle={(id) => onChange({ ...value, jobKinds: toggleId(value.jobKinds, id) })}
      />
      <div className="sm:col-span-2">
        <FormField label="Globs (comma-separated)" htmlFor="directive-rel-globs">
          <WbInput
            id="directive-rel-globs"
            value={globsText}
            onChange={(e) =>
              onChange({
                ...value,
                globs: e.target.value
                  .split(",")
                  .map((s) => s.trim())
                  .filter(Boolean),
              })
            }
            placeholder="**/*.go, src/**"
          />
        </FormField>
      </div>
    </div>
  );
}

export const emptyDirectiveRel = (): DirectiveRel => ({
  agents: [],
  projects: [],
  repositories: [],
  globs: [],
  jobKinds: [],
});
