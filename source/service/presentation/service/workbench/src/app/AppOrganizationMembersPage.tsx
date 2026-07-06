import { useCallback, useEffect, useMemo, useState } from "react";
import { useParams } from "react-router-dom";

import { AsyncFeedback } from "@/components/workbench/AsyncFeedback";
import { Callout } from "@/components/workbench/Callout";
import { DataTable } from "@/components/workbench/DataTable";
import { FormField, WbInput } from "@/components/workbench/FormField";
import { GuidedBreadcrumb } from "@/components/workbench/GuidedBreadcrumb";
import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { SearchSelectField, StatusBadge } from "@/components/workbench/SearchSelectField";
import { SessionGate } from "@/components/workbench/SessionGate";
import { WbButton } from "@/components/workbench/WbButton";
import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useAsyncList } from "@/lib/useAsyncList";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";
import { nameField } from "@/lib/resourceName";
import type { OrgMemberRow, OrgRoleRow } from "@/app/types";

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
      avatarSignedUrl: typeof r.avatarSignedUrl === "string" ? r.avatarSignedUrl : undefined,
    });
  }
  return out;
}

export function AppOrganizationMembersPage() {
  const { orgId = "" } = useParams();
  const { useProxy, apiBaseUrl, bearerToken, signedIn } = useWorkbenchSession();

  const [crumbOrgName, setCrumbOrgName] = useState<string | null>(null);

  const [inviteEmail, setInviteEmail] = useState("");
  const [inviteRole, setInviteRole] = useState("member");
  const [inviteBusy, setInviteBusy] = useState(false);
  const [inviteMsg, setInviteMsg] = useState<string | null>(null);
  const [inviteResult, setInviteResult] = useState<{ inviteToken: string; inviteUrl: string } | null>(null);

  const [orgRoles, setOrgRoles] = useState<OrgRoleRow[]>([]);
  const [roleFilter, setRoleFilter] = useState("");
  const [roleDropdownOpen, setRoleDropdownOpen] = useState(false);

  const [roleId, setRoleId] = useState("");
  const [updateBusy, setUpdateBusy] = useState<Record<string, boolean>>({});
  const [updateMsg, setUpdateMsg] = useState<string | null>(null);

  const [updateAccountId, setUpdateAccountId] = useState("");
  const [updateMemberFilter, setUpdateMemberFilter] = useState("");
  const [updateMemberDropdownOpen, setUpdateMemberDropdownOpen] = useState(false);

  const [updateRoleFilter, setUpdateRoleFilter] = useState("");
  const [updateRoleDropdownOpen, setUpdateRoleDropdownOpen] = useState(false);

  const canLoad = signedIn && Boolean(orgId.trim());

  const loadMembers = useCallback(async () => {
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: "/v1/organizations/members",
      bearerToken,
      organizationId: orgId,
      withOrgHeader: true,
    });
    if (!res.ok) {
      throw new Error(apiErrorMessage(res));
    }
    return parseMembers(res.json);
  }, [orgId, useProxy, apiBaseUrl, bearerToken]);

  const { items: members, status, error, refresh, loading } = useAsyncList({
    enabled: canLoad,
    load: loadMembers,
  });

  useEffect(() => {
    let cancelled = false;
    if (!orgId.trim() || !signedIn) return;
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
    return () => {
      cancelled = true;
    };
  }, [orgId, useProxy, apiBaseUrl, bearerToken, signedIn]);

  useEffect(() => {
    let cancelled = false;
    if (!signedIn) return;
    void (async () => {
      const res = await apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path: "/v1/organizations/roles",
        bearerToken,
        withOrgHeader: false,
      });
      if (cancelled || !res.ok) return;
      const json = res.json;
      const raw = json && typeof json === "object" ? (json as Record<string, unknown>).roles : undefined;
      if (!Array.isArray(raw)) return;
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
    })();
    return () => {
      cancelled = true;
    };
  }, [useProxy, apiBaseUrl, bearerToken, signedIn]);

  const orgRoleNameById = useMemo(() => {
    const map: Record<string, string> = {};
    for (const role of orgRoles) {
      if (role.id && role.name) map[role.id] = role.name;
    }
    return map;
  }, [orgRoles]);

  const inviteRoleOptions = useMemo(
    () =>
      orgRoles
        .filter((r) => r.name.toLowerCase().includes(roleFilter.toLowerCase()))
        .map((r) => ({ id: r.id, label: r.name, hint: r.description || undefined })),
    [orgRoles, roleFilter],
  );

  const memberPickerOptions = useMemo(
    () =>
      members
        .filter((m) => m.accountId.toLowerCase().includes(updateMemberFilter.toLowerCase()))
        .map((m) => ({
          id: m.accountId,
          label: m.accountId,
          hint: m.status !== "active" ? m.status : undefined,
        })),
    [members, updateMemberFilter],
  );

  const updateRoleOptions = useMemo(
    () =>
      orgRoles
        .filter((r) => r.name.toLowerCase().includes(updateRoleFilter.toLowerCase()))
        .map((r) => ({ id: r.id, label: r.name, hint: r.description || undefined })),
    [orgRoles, updateRoleFilter],
  );

  async function inviteMember(e: React.FormEvent) {
    e.preventDefault();
    if (!canLoad) return;
    setInviteBusy(true);
    setInviteMsg(null);
    setInviteResult(null);
    const body: Record<string, string> = { email: inviteEmail.trim() };
    if (inviteRole.trim()) body.roleName = inviteRole.trim();
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: "/v1/organizations/members/invite",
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
    setInviteResult({
      inviteToken: typeof data.inviteToken === "string" ? data.inviteToken : "",
      inviteUrl: typeof data.inviteUrl === "string" ? data.inviteUrl : "",
    });
    setInviteMsg("Invite created.");
    setInviteEmail("");
    await refresh();
  }

  async function updateMember(accountId: string, isOwner?: boolean, newRoleId?: string) {
    setUpdateBusy((prev) => ({ ...prev, [accountId]: true }));
    setUpdateMsg(null);
    const body: Record<string, unknown> = {};
    if (isOwner !== undefined) body.isOrganizationOwner = isOwner;
    if (newRoleId !== undefined) body.roleId = newRoleId || null;
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "PATCH",
      path: `/v1/organizations/members/${encodeURIComponent(accountId)}`,
      bearerToken,
      organizationId: orgId,
      withOrgHeader: true,
      body,
    });
    setUpdateBusy((prev) => ({ ...prev, [accountId]: false }));
    if (!res.ok) {
      setUpdateMsg(`Update failed: ${apiErrorMessage(res)}`);
      return;
    }
    setUpdateMsg("Member updated.");
    await refresh();
  }

  async function removeMember(accountId: string) {
    if (!window.confirm("Remove this member?")) return;
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "DELETE",
      path: `/v1/organizations/members/${encodeURIComponent(accountId)}`,
      bearerToken,
      organizationId: orgId,
      withOrgHeader: true,
    });
    if (!res.ok && res.status !== 204) {
      setUpdateMsg(`Remove failed: ${apiErrorMessage(res)}`);
      return;
    }
    setUpdateMsg("Member removed.");
    await refresh();
  }

  const listGate = !signedIn ? (
    <SessionGate requirement="bearer" />
  ) : !orgId.trim() ? (
    <Callout tone="warning">Missing organization id in URL.</Callout>
  ) : null;

  return (
    <div className="wb-stack">
      <GuidedBreadcrumb
        items={[
          { label: "Organizations", to: "/app/organizations" },
          {
            label: crumbOrgName ?? "Organization",
            to: `/app/organizations/${encodeURIComponent(orgId)}`,
            title: crumbOrgName ?? undefined,
          },
          { label: "Members", current: true },
        ]}
      />

      <GuidedPageIntro
        title="Members"
        description={<span className="font-mono text-xs">{orgId}</span>}
      />

      {updateMsg ? <p className="text-sm text-ink-secondary">{updateMsg}</p> : null}

      <GuidedSection
        title="Organization members"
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
                <th>Avatar</th>
                <th>Account ID</th>
                <th>Status</th>
                <th>Owner</th>
                <th>Role</th>
                <th>Actions</th>
              </tr>
            </thead>
            <tbody>
              {members.map((member) => (
                <tr key={member.accountId}>
                  <td>
                    <div className="flex h-8 w-8 items-center justify-center overflow-hidden rounded-full border border-mint-200 bg-mint-50 text-[10px] text-ink-muted">
                      {member.avatarSignedUrl ? (
                        <img
                          src={member.avatarSignedUrl}
                          alt=""
                          className="h-full w-full object-cover"
                        />
                      ) : (
                        <span aria-hidden>—</span>
                      )}
                    </div>
                  </td>
                  <td className="max-w-[12rem] truncate font-mono text-xs text-ink-muted">
                    {member.accountId}
                  </td>
                  <td>
                    <StatusBadge status={member.status} />
                  </td>
                  <td className="text-ink-secondary">{member.isOrganizationOwner ? "Yes" : "—"}</td>
                  <td className="max-w-[8rem] truncate text-xs text-ink-muted">
                    {orgRoleNameById[member.roleId || ""] || member.roleId || "—"}
                  </td>
                  <td>
                    <div className="flex flex-wrap gap-2">
                      {!member.isOrganizationOwner ? (
                        <button
                          type="button"
                          disabled={updateBusy[member.accountId]}
                          onClick={() => void updateMember(member.accountId, true)}
                          className="text-xs font-medium text-primary hover:underline disabled:opacity-50"
                        >
                          Make owner
                        </button>
                      ) : (
                        <button
                          type="button"
                          disabled={updateBusy[member.accountId]}
                          onClick={() => void updateMember(member.accountId, false)}
                          className="text-xs font-medium text-ink-secondary hover:underline disabled:opacity-50"
                        >
                          Remove owner
                        </button>
                      )}
                      <button
                        type="button"
                        disabled={updateBusy[member.accountId]}
                        onClick={() => void removeMember(member.accountId)}
                        className="text-xs font-medium text-red-700 hover:underline disabled:opacity-50"
                      >
                        Remove
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </DataTable>
        ) : null}
      </GuidedSection>

      <details className="wb-details text-sm text-ink-secondary">
        <summary>Invite member</summary>
        <form className="mt-4 space-y-4" onSubmit={(e) => void inviteMember(e)}>
          <div className="grid max-w-xl gap-4 sm:grid-cols-2">
            <FormField label="Email" htmlFor="inv-email">
              <WbInput
                id="inv-email"
                type="email"
                value={inviteEmail}
                onChange={(e) => setInviteEmail(e.target.value)}
                placeholder="colleague@example.com"
                required
              />
            </FormField>
            <SearchSelectField
              label="Role"
              displayValue={roleFilter}
              placeholder={inviteRole || "member"}
              options={inviteRoleOptions}
              open={roleDropdownOpen}
              onOpenChange={setRoleDropdownOpen}
              onDisplayChange={setRoleFilter}
              onFocus={() => setRoleFilter("")}
              onSelect={(option) => {
                setInviteRole(option.label);
                setRoleFilter("");
              }}
            />
          </div>
          <WbButton type="submit" disabled={inviteBusy} variant="primary">
            {inviteBusy ? "Inviting…" : "Send invite"}
          </WbButton>
        </form>
        {inviteMsg ? <p className="mt-3 text-sm">{inviteMsg}</p> : null}
        {inviteResult ? (
          <div className="mt-3 space-y-1 font-mono text-xs text-ink-muted">
            <p>Token: {inviteResult.inviteToken}</p>
            <p>URL: {inviteResult.inviteUrl}</p>
          </div>
        ) : null}
      </details>

      <details className="wb-details text-sm text-ink-secondary">
        <summary>Update member role</summary>
        <form
          className="mt-4 flex max-w-2xl flex-col gap-4 sm:flex-row sm:flex-wrap sm:items-end"
          onSubmit={(e) => {
            e.preventDefault();
            if (updateAccountId.trim()) {
              void updateMember(updateAccountId, undefined, roleId || undefined);
            }
          }}
        >
          <SearchSelectField
            label="Account"
            displayValue={updateMemberFilter || updateAccountId}
            placeholder="Search members…"
            options={memberPickerOptions}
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
            label="Role"
            displayValue={
              updateRoleFilter || (roleId ? orgRoles.find((r) => r.id === roleId)?.name || roleId : "")
            }
            placeholder="Search roles…"
            options={updateRoleOptions}
            open={updateRoleDropdownOpen}
            onOpenChange={setUpdateRoleDropdownOpen}
            onDisplayChange={(value) => {
              setUpdateRoleFilter(value);
              setRoleId("");
            }}
            onFocus={() => setUpdateRoleFilter("")}
            onSelect={(option) => {
              setRoleId(option.id);
              setUpdateRoleFilter("");
            }}
            className="min-w-[12rem] flex-1"
          />
          <WbButton type="submit" disabled={!updateAccountId.trim()} variant="primary" className="shrink-0">
            Update
          </WbButton>
        </form>
      </details>
    </div>
  );
}
