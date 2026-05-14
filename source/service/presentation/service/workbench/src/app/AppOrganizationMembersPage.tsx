import { useCallback, useEffect, useRef, useState } from "react";
import { Link, useParams } from "react-router-dom";

import { apiFetch, apiErrorMessage } from "@/lib/api";
import { nameField } from "@/lib/resourceName";
import type { OrgMemberRow, OrgRoleRow } from "@/app/types";
import { useWorkbenchStore } from "@/store/workbenchStore";

function parseMembers(json: unknown): OrgMemberRow[] {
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

const statusBadge = (s: string) => {
  if (s === "active") return "bg-green-100 text-green-800";
  if (s === "invited") return "bg-amber-100 text-amber-800";
  return "bg-red-100 text-red-800";
};

export function AppOrganizationMembersPage() {
  const { orgId = "" } = useParams();
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);
  const [members, setMembers] = useState<OrgMemberRow[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  const [crumbOrgName, setCrumbOrgName] = useState<string | null>(null);

  const [inviteEmail, setInviteEmail] = useState("");
  const [inviteRole, setInviteRole] = useState("member");
  const [inviteBusy, setInviteBusy] = useState(false);
  const [inviteMsg, setInviteMsg] = useState<string | null>(null);
  const [inviteResult, setInviteResult] = useState<{ inviteToken: string; inviteUrl: string } | null>(null);

  const [orgRoles, setOrgRoles] = useState<OrgRoleRow[]>([]);
  const [roleFilter, setRoleFilter] = useState("");
  const [roleDropdownOpen, setRoleDropdownOpen] = useState(false);
  const roleDropdownRef = useRef<HTMLDivElement>(null);

  const [roleId, setRoleId] = useState("");
  const [updateBusy, setUpdateBusy] = useState<Record<string, boolean>>({});
  const [updateMsg, setUpdateMsg] = useState<string | null>(null);

  // Update member autocomplete
  const [updateAccountId, setUpdateAccountId] = useState("");
  const [updateMemberFilter, setUpdateMemberFilter] = useState("");
  const [updateMemberDropdownOpen, setUpdateMemberDropdownOpen] = useState(false);
  const updateMemberDropdownRef = useRef<HTMLDivElement>(null);

  // Update role autocomplete
  const [updateRoleFilter, setUpdateRoleFilter] = useState("");
  const [updateRoleDropdownOpen, setUpdateRoleDropdownOpen] = useState(false);
  const updateRoleDropdownRef = useRef<HTMLDivElement>(null);

  const loadMembers = useCallback(
    async (opts?: { quiet?: boolean }) => {
      const quiet = opts?.quiet === true;
      if (!quiet) setLoading(true);
      setError(null);
      if (!bearerToken.trim()) {
        setError("Sign in first.");
        if (!quiet) setLoading(false);
        return;
      }
      if (!orgId.trim()) {
        setError("Missing organization id.");
        if (!quiet) setLoading(false);
        return;
      }
      const path = `/v1/organizations/members`;
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path,
        bearerToken,
        organizationId: orgId,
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
    [orgId, useProxy, apiBaseUrl, bearerToken],
  );

  useEffect(() => {
    void loadMembers();
  }, [loadMembers]);

  useEffect(() => {
    let cancelled = false;
    if (!orgId.trim() || !bearerToken.trim()) return;
    void (async () => {
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path: "/v1/organizations",
        bearerToken,
        organizationId: orgId,
        withOrgHeader: true,
      });
      if (cancelled) return;
      setCrumbOrgName(res.ok ? nameField(res.json) : null);
    })();
    return () => { cancelled = true; };
  }, [orgId, useProxy, apiBaseUrl, bearerToken]);

  useEffect(() => {
    let cancelled = false;
    if (!bearerToken.trim()) return;
    void (async () => {
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path: "/v1/organizations/roles",
        bearerToken,
        withOrgHeader: false,
      });
      if (cancelled) return;
      if (res.ok) {
        const json = res.json;
        const raw = json && typeof json === "object" ? (json as Record<string, unknown>).roles : undefined;
        if (Array.isArray(raw)) {
          const roles: OrgRoleRow[] = [];
          for (const r of raw) {
            if (!r || typeof r !== "object") continue;
            const item = r as Record<string, unknown>;
            roles.push({
              id: typeof item.id === "string" ? item.id : "",
              name: typeof item.name === "string" ? item.name : "",
              description: typeof item.description === "string" ? item.description : "",
              permissions: [],
            });
          }
          setOrgRoles(roles);
        }
      }
    })();
    return () => { cancelled = true; };
  }, [useProxy, apiBaseUrl, bearerToken]);

  useEffect(() => {
    function onClick(e: MouseEvent) {
      if (roleDropdownRef.current && !roleDropdownRef.current.contains(e.target as Node)) {
        setRoleDropdownOpen(false);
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

  const orgRoleNameById: Record<string, string> = {};
  for (const r of orgRoles) {
    if (r.id && r.name) orgRoleNameById[r.id] = r.name;
  }

  async function inviteMember(e: React.FormEvent) {
    e.preventDefault();
    if (!bearerToken.trim()) return;
    setInviteBusy(true);
    setInviteMsg(null);
    setInviteResult(null);
    const path = `/v1/organizations/members/invite`;
    const body: Record<string, string> = { email: inviteEmail.trim() };
    if (inviteRole.trim()) body.roleName = inviteRole.trim();
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path,
      bearerToken,
      organizationId: orgId,
      withOrgHeader: true,
      body,
    });
    setInviteBusy(false);
    if (!res.ok) {
      setInviteMsg(apiErrorMessage(res));
      return;
    }
    const data = res.json && typeof res.json === "object" ? (res.json as Record<string, unknown>) : {};
    const inviteToken = typeof data.inviteToken === "string" ? data.inviteToken : "";
    const inviteUrl = typeof data.inviteUrl === "string" ? data.inviteUrl : "";
    setInviteResult({ inviteToken, inviteUrl });
    setInviteMsg("Invite created.");
    setInviteEmail("");
    await loadMembers({ quiet: true });
  }

  async function updateMember(accountId: string, isOwner?: boolean, newRoleId?: string) {
    const key = accountId;
    setUpdateBusy((p) => ({ ...p, [key]: true }));
    setUpdateMsg(null);
    const path = `/v1/organizations/members/${encodeURIComponent(accountId)}`;
    const body: Record<string, unknown> = {};
    if (isOwner !== undefined) body.isOrganizationOwner = isOwner;
    if (newRoleId !== undefined) body.roleId = newRoleId || null;
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "PATCH",
      path,
      bearerToken,
      organizationId: orgId,
      withOrgHeader: true,
      body,
    });
    setUpdateBusy((p) => ({ ...p, [key]: false }));
    if (!res.ok) {
      setUpdateMsg(`Update failed: ${apiErrorMessage(res)}`);
      return;
    }
    setUpdateMsg("Member updated.");
    await loadMembers({ quiet: true });
  }

  async function removeMember(accountId: string) {
    if (!window.confirm("Remove this member?")) return;
    const path = `/v1/organizations/members/${encodeURIComponent(accountId)}`;
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "DELETE",
      path,
      bearerToken,
      organizationId: orgId,
      withOrgHeader: true,
    });
    if (!res.ok && res.status !== 204) {
      setUpdateMsg(`Remove failed: ${apiErrorMessage(res)}`);
      return;
    }
    setUpdateMsg("Member removed.");
    await loadMembers({ quiet: true });
  }

  return (
    <div className="space-y-6">
      <nav aria-label="Breadcrumb" className="flex flex-wrap items-center gap-x-2 gap-y-1 text-sm text-ink-secondary">
        <Link to="/app/organizations" className="shrink-0 font-medium text-primary hover:underline">
          Organizations
        </Link>
        <span className="shrink-0 text-ink-subtle" aria-hidden>/</span>
        <Link
          to={`/app/organizations/${encodeURIComponent(orgId)}`}
          className="min-w-0 max-w-[min(14rem,42vw)] truncate font-medium text-primary hover:underline"
          title={crumbOrgName ?? undefined}
        >
          {crumbOrgName ?? "Organization"}
        </Link>
        <span className="shrink-0 text-ink-subtle" aria-hidden>/</span>
        <span className="font-medium text-ink-secondary" aria-current="page">Members</span>
      </nav>

      <div>
        <h1 className="text-xl font-semibold tracking-tight text-ink">Members</h1>
        <p className="mt-1 font-mono text-xs text-ink-muted">{orgId}</p>
      </div>

      <section className="wb-callout wb-callout-pad">
        <h4 className="text-sm font-semibold text-ink-secondary">Invite member</h4>
        <form className="mt-3 space-y-3" onSubmit={(e) => void inviteMember(e)}>
          <div className="grid gap-3 sm:grid-cols-2">
            <div className="space-y-1">
              <label className="text-xs font-medium text-ink-secondary" htmlFor="inv-email">Email</label>
              <input
                id="inv-email"
                className="w-full rounded-md border border-border-strong px-3 py-2 text-sm shadow-sm focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent"
                value={inviteEmail}
                onChange={(e) => setInviteEmail(e.target.value)}
                placeholder="colleague@example.com"
                type="email"
                required
              />
            </div>
            <div className="space-y-1" ref={roleDropdownRef}>
              <label className="text-xs font-medium text-ink-secondary" htmlFor="inv-role">Role</label>
              <input
                id="inv-role"
                className="w-full rounded-md border border-border-strong px-3 py-2 text-sm shadow-sm focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent"
                value={roleFilter}
                onChange={(e) => { setRoleFilter(e.target.value); setRoleDropdownOpen(true); }}
                onFocus={() => { setRoleFilter(""); setRoleDropdownOpen(true); }}
                placeholder={inviteRole || "member"}
                autoComplete="off"
              />
              {roleDropdownOpen && orgRoles.length > 0 ? (
                <div className="relative">
                  <div className="absolute z-10 mt-1 w-full rounded-md border border-border-strong bg-white shadow-lg max-h-44 overflow-auto">
                    {orgRoles
                      .filter((r) => r.name.toLowerCase().includes(roleFilter.toLowerCase()))
                      .map((r) => (
                        <button
                          key={r.id}
                          type="button"
                          className="w-full px-3 py-2 text-left text-sm hover:bg-mint-50 text-ink-secondary"
                          onClick={() => { setInviteRole(r.name); setRoleFilter(""); setRoleDropdownOpen(false); }}
                        >
                          <span className="font-medium text-ink">{r.name}</span>
                          {r.description ? <span className="ml-2 text-xs text-ink-muted">{r.description}</span> : null}
                        </button>
                      ))}
                    {orgRoles.filter((r) => r.name.toLowerCase().includes(roleFilter.toLowerCase())).length === 0 ? (
                      <p className="px-3 py-2 text-xs text-ink-muted">No matching roles</p>
                    ) : null}
                  </div>
                </div>
              ) : null}
            </div>
          </div>
          <button
            type="submit"
            disabled={inviteBusy}
            className="rounded-md bg-primary px-4 py-2 text-sm font-medium text-white hover:bg-primary-hover disabled:opacity-50"
          >
            {inviteBusy ? "Inviting…" : "Send invite"}
          </button>
        </form>
        {inviteMsg ? <p className="mt-2 text-sm text-ink-secondary">{inviteMsg}</p> : null}
        {inviteResult ? (
          <div className="mt-3 rounded-md bg-surface p-3 text-xs space-y-1">
            <p><span className="font-medium">Token:</span> <code className="font-mono">{inviteResult.inviteToken}</code></p>
            <p><span className="font-medium">URL:</span> <code className="font-mono">{inviteResult.inviteUrl}</code></p>
          </div>
        ) : null}
      </section>

      {updateMsg ? (
        <div className="rounded-md border border-blue-200 bg-blue-50 px-3 py-2 text-sm text-blue-900">{updateMsg}</div>
      ) : null}

      <section className="wb-callout wb-callout-pad">
        <h4 className="text-sm font-semibold text-ink-secondary">Update member role</h4>
        <form
          className="mt-3 flex flex-wrap items-end gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            if (updateAccountId.trim()) void updateMember(updateAccountId, undefined, roleId || undefined);
          }}
        >
          <div className="space-y-1" ref={updateMemberDropdownRef}>
            <label className="text-xs font-medium text-ink-secondary" htmlFor="upd-account">Account</label>
            <input
              id="upd-account"
              className="w-full rounded-md border border-border-strong px-3 py-2 text-sm shadow-sm focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent font-mono"
              value={updateMemberFilter || updateAccountId}
              onChange={(e) => { setUpdateMemberFilter(e.target.value); setUpdateAccountId(""); setUpdateMemberDropdownOpen(true); }}
              onFocus={() => { setUpdateMemberFilter(""); setUpdateMemberDropdownOpen(true); }}
              placeholder="Search org members…"
              autoComplete="off"
            />
            {updateMemberDropdownOpen && members.length > 0 ? (
              <div className="relative">
                <div className="absolute z-10 mt-1 w-full rounded-md border border-border-strong bg-white shadow-lg max-h-44 overflow-auto">
                  {members
                    .filter((m) => m.accountId.toLowerCase().includes(updateMemberFilter.toLowerCase()))
                    .map((m) => (
                      <button
                        key={m.accountId}
                        type="button"
                        className="w-full px-3 py-2 text-left text-sm hover:bg-mint-50 text-ink-secondary"
                        onClick={() => { setUpdateAccountId(m.accountId); setUpdateMemberFilter(""); setUpdateMemberDropdownOpen(false); }}
                      >
                        <code className="font-mono text-xs text-ink">{m.accountId}</code>
                        {m.status !== "active" ? (
                          <span className="ml-2 text-xs text-ink-muted">({m.status})</span>
                        ) : null}
                      </button>
                    ))}
                  {members.filter((m) => m.accountId.toLowerCase().includes(updateMemberFilter.toLowerCase())).length === 0 ? (
                    <p className="px-3 py-2 text-xs text-ink-muted">No matching members</p>
                  ) : null}
                </div>
              </div>
            ) : null}
          </div>
          <div className="space-y-1" ref={updateRoleDropdownRef}>
            <label className="text-xs font-medium text-ink-secondary" htmlFor="upd-role">Role</label>
            <input
              id="upd-role"
              className="w-full rounded-md border border-border-strong px-3 py-2 text-sm shadow-sm focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent"
              value={updateRoleFilter || (roleId ? orgRoles.find((r) => r.id === roleId)?.name || roleId : "")}
              onChange={(e) => { setUpdateRoleFilter(e.target.value); setRoleId(""); setUpdateRoleDropdownOpen(true); }}
              onFocus={() => { setUpdateRoleFilter(""); setUpdateRoleDropdownOpen(true); }}
              placeholder="Search roles…"
              autoComplete="off"
            />
            {updateRoleDropdownOpen && orgRoles.length > 0 ? (
              <div className="relative">
                <div className="absolute z-10 mt-1 w-full rounded-md border border-border-strong bg-white shadow-lg max-h-44 overflow-auto">
                  {orgRoles
                    .filter((r) => r.name.toLowerCase().includes(updateRoleFilter.toLowerCase()))
                    .map((r) => (
                      <button
                        key={r.id}
                        type="button"
                        className="w-full px-3 py-2 text-left text-sm hover:bg-mint-50 text-ink-secondary"
                        onClick={() => { setRoleId(r.id); setUpdateRoleFilter(""); setUpdateRoleDropdownOpen(false); }}
                      >
                        <span className="font-medium text-ink">{r.name}</span>
                        {r.description ? <span className="ml-2 text-xs text-ink-muted">{r.description}</span> : null}
                      </button>
                    ))}
                  {orgRoles.filter((r) => r.name.toLowerCase().includes(updateRoleFilter.toLowerCase())).length === 0 ? (
                    <p className="px-3 py-2 text-xs text-ink-muted">No matching roles</p>
                  ) : null}
                </div>
              </div>
            ) : null}
          </div>
          <button
            type="submit"
            disabled={!updateAccountId.trim()}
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
                <th className="px-3 py-2">Status</th>
                <th className="px-3 py-2">Owner</th>
                <th className="px-3 py-2">Role</th>
                <th className="px-3 py-2">Actions</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-mint-200">
              {members.map((m) => (
                <tr key={m.accountId}>
                  <td className="max-w-[12rem] truncate px-3 py-2 font-mono text-xs text-ink-muted">{m.accountId}</td>
                  <td className="px-3 py-2">
                    <span className={`inline-block rounded-full px-2 py-0.5 text-xs font-medium ${statusBadge(m.status)}`}>
                      {m.status}
                    </span>
                  </td>
                  <td className="px-3 py-2 text-ink-secondary">{m.isOrganizationOwner ? "Yes" : "—"}</td>
                  <td className="max-w-[8rem] truncate px-3 py-2 text-xs text-ink-muted">{orgRoleNameById[m.roleId || ""] || m.roleId || "—"}</td>
                  <td className="px-3 py-2">
                    <div className="flex flex-wrap gap-2">
                      {!m.isOrganizationOwner ? (
                        <button
                          type="button"
                          disabled={updateBusy[m.accountId]}
                          onClick={() => void updateMember(m.accountId, true)}
                          className="rounded border border-amber-300 bg-amber-50 px-2 py-1 text-xs font-medium text-amber-800 hover:bg-amber-100 disabled:opacity-50"
                        >
                          Make owner
                        </button>
                      ) : (
                        <button
                          type="button"
                          disabled={updateBusy[m.accountId]}
                          onClick={() => void updateMember(m.accountId, false)}
                          className="rounded border border-border-strong bg-panel px-2 py-1 text-xs font-medium text-ink-secondary hover:bg-surface disabled:opacity-50"
                        >
                          Remove owner
                        </button>
                      )}
                      <button
                        type="button"
                        disabled={updateBusy[m.accountId]}
                        onClick={() => void removeMember(m.accountId)}
                        className="rounded border border-red-200 bg-white px-2 py-1 text-xs font-medium text-red-600 hover:bg-red-50 disabled:opacity-50"
                      >
                        Remove
                      </button>
                    </div>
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
