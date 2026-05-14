import { useCallback, useEffect, useRef, useState } from "react";
import { Link, useParams } from "react-router-dom";

import { apiFetch, apiErrorMessage } from "@/lib/api";
import { nameField } from "@/lib/resourceName";
import type { OrgMemberRow, ProjectMemberRow, ProjectRoleRow } from "@/app/types";
import { useWorkbenchStore } from "@/store/workbenchStore";

function parseMembers(json: unknown): ProjectMemberRow[] {
  if (!json || typeof json !== "object") return [];
  const o = json as Record<string, unknown>;
  const raw = o.members;
  if (!Array.isArray(raw)) return [];
  const out: ProjectMemberRow[] = [];
  for (const item of raw) {
    if (!item || typeof item !== "object") continue;
    const r = item as Record<string, unknown>;
    out.push({
      id: typeof r.id === "string" ? r.id : "",
      projectId: typeof r.projectId === "string" ? r.projectId : "",
      accountId: typeof r.accountId === "string" ? r.accountId : "",
      roleId: typeof r.roleId === "string" ? r.roleId : "",
    });
  }
  return out;
}

function parseOrgMembers(json: unknown): OrgMemberRow[] {
  if (!json || typeof json !== "object") return [];
  const o = json as Record<string, unknown>;
  const raw = o.members;
  if (!Array.isArray(raw)) return [];
  const out: OrgMemberRow[] = [];
  for (const item of raw) {
    if (!item || typeof item !== "object") continue;
    const r = item as Record<string, unknown>;
    out.push({
      id: typeof r.id === "string" ? r.id : "",
      accountId: typeof r.accountId === "string" ? r.accountId : "",
      organizationId: typeof r.organizationId === "string" ? r.organizationId : "",
      isOrganizationOwner: typeof r.isOrganizationOwner === "boolean" ? r.isOrganizationOwner : false,
      roleId: typeof r.roleId === "string" ? r.roleId : undefined,
      status: typeof r.status === "string" ? r.status : "",
    });
  }
  return out;
}

function parseProjectRoles(json: unknown): ProjectRoleRow[] {
  if (!json || typeof json !== "object") return [];
  const raw = (json as Record<string, unknown>).roles;
  if (!Array.isArray(raw)) return [];
  const out: ProjectRoleRow[] = [];
  for (const item of raw) {
    if (!item || typeof item !== "object") continue;
    const r = item as Record<string, unknown>;
    out.push({
      id: typeof r.id === "string" ? r.id : "",
      name: typeof r.name === "string" ? r.name : "",
      description: typeof r.description === "string" ? r.description : "",
      permissions: [],
    });
  }
  return out;
}

