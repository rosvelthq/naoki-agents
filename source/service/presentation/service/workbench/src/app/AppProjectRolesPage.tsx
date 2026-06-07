import { useEffect, useState } from "react";
import { Link } from "react-router-dom";

import { DataTable } from "@/components/workbench/DataTable";
import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { apiFetch, apiErrorMessage } from "@/lib/api";
import type { ProjectRoleRow, PermissionRow } from "@/app/types";
import { useWorkbenchStore } from "@/store/workbenchStore";

function parseRoles(json: unknown): ProjectRoleRow[] {
  if (!json || typeof json !== "object") return [];
  const o = json as Record<string, unknown>;
  const raw = o.roles;
  if (!Array.isArray(raw)) return [];
  const out: ProjectRoleRow[] = [];
  for (const item of raw) {
    if (!item || typeof item !== "object") continue;
    const r = item as Record<string, unknown>;
    const perms: PermissionRow[] = [];
    if (Array.isArray(r.permissions)) {
      for (const p of r.permissions) {
        if (!p || typeof p !== "object") continue;
        const pr = p as Record<string, unknown>;
        perms.push({
          id: typeof pr.id === "string" ? pr.id : "",
          resource: typeof pr.resource === "string" ? pr.resource : "",
          action: typeof pr.action === "string" ? pr.action : "",
          description: typeof pr.description === "string" ? pr.description : "",
        });
      }
    }
    out.push({
      id: typeof r.id === "string" ? r.id : "",
      name: typeof r.name === "string" ? r.name : "",
      description: typeof r.description === "string" ? r.description : "",
      permissions: perms,
    });
  }
  return out;
}

export function AppProjectRolesPage() {
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);

  const [roles, setRoles] = useState<ProjectRoleRow[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let cancelled = false;
    void (async () => {
      setLoading(true);
      setError(null);
      if (!bearerToken.trim()) {
        setError("Sign in first.");
        setLoading(false);
        return;
      }
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path: "/v1/projects/roles",
        bearerToken,
        withOrgHeader: false,
      });
      if (cancelled) return;
      if (!res.ok) {
        setError(apiErrorMessage(res));
        setRoles([]);
      } else {
        setRoles(parseRoles(res.json));
      }
      setLoading(false);
    })();
    return () => {
      cancelled = true;
    };
  }, [useProxy, apiBaseUrl, bearerToken]);

  if (loading) return <p className="text-sm text-ink-secondary">Loading roles…</p>;
  if (error) return <p className="text-sm text-red-700">{error}</p>;

  return (
    <div className="wb-stack">
      <GuidedPageIntro
        title="Project roles"
        description="Global role definitions and permissions."
        actions={
          <Link to="/app/roles/org" className="text-sm font-medium text-primary hover:underline">
            Org roles →
          </Link>
        }
      />

      {roles.length === 0 ? (
        <p className="text-sm text-ink-secondary">No roles found.</p>
      ) : (
        roles.map((role, index) => (
          <GuidedSection
            key={role.id}
            title={role.name}
            description={
              <>
                {role.description ? <span>{role.description} · </span> : null}
                <code className="text-xs text-ink-muted">{role.id}</code>
              </>
            }
            divided={index < roles.length - 1}
          >
            {role.permissions.length > 0 ? (
              <DataTable>
                <thead>
                  <tr>
                    <th>Resource</th>
                    <th>Action</th>
                    <th>Description</th>
                  </tr>
                </thead>
                <tbody>
                  {role.permissions.map((p) => (
                    <tr key={p.id}>
                      <td className="font-medium text-ink">{p.resource}</td>
                      <td className="font-mono text-xs text-ink-secondary">{p.action}</td>
                      <td className="text-ink-muted">{p.description}</td>
                    </tr>
                  ))}
                </tbody>
              </DataTable>
            ) : (
              <p className="text-sm text-ink-muted">No permissions.</p>
            )}
          </GuidedSection>
        ))
      )}
    </div>
  );
}
