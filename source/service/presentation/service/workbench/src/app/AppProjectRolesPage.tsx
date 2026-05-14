import { useEffect, useState } from "react";
import { Link } from "react-router-dom";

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
    return () => { cancelled = true; };
  }, [useProxy, apiBaseUrl, bearerToken]);

  if (loading) return <p className="text-sm text-ink-secondary">Loading roles…</p>;
  if (error) return (
    <div className="rounded-md border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-900">{error}</div>
  );

  return (
    <div className="space-y-8">
      <div>
        <h1 className="text-xl font-semibold tracking-tight text-ink">Project roles</h1>
        <p className="mt-1 text-sm text-ink-muted">Global role definitions and their permissions.</p>
      </div>

      {roles.length === 0 ? (
        <p className="text-sm text-ink-secondary">No roles found.</p>
      ) : (
        roles.map((role) => (
          <section key={role.id} className="wb-card wb-card-pad">
            <h3 className="text-sm font-semibold text-ink-secondary">{role.name}</h3>
            <p className="mt-1 text-xs text-ink-muted">{role.description}</p>
            <p className="mt-0.5 font-mono text-[10px] text-ink-subtle">{role.id}</p>
            {role.permissions.length > 0 ? (
              <div className="mt-3 overflow-hidden rounded-md border border-mint-200">
                <table className="min-w-full text-left text-xs">
                  <thead className="bg-surface font-semibold uppercase text-ink-secondary">
                    <tr>
                      <th className="px-3 py-1.5">Resource</th>
                      <th className="px-3 py-1.5">Action</th>
                      <th className="px-3 py-1.5">Description</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-mint-200">
                    {role.permissions.map((p) => (
                      <tr key={p.id}>
                        <td className="px-3 py-1.5 font-medium text-ink">{p.resource}</td>
                        <td className="px-3 py-1.5 font-mono text-ink-secondary">{p.action}</td>
                        <td className="px-3 py-1.5 text-ink-muted">{p.description}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            ) : (
              <p className="mt-2 text-xs text-ink-muted">No permissions.</p>
            )}
          </section>
        ))
      )}

      <div className="text-sm text-ink-secondary">
        <Link to="/app/roles/org" className="font-medium text-primary hover:underline">
          View organization roles →
        </Link>
      </div>
    </div>
  );
}
