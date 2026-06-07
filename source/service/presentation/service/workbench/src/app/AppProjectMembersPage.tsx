import { useCallback, useEffect, useMemo, useState } from "react";
import { useParams } from "react-router-dom";

import { AsyncFeedback } from "@/components/workbench/AsyncFeedback";
import { DataTable } from "@/components/workbench/DataTable";
import { GuidedBreadcrumb } from "@/components/workbench/GuidedBreadcrumb";
import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { SearchSelectField, StatusBadge } from "@/components/workbench/SearchSelectField";
import { SessionGate } from "@/components/workbench/SessionGate";
import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useAsyncList } from "@/lib/useAsyncList";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";
import { nameField } from "@/lib/resourceName";
import type { OrgMemberRow, ProjectMemberRow, ProjectRoleRow } from "@/app/types";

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
  const { useProxy, apiBaseUrl, bearerToken, organizationId, signedIn, orgReady } = useWorkbenchSession();

  const [crumbProjectName, setCrumbProjectName] = useState<string | null>(null);
  const [msg, setMsg] = useState<string | null>(null);

  const [orgMembers, setOrgMembers] = useState<OrgMemberRow[]>([]);
  const [projectRoles, setProjectRoles] = useState<ProjectRoleRow[]>([]);

  const [addAccountId, setAddAccountId] = useState("");
  const [addMemberFilter, setAddMemberFilter] = useState("");
  const [addMemberDropdownOpen, setAddMemberDropdownOpen] = useState(false);
  const [addRoleName, setAddRoleName] = useState("");
  const [addRoleFilter, setAddRoleFilter] = useState("");
  const [addRoleDropdownOpen, setAddRoleDropdownOpen] = useState(false);
  const [addBusy, setAddBusy] = useState(false);

  const [updateAccountId, setUpdateAccountId] = useState("");
  const [updateMemberFilter, setUpdateMemberFilter] = useState("");
  const [updateMemberDropdownOpen, setUpdateMemberDropdownOpen] = useState(false);
  const [updateRoleName, setUpdateRoleName] = useState("");
  const [updateRoleFilter, setUpdateRoleFilter] = useState("");
  const [updateRoleDropdownOpen, setUpdateRoleDropdownOpen] = useState(false);
  const [updateBusy, setUpdateBusy] = useState<Record<string, boolean>>({});

  const canLoad = signedIn && orgReady && Boolean(projectId.trim());

  const loadMembers = useCallback(async () => {
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: `/v1/projects/${encodeURIComponent(projectId)}/members`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (!res.ok) {
      throw new Error(apiErrorMessage(res));
    }
    return parseMembers(res.json);
  }, [projectId, useProxy, apiBaseUrl, bearerToken, organizationId]);

  const { items: members, status, error, refresh, loading } = useAsyncList({
    enabled: canLoad,
    load: loadMembers,
  });

  useEffect(() => {
    let cancelled = false;
    if (!projectId.trim() || !canLoad) return;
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
    return () => {
      cancelled = true;
    };
  }, [projectId, useProxy, apiBaseUrl, bearerToken, organizationId, canLoad]);

  useEffect(() => {
    let cancelled = false;
    if (!signedIn || !orgReady) return;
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
      if (cancelled || !res.ok) return;
      setOrgMembers(parseOrgMembers(res.json));
    })();
    return () => {
      cancelled = true;
    };
  }, [useProxy, apiBaseUrl, bearerToken, organizationId, signedIn, orgReady]);

  useEffect(() => {
    let cancelled = false;
    if (!signedIn) return;
    void (async () => {
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path: "/v1/projects/roles",
        bearerToken,
        withOrgHeader: false,
      });
      if (cancelled || !res.ok) return;
      setProjectRoles(parseProjectRoles(res.json));
    })();
    return () => {
      cancelled = true;
    };
  }, [useProxy, apiBaseUrl, bearerToken, signedIn]);

  const roleNameById = useMemo(() => {
    const map: Record<string, string> = {};
    for (const role of projectRoles) {
      if (role.id && role.name) map[role.id] = role.name;
    }
    return map;
  }, [projectRoles]);

  const orgMemberByAccountId = useMemo(() => {
    const map: Record<string, OrgMemberRow> = {};
    for (const member of orgMembers) {
      if (member.accountId) map[member.accountId] = member;
    }
    return map;
  }, [orgMembers]);

  const addMemberOptions = useMemo(
    () =>
      orgMembers
        .filter((m) => m.accountId.toLowerCase().includes(addMemberFilter.toLowerCase()))
        .map((m) => ({
          id: m.accountId,
          label: m.accountId,
          hint: m.status !== "active" ? m.status : undefined,
        })),
    [orgMembers, addMemberFilter],
  );

  const addRoleOptions = useMemo(
    () =>
      projectRoles
        .filter((r) => r.name.toLowerCase().includes(addRoleFilter.toLowerCase()))
        .map((r) => ({ id: r.id, label: r.name, hint: r.description || undefined })),
    [projectRoles, addRoleFilter],
  );

  const updateMemberOptions = useMemo(
    () =>
      orgMembers
        .filter((m) => m.accountId.toLowerCase().includes(updateMemberFilter.toLowerCase()))
        .map((m) => ({
          id: m.accountId,
          label: m.accountId,
          hint: m.status !== "active" ? m.status : undefined,
        })),
    [orgMembers, updateMemberFilter],
  );

  const updateRoleOptions = useMemo(
    () =>
      projectRoles
        .filter((r) => r.name.toLowerCase().includes(updateRoleFilter.toLowerCase()))
        .map((r) => ({ id: r.id, label: r.name, hint: r.description || undefined })),
    [projectRoles, updateRoleFilter],
  );

  async function addMember(e: React.FormEvent) {
    e.preventDefault();
    if (!canLoad || !addAccountId.trim()) return;
    setAddBusy(true);
    setMsg(null);
    const body: Record<string, string> = { accountId: addAccountId.trim() };
    if (addRoleName.trim()) body.roleName = addRoleName.trim();
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: `/v1/projects/${encodeURIComponent(projectId)}/members`,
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
    await refresh();
  }

  async function updateMember(e: React.FormEvent) {
    e.preventDefault();
    if (!updateAccountId.trim() || !updateRoleName.trim()) return;
    const key = updateAccountId;
    setUpdateBusy((prev) => ({ ...prev, [key]: true }));
    setMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "PATCH",
      path: `/v1/projects/${encodeURIComponent(projectId)}/members/${encodeURIComponent(updateAccountId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body: { roleName: updateRoleName.trim() },
    });
    setUpdateBusy((prev) => ({ ...prev, [key]: false }));
    if (!res.ok) {
      setMsg(`Update failed: ${apiErrorMessage(res)}`);
      return;
    }
    setMsg("Member updated.");
    setUpdateAccountId("");
    setUpdateMemberFilter("");
    setUpdateRoleName("");
    setUpdateRoleFilter("");
    await refresh();
  }

  async function removeMember(accountId: string) {
    if (!window.confirm("Remove this member?")) return;
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "DELETE",
      path: `/v1/projects/${encodeURIComponent(projectId)}/members/${encodeURIComponent(accountId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (!res.ok && res.status !== 204) {
      setMsg(`Remove failed: ${apiErrorMessage(res)}`);
      return;
    }
    setMsg("Member removed.");
    await refresh();
  }

  const listGate = !signedIn ? (
    <SessionGate requirement="bearer" />
  ) : !orgReady ? (
    <SessionGate requirement="org" />
  ) : null;

  return (
    <div className="wb-stack">
      <GuidedBreadcrumb
        items={[
          { label: "Projects", to: "/app/projects" },
          {
            label: crumbProjectName ?? "Project",
            to: `/app/projects/${encodeURIComponent(projectId)}`,
            title: crumbProjectName ?? undefined,
          },
          { label: "Members", current: true },
        ]}
      />

      <GuidedPageIntro
        title="Project members"
        description={<code className="text-xs">{projectId}</code>}
      />

      {msg ? <p className="text-sm text-ink-secondary">{msg}</p> : null}

      <GuidedSection
        title="Members"
        actions={
          <RefreshButton loading={loading} disabled={!canLoad} onClick={() => void refresh()} />
        }
      >
        <AsyncFeedback
          canLoad={canLoad}
          gate={listGate}
          status={status}
          error={error}
          empty={
            members.length === 0 ? (
              <p className="text-sm text-ink-secondary">No members yet.</p>
            ) : undefined
          }
        />

        {members.length > 0 ? (
          <DataTable>
            <thead>
              <tr>
                <th>Account</th>
                <th>Role</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {members.map((member) => {
                const orgMember = orgMemberByAccountId[member.accountId];
                return (
                  <tr key={member.accountId}>
                    <td>
                      <div className="flex flex-wrap items-center gap-2">
                        <code className="max-w-[12rem] truncate font-mono text-xs text-ink-muted">
                          {member.accountId}
                        </code>
                        {orgMember ? (
                          <>
                            <StatusBadge status={orgMember.status} />
                            {orgMember.isOrganizationOwner ? (
                              <span className="text-xs text-amber-800">Owner</span>
                            ) : null}
                          </>
                        ) : null}
                      </div>
                    </td>
                    <td className="max-w-[8rem] truncate text-xs text-ink-muted">
                      {roleNameById[member.roleId] || member.roleId || "—"}
                    </td>
                    <td className="text-right">
                      <button
                        type="button"
                        disabled={updateBusy[member.accountId]}
                        onClick={() => void removeMember(member.accountId)}
                        className="text-xs font-medium text-red-700 hover:underline disabled:opacity-50"
                      >
                        Remove
                      </button>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </DataTable>
        ) : null}
      </GuidedSection>

      <details className="wb-details text-sm text-ink-secondary">
        <summary>Add member</summary>
        <form className="mt-4 grid max-w-xl gap-4 sm:grid-cols-2" onSubmit={(e) => void addMember(e)}>
          <SearchSelectField
            label="Account"
            displayValue={addMemberFilter || addAccountId}
            placeholder="Search org members…"
            options={addMemberOptions}
            open={addMemberDropdownOpen}
            onOpenChange={setAddMemberDropdownOpen}
            onDisplayChange={(value) => {
              setAddMemberFilter(value);
              setAddAccountId("");
            }}
            onFocus={() => setAddMemberFilter("")}
            onSelect={(option) => {
              setAddAccountId(option.id);
              setAddMemberFilter("");
            }}
            inputClassName="font-mono text-sm"
          />
          <SearchSelectField
            label="Role"
            displayValue={addRoleFilter || addRoleName}
            placeholder="developer"
            options={addRoleOptions}
            open={addRoleDropdownOpen}
            onOpenChange={setAddRoleDropdownOpen}
            onDisplayChange={(value) => {
              setAddRoleFilter(value);
              setAddRoleName("");
            }}
            onFocus={() => setAddRoleFilter("")}
            onSelect={(option) => {
              setAddRoleName(option.label);
              setAddRoleFilter("");
            }}
          />
          <div className="sm:col-span-2">
            <button
              type="submit"
              disabled={addBusy || !addAccountId.trim()}
              className="wb-button wb-button-primary disabled:opacity-50"
            >
              {addBusy ? "Adding…" : "Add member"}
            </button>
          </div>
        </form>
      </details>

      <details className="wb-details text-sm text-ink-secondary">
        <summary>Update member role</summary>
        <form
          className="mt-4 flex max-w-2xl flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-end"
          onSubmit={(e) => void updateMember(e)}
        >
          <SearchSelectField
            label="Account"
            displayValue={updateMemberFilter || updateAccountId}
            placeholder="Search org members…"
            options={updateMemberOptions}
            open={updateMemberDropdownOpen}
            onOpenChange={setUpdateMemberDropdownOpen}
            onDisplayChange={(value) => {
              setUpdateMemberFilter(value);
              setUpdateAccountId("");
            }}
            onFocus={() => setUpdateMemberFilter("")}
            onSelect={(option) => {
              setUpdateAccountId(option.id);
              setUpdateMemberFilter("");
            }}
            inputClassName="font-mono text-sm"
            className="min-w-[12rem] flex-1"
          />
          <SearchSelectField
            label="New role"
            displayValue={updateRoleFilter || updateRoleName}
            placeholder="viewer"
            options={updateRoleOptions}
            open={updateRoleDropdownOpen}
            onOpenChange={setUpdateRoleDropdownOpen}
            onDisplayChange={(value) => {
              setUpdateRoleFilter(value);
              setUpdateRoleName("");
            }}
            onFocus={() => setUpdateRoleFilter("")}
            onSelect={(option) => {
              setUpdateRoleName(option.label);
              setUpdateRoleFilter("");
            }}
            className="min-w-[12rem] flex-1"
          />
          <button
            type="submit"
            disabled={!updateAccountId.trim() || !updateRoleName.trim()}
            className="wb-button wb-button-primary shrink-0 disabled:opacity-50"
          >
            Update
          </button>
        </form>
      </details>
    </div>
  );
}