export function AppProjectMembersPage() {
  const { projectId = "" } = useParams();
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);
  const organizationId = useWorkbenchStore((s) => s.organizationId);

  const [members, setMembers] = useState<ProjectMemberRow[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);
  const [msg, setMsg] = useState<string | null>(null);

  const [crumbProjectName, setCrumbProjectName] = useState<string | null>(null);

  // Org members for account autocomplete
  const [orgMembers, setOrgMembers] = useState<OrgMemberRow[]>([]);

  // Project roles for role autocomplete
  const [projectRoles, setProjectRoles] = useState<ProjectRoleRow[]>([]);

  // Add member form
  const [addAccountId, setAddAccountId] = useState("");
  const [addMemberFilter, setAddMemberFilter] = useState("");
  const [addMemberDropdownOpen, setAddMemberDropdownOpen] = useState(false);
  const addMemberDropdownRef = useRef<HTMLDivElement>(null);
  const [addRoleName, setAddRoleName] = useState("");
  const [addRoleFilter, setAddRoleFilter] = useState("");
  const [addRoleDropdownOpen, setAddRoleDropdownOpen] = useState(false);
  const addRoleDropdownRef = useRef<HTMLDivElement>(null);
  const [addBusy, setAddBusy] = useState(false);

  // Update member form
  const [updateAccountId, setUpdateAccountId] = useState("");
  const [updateMemberFilter, setUpdateMemberFilter] = useState("");
  const [updateMemberDropdownOpen, setUpdateMemberDropdownOpen] = useState(false);
  const updateMemberDropdownRef = useRef<HTMLDivElement>(null);
  const [updateRoleName, setUpdateRoleName] = useState("");
  const [updateRoleFilter, setUpdateRoleFilter] = useState("");
  const [updateRoleDropdownOpen, setUpdateRoleDropdownOpen] = useState(false);
  const updateRoleDropdownRef = useRef<HTMLDivElement>(null);
  const [updateBusy, setUpdateBusy] = useState<Record<string, boolean>>({});

  const loadMembers = useCallback(
    async (opts?: { quiet?: boolean }) => {
      const quiet = opts?.quiet === true;
      if (!quiet) setLoading(true);
      setError(null);
      if (!bearerToken.trim() || !organizationId.trim() || !projectId.trim()) {
        if (!quiet) setLoading(false);
        return;
      }
      const path = `/v1/projects/${encodeURIComponent(projectId)}/members`;
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path,
        bearerToken,
        organizationId,
        withOrgHeader: true,
      });
      if (!res.ok) {
        setError(apiErrorMessage(res));
        setMembers([]);
      } else {
        setMembers(parseMembers(res.json));
      }
      if (!quiet) setLoading(false);
    },
    [projectId, useProxy, apiBaseUrl, bearerToken, organizationId],
  );

  useEffect(() => {
    void loadMembers();
  }, [loadMembers]);

  useEffect(() => {
    let cancelled = false;
    if (!projectId.trim() || !bearerToken.trim() || !organizationId.trim()) return;
    void (async () => {
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path: `/v1/projects/${encodeURIComponent(projectId)}`,
        bearerToken,
        organizationId,
        withOrgHeader: true,
      });
      if (cancelled) return;
      setCrumbProjectName(res.ok ? nameField(res.json) : null);
    })();
    return () => { cancelled = true; };
  }, [projectId, useProxy, apiBaseUrl, bearerToken, organizationId]);

  // Fetch org members for account autocomplete
  useEffect(() => {
    let cancelled = false;
    if (!bearerToken.trim() || !organizationId.trim()) return;
    void (async () => {
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path: "/v1/organizations/members",
        bearerToken,
        organizationId,
        withOrgHeader: true,
      });
      if (cancelled) return;
      if (res.ok) setOrgMembers(parseOrgMembers(res.json));
    })();
    return () => { cancelled = true; };
  }, [useProxy, apiBaseUrl, bearerToken, organizationId]);

  // Fetch project roles for role autocomplete
  useEffect(() => {
    let cancelled = false;
    if (!bearerToken.trim()) return;
    void (async () => {
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path: "/v1/projects/roles",
        bearerToken,
        withOrgHeader: false,
      });
      if (cancelled) return;
      if (res.ok) setProjectRoles(parseProjectRoles(res.json));
    })();
    return () => { cancelled = true; };
  }, [useProxy, apiBaseUrl, bearerToken]);

  // Close dropdowns on outside click
  useEffect(() => {
    function onClick(e: MouseEvent) {
      if (addMemberDropdownRef.current && !addMemberDropdownRef.current.contains(e.target as Node)) {
        setAddMemberDropdownOpen(false);
      }
      if (addRoleDropdownRef.current && !addRoleDropdownRef.current.contains(e.target as Node)) {
        setAddRoleDropdownOpen(false);
      }
      if (updateMemberDropdownRef.current && !updateMemberDropdownRef.current.contains(e.target as Node)) {
        setUpdateMemberDropdownOpen(false);
      }
      if (updateRoleDropdownRef.current && !updateRoleDropdownRef.current.contains(e.target as Node)) {
        setUpdateRoleDropdownOpen(false);
      }
    }
    document.addEventListener("mousedown", onClick);
    return () => document.removeEventListener("mousedown", onClick);
  }, []);

  const filteredAddMembers = orgMembers.filter((m) =>
    m.accountId.toLowerCase().includes(addMemberFilter.toLowerCase())
  );

  const filteredAddRoles = projectRoles.filter((r) =>
    r.name.toLowerCase().includes(addRoleFilter.toLowerCase())
  );

  const filteredUpdateMembers = orgMembers.filter((m) =>
    m.accountId.toLowerCase().includes(updateMemberFilter.toLowerCase())
  );

  const filteredUpdateRoles = projectRoles.filter((r) =>
    r.name.toLowerCase().includes(updateRoleFilter.toLowerCase())
  );

  const roleNameById: Record<string, string> = {};
  for (const r of projectRoles) {
    if (r.id && r.name) roleNameById[r.id] = r.name;
  }

  const orgMemberByAccountId: Record<string, OrgMemberRow> = {};
  for (const m of orgMembers) {
    if (m.accountId) orgMemberByAccountId[m.accountId] = m;
  }

  function statusBadge(s: string) {
    if (s === "active") return "bg-green-100 text-green-800";
    if (s === "invited") return "bg-amber-100 text-amber-800";
    return "bg-red-100 text-red-800";
  }

  async function addMember(e: React.FormEvent) {
    e.preventDefault();
    if (!bearerToken.trim()) return;
    setAddBusy(true);
    setMsg(null);
    const path = `/v1/projects/${encodeURIComponent(projectId)}/members`;
    const body: Record<string, string> = { accountId: addAccountId.trim() };
    if (addRoleName.trim()) body.roleName = addRoleName.trim();
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path,
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body,
    });
    setAddBusy(false);
    if (!res.ok) {
      setMsg(apiErrorMessage(res));
      return;
    }
    setMsg("Member added.");
    setAddAccountId("");
    setAddMemberFilter("");
    setAddRoleName("");
    setAddRoleFilter("");
    await loadMembers({ quiet: true });
  }

  async function updateMember(e: React.FormEvent) {
    e.preventDefault();
    if (!updateAccountId.trim() || !updateRoleName.trim()) return;
    const key = updateAccountId;
    setUpdateBusy((p) => ({ ...p, [key]: true }));
    setMsg(null);
    const path = `/v1/projects/${encodeURIComponent(projectId)}/members/${encodeURIComponent(updateAccountId)}`;
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "PATCH",
      path,
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body: { roleName: updateRoleName.trim() || undefined },
    });
    setUpdateBusy((p) => ({ ...p, [key]: false }));
    if (!res.ok) {
      setMsg(`Update failed: ${apiErrorMessage(res)}`);
      return;
    }
    setMsg("Member updated.");
    setUpdateAccountId("");
    setUpdateMemberFilter("");
    setUpdateRoleName("");
    setUpdateRoleFilter("");
    await loadMembers({ quiet: true });
  }

  async function removeMember(accountId: string) {
    if (!window.confirm("Remove this member?")) return;
    const path = `/v1/projects/${encodeURIComponent(projectId)}/members/${encodeURIComponent(accountId)}`;
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "DELETE",
      path,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (!res.ok && res.status !== 204) {
      setMsg(`Remove failed: ${apiErrorMessage(res)}`);
      return;
    }
    setMsg("Member removed.");
    await loadMembers({ quiet: true });
  }

  return (
    <div className="space-y-6">
      <nav aria-label="Breadcrumb" className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-ink-secondary">
        <Link to="/app/projects" className="shrink-0 font-medium text-primary hover:underline">
          Projects
        </Link>
        <span className="shrink-0 text-ink-subtle" aria-hidden>/</span>
        <Link
          to={`/app/projects/${encodeURIComponent(projectId)}`}
          className="min-w-0 max-w-[min(14rem,42vw)] truncate font-medium text-primary hover:underline"
          title={crumbProjectName ?? undefined}
        >
          {crumbProjectName ?? "Project"}
        </Link>
        <span className="shrink-0 text-ink-subtle" aria-hidden>/</span>
        <span className="font-medium text-ink-secondary" aria-current="page">Members</span>
      </nav>

      <div>
        <h1 className="text-xl font-semibold tracking-tight text-ink">Project members</h1>
        <p className="mt-1 font-mono text-xs text-ink-muted">{projectId}</p>
      </div>

      {msg ? (
        <div className="rounded-md border border-blue-200 bg-blue-50 px-3 py-2 text-sm text-blue-900">{msg}</div>
      ) : null}

      <section className="wb-callout wb-callout-pad">
        <h4 className="text-sm font-semibold text-ink-secondary">Add member</h4>
        <form className="mt-3 grid gap-3 sm:grid-cols-2" onSubmit={(e) => void addMember(e)}>
          <div className="space-y-1" ref={addMemberDropdownRef}>
            <label className="text-xs font-medium text-ink-secondary" htmlFor="add-acct">Account</label>
            <input
              id="add-acct"
              className="w-full rounded-md border border-border-strong px-3 py-2 text-sm shadow-sm focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent font-mono"
              value={addMemberFilter || addAccountId}
              onChange={(e) => {
                setAddMemberFilter(e.target.value);
                setAddAccountId("");
                setAddMemberDropdownOpen(true);
              }}
              onFocus={() => { setAddMemberFilter(""); setAddMemberDropdownOpen(true); }}
              placeholder="Search org members…"
              autoComplete="off"
            />
            {addMemberDropdownOpen && orgMembers.length > 0 ? (
              <div className="relative">
                <div className="absolute z-10 mt-1 w-full rounded-md border border-border-strong bg-white shadow-lg max-h-44 overflow-auto">
                  {filteredAddMembers.map((m) => (
                    <button
                      key={m.accountId}
                      type="button"
                      className="w-full px-3 py-2 text-left text-sm hover:bg-mint-50 text-ink-secondary"
                      onClick={() => {
                        setAddAccountId(m.accountId);
                        setAddMemberFilter("");
                        setAddMemberDropdownOpen(false);
                      }}
                    >
                      <code className="font-mono text-xs text-ink">{m.accountId}</code>
                      {m.status !== "active" ? (
                        <span className="ml-2 text-xs text-ink-muted">({m.status})</span>
                      ) : null}
                    </button>
                  ))}
                  {filteredAddMembers.length === 0 ? (
                    <p className="px-3 py-2 text-xs text-ink-muted">No matching members</p>
                  ) : null}
                </div>
              </div>
            ) : null}
          </div>
          <div className="space-y-1" ref={addRoleDropdownRef}>
            <label className="text-xs font-medium text-ink-secondary" htmlFor="add-role">Role</label>
            <input
              id="add-role"
              className="w-full rounded-md border border-border-strong px-3 py-2 text-sm shadow-sm focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent"
              value={addRoleFilter || addRoleName}
              onChange={(e) => {
                setAddRoleFilter(e.target.value);
                setAddRoleName("");
                setAddRoleDropdownOpen(true);
              }}
              onFocus={() => { setAddRoleFilter(""); setAddRoleDropdownOpen(true); }}
              placeholder="developer"
              autoComplete="off"
            />
            {addRoleDropdownOpen && projectRoles.length > 0 ? (
              <div className="relative">
                <div className="absolute z-10 mt-1 w-full rounded-md border border-border-strong bg-white shadow-lg max-h-44 overflow-auto">
                  {filteredAddRoles.map((r) => (
                    <button
                      key={r.id}
                      type="button"
                      className="w-full px-3 py-2 text-left text-sm hover:bg-mint-50 text-ink-secondary"
                      onClick={() => {
                        setAddRoleName(r.name);
                        setAddRoleFilter("");
                        setAddRoleDropdownOpen(false);
                      }}
                    >
                      <span className="font-medium text-ink">{r.name}</span>
                      {r.description ? <span className="ml-2 text-xs text-ink-muted">{r.description}</span> : null}
                    </button>
                  ))}
                  {filteredAddRoles.length === 0 ? (
                    <p className="px-3 py-2 text-xs text-ink-muted">No matching roles</p>
                  ) : null}
                </div>
              </div>
            ) : null}
          </div>
          <div className="sm:col-span-2">
            <button
              type="submit"
              disabled={addBusy || !addAccountId.trim()}
              className="rounded-md bg-primary px-4 py-2 text-sm font-medium text-white hover:bg-primary-hover disabled:opacity-50"
            >
              {addBusy ? "Adding…" : "Add member"}
            </button>
          </div>
        </form>
      </section>

      <section className="wb-callout wb-callout-pad">
        <h4 className="text-sm font-semibold text-ink-secondary">Update member role</h4>
        <form
          className="mt-3 flex flex-wrap items-end gap-3"
          onSubmit={(e) => void updateMember(e)}
        >
          <div className="space-y-1" ref={updateMemberDropdownRef}>
            <label className="text-xs font-medium text-ink-secondary" htmlFor="prj-upd-acct">Account</label>
            <input
              id="prj-upd-acct"
              className="w-full rounded-md border border-border-strong px-3 py-2 text-sm shadow-sm focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent font-mono"
              value={updateMemberFilter || updateAccountId}
              onChange={(e) => {
                setUpdateMemberFilter(e.target.value);
                setUpdateAccountId("");
                setUpdateMemberDropdownOpen(true);
              }}
              onFocus={() => { setUpdateMemberFilter(""); setUpdateMemberDropdownOpen(true); }}
              placeholder="Search org members…"
              autoComplete="off"
            />
            {updateMemberDropdownOpen && orgMembers.length > 0 ? (
              <div className="relative">
                <div className="absolute z-10 mt-1 w-full rounded-md border border-border-strong bg-white shadow-lg max-h-44 overflow-auto">
                  {filteredUpdateMembers.map((m) => (
                    <button
                      key={m.accountId}
                      type="button"
                      className="w-full px-3 py-2 text-left text-sm hover:bg-mint-50 text-ink-secondary"
                      onClick={() => {
                        setUpdateAccountId(m.accountId);
                        setUpdateMemberFilter("");
                        setUpdateMemberDropdownOpen(false);
                      }}
                    >
                      <code className="font-mono text-xs text-ink">{m.accountId}</code>
                      {m.status !== "active" ? (
                        <span className="ml-2 text-xs text-ink-muted">({m.status})</span>
                      ) : null}
                    </button>
                  ))}
                  {filteredUpdateMembers.length === 0 ? (
                    <p className="px-3 py-2 text-xs text-ink-muted">No matching members</p>
                  ) : null}
                </div>
              </div>
            ) : null}
          </div>
          <div className="space-y-1" ref={updateRoleDropdownRef}>
            <label className="text-xs font-medium text-ink-secondary" htmlFor="prj-upd-role">New role</label>
            <input
              id="prj-upd-role"
              className="w-full rounded-md border border-border-strong px-3 py-2 text-sm shadow-sm focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent"
              value={updateRoleFilter || updateRoleName}
              onChange={(e) => {
                setUpdateRoleFilter(e.target.value);
                setUpdateRoleName("");
                setUpdateRoleDropdownOpen(true);
              }}
              onFocus={() => { setUpdateRoleFilter(""); setUpdateRoleDropdownOpen(true); }}
              placeholder="viewer"
              autoComplete="off"
            />
            {updateRoleDropdownOpen && projectRoles.length > 0 ? (
              <div className="relative">
                <div className="absolute z-10 mt-1 w-full rounded-md border border-border-strong bg-white shadow-lg max-h-44 overflow-auto">
                  {filteredUpdateRoles.map((r) => (
                    <button
                      key={r.id}
                      type="button"
                      className="w-full px-3 py-2 text-left text-sm hover:bg-mint-50 text-ink-secondary"
                      onClick={() => {
                        setUpdateRoleName(r.name);
                        setUpdateRoleFilter("");
                        setUpdateRoleDropdownOpen(false);
                      }}
                    >
                      <span className="font-medium text-ink">{r.name}</span>
                      {r.description ? <span className="ml-2 text-xs text-ink-muted">{r.description}</span> : null}
                    </button>
                  ))}
                  {filteredUpdateRoles.length === 0 ? (
                    <p className="px-3 py-2 text-xs text-ink-muted">No matching roles</p>
                  ) : null}
                </div>
              </div>
            ) : null}
          </div>
          <button
            type="submit"
            disabled={!updateAccountId.trim() || !updateRoleName.trim()}
            className="rounded-md bg-primary px-4 py-2 text-sm font-medium text-white hover:bg-primary-hover disabled:opacity-50"
          >
            Update
          </button>
        </form>
      </section>

      {loading ? <p className="text-sm text-ink-secondary">Loading…</p> : null}
      {error ? (
        <div className="rounded-md border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-900">{error}</div>
      ) : null}

      {!loading && !error && members.length > 0 ? (
        <section className="wb-card overflow-hidden">
          <table className="min-w-full text-left text-sm">
            <thead className="bg-surface text-xs font-semibold uppercase text-ink-secondary">
              <tr>
                <th className="px-3 py-2">Account ID</th>
                <th className="px-3 py-2">Role</th>
                <th className="px-3 py-2">Actions</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-mint-200">
              {members.map((m) => (
                <tr key={m.accountId}>
                  <td className="px-3 py-2">
                    <div className="flex items-center gap-2">
                      <code className="font-mono text-xs text-ink-muted max-w-[12rem] truncate">{m.accountId}</code>
                      {orgMemberByAccountId[m.accountId] ? (
                        <>
                          <span className={`inline-block rounded-full px-2 py-0.5 text-xs font-medium ${statusBadge(orgMemberByAccountId[m.accountId].status)}`}>
                            {orgMemberByAccountId[m.accountId].status}
                          </span>
                          {orgMemberByAccountId[m.accountId].isOrganizationOwner ? (
                            <span className="text-xs font-medium text-amber-700">Owner</span>
                          ) : null}
                        </>
                      ) : null}
                    </div>
                  </td>
                  <td className="max-w-[8rem] truncate px-3 py-2 text-xs text-ink-muted">{roleNameById[m.roleId] || m.roleId || "—"}</td>
                  <td className="px-3 py-2">
                    <button
                      type="button"
                      disabled={updateBusy[m.accountId]}
                      onClick={() => void removeMember(m.accountId)}
                      className="rounded border border-red-200 bg-white px-2 py-1 text-xs font-medium text-red-600 hover:bg-red-50 disabled:opacity-50"
                    >
                      Remove
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      ) : null}
    </div>
  );
}
