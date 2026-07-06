import { useCallback, useEffect, useMemo, useState } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";

import { FormField, WbInput, WbSelect } from "@/components/workbench/FormField";
import { GuidedBreadcrumb } from "@/components/workbench/GuidedBreadcrumb";
import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { ImageManager } from "@/components/workbench/ImageManager";
import { KeyValueGrid } from "@/components/workbench/KeyValueGrid";
import { WbButton } from "@/components/workbench/WbButton";
import { AGENT_STATUSES, type AgentDetail, type SkillRow } from "@/app/types";
import { parseAgentDetail, parseSkills } from "@/lib/catalogParsers";
import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";

export function AppAgentDetailPage() {
  const { agentId = "" } = useParams();
  const navigate = useNavigate();
  const { useProxy, apiBaseUrl, bearerToken, organizationId } = useWorkbenchSession();

  const [agent, setAgent] = useState<AgentDetail | null>(null);
  const [skills, setSkills] = useState<SkillRow[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  const [editName, setEditName] = useState("");
  const [editDescription, setEditDescription] = useState("");
  const [editStatus, setEditStatus] = useState("ACTIVE");
  const [editBusy, setEditBusy] = useState(false);
  const [editMsg, setEditMsg] = useState<string | null>(null);

  const [deleteBusy, setDeleteBusy] = useState(false);
  const [deleteMsg, setDeleteMsg] = useState<string | null>(null);

  const [linkSkillId, setLinkSkillId] = useState("");
  const [linkBusy, setLinkBusy] = useState(false);
  const [linkMsg, setLinkMsg] = useState<string | null>(null);

  const loadAgent = useCallback(async () => {
    setLoading(true);
    setError(null);
    if (!bearerToken.trim() || !agentId.trim()) {
      setError("Missing session or agent id.");
      setLoading(false);
      return;
    }
    const [agentRes, skillsRes] = await Promise.all([
      apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path: `/v1/agents/${encodeURIComponent(agentId)}`,
        bearerToken,
        organizationId,
        withOrgHeader: true,
      }),
      apiFetch({
        useProxy,
        apiBaseUrl,
        method: "GET",
        path: "/v1/skills",
        bearerToken,
        organizationId,
        withOrgHeader: true,
      }),
    ]);
    if (!agentRes.ok) {
      setError(apiErrorMessage(agentRes));
      setAgent(null);
      setLoading(false);
      return;
    }
    const parsed = parseAgentDetail(agentRes.json);
    if (!parsed) {
      setError("Unexpected response.");
      setLoading(false);
      return;
    }
    setAgent(parsed);
    setEditName(parsed.name);
    setEditDescription(parsed.description);
    setEditStatus(parsed.status);
    if (skillsRes.ok) {
      setSkills(parseSkills(skillsRes.json));
    }
    setLoading(false);
  }, [agentId, useProxy, apiBaseUrl, bearerToken, organizationId]);

  useEffect(() => {
    void loadAgent();
  }, [loadAgent]);

  const linkedSkills = useMemo(() => {
    if (!agent) return [];
    const ids = new Set(agent.skillIds);
    return skills.filter((s) => ids.has(s.id));
  }, [agent, skills]);

  const unlinkableSkills = useMemo(() => {
    if (!agent) return skills;
    const ids = new Set(agent.skillIds);
    return skills.filter((s) => !ids.has(s.id));
  }, [agent, skills]);

  async function updateAgent(e: React.FormEvent) {
    e.preventDefault();
    setEditBusy(true);
    setEditMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "PATCH",
      path: `/v1/agents/${encodeURIComponent(agentId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body: {
        name: editName.trim(),
        description: editDescription.trim(),
        status: editStatus,
      },
    });
    setEditBusy(false);
    if (!res.ok) {
      setEditMsg(apiErrorMessage(res));
      return;
    }
    setEditMsg("Updated.");
    await loadAgent();
  }

  async function deleteAgent() {
    if (!window.confirm("Delete this agent?")) return;
    setDeleteBusy(true);
    setDeleteMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "DELETE",
      path: `/v1/agents/${encodeURIComponent(agentId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    setDeleteBusy(false);
    if (!res.ok) {
      setDeleteMsg(apiErrorMessage(res));
      return;
    }
    navigate("/app/agents");
  }

  async function linkSkill() {
    if (!linkSkillId) return;
    setLinkBusy(true);
    setLinkMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: `/v1/agents/${encodeURIComponent(agentId)}/skills/${encodeURIComponent(linkSkillId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    setLinkBusy(false);
    if (!res.ok) {
      setLinkMsg(apiErrorMessage(res));
      return;
    }
    setLinkSkillId("");
    setLinkMsg("Skill linked.");
    await loadAgent();
  }

  async function unlinkSkill(skillId: string) {
    setLinkBusy(true);
    setLinkMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "DELETE",
      path: `/v1/agents/${encodeURIComponent(agentId)}/skills/${encodeURIComponent(skillId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    setLinkBusy(false);
    if (!res.ok) {
      setLinkMsg(apiErrorMessage(res));
      return;
    }
    setLinkMsg("Skill unlinked.");
    await loadAgent();
  }

  if (loading) return <p className="text-sm text-ink-secondary">Loading agent…</p>;
  if (error) return <p className="text-sm text-red-700">{error}</p>;
  if (!agent) return null;

  return (
    <div className="wb-stack">
      <GuidedBreadcrumb
        items={[
          { label: "Agents", to: "/app/agents" },
          { label: agent.name, current: true },
        ]}
      />

      <GuidedPageIntro title={agent.name} description={<code className="text-xs">{agent.id}</code>} />

      <GuidedSection title="Details" divided>
        <KeyValueGrid
          rows={[
            { label: "Status", value: agent.status },
            { label: "Created", value: agent.createdAt || "—" },
            { label: "Updated", value: agent.updatedAt || "—" },
          ]}
        />
      </GuidedSection>

      <ImageManager
        title="Avatar"
        description="Agent avatar, served as a short-lived signed URL (D-27)."
        basePath={`/v1/agents/${encodeURIComponent(agentId)}/avatar`}
        withOrgHeader
        organizationId={organizationId}
      />

      <GuidedSection title="Edit" divided>
        <form className="grid max-w-2xl gap-4" onSubmit={(e) => void updateAgent(e)}>
          <div className="grid gap-4 sm:grid-cols-2">
            <FormField label="Name" htmlFor="agent-edit-name">
              <WbInput
                id="agent-edit-name"
                value={editName}
                onChange={(e) => setEditName(e.target.value)}
                required
              />
            </FormField>
            <FormField label="Status" htmlFor="agent-edit-status">
              <WbSelect
                id="agent-edit-status"
                value={editStatus}
                onChange={(e) => setEditStatus(e.target.value)}
              >
                {AGENT_STATUSES.map((s) => (
                  <option key={s} value={s}>
                    {s}
                  </option>
                ))}
              </WbSelect>
            </FormField>
          </div>
          <FormField label="Description" htmlFor="agent-edit-description">
            <WbInput
              id="agent-edit-description"
              value={editDescription}
              onChange={(e) => setEditDescription(e.target.value)}
            />
          </FormField>
          <WbButton type="submit" disabled={editBusy} variant="primary" className="w-fit">
            {editBusy ? "Saving…" : "Save"}
          </WbButton>
        </form>
        {editMsg ? <p className="text-sm text-ink-secondary">{editMsg}</p> : null}
      </GuidedSection>

      <GuidedSection title="Linked skills" divided>
        {linkedSkills.length === 0 ? (
          <p className="text-sm text-ink-secondary">No skills linked.</p>
        ) : (
          <ul className="divide-y divide-mint-200 text-sm">
            {linkedSkills.map((s) => (
              <li key={s.id} className="flex items-center justify-between gap-3 py-2 first:pt-0">
                <Link to={`/app/skills/${encodeURIComponent(s.id)}`} className="font-medium text-primary hover:underline">
                  {s.name}
                </Link>
                <WbButton
                  type="button"
                  size="sm"
                  variant="default"
                  disabled={linkBusy}
                  onClick={() => void unlinkSkill(s.id)}
                >
                  Unlink
                </WbButton>
              </li>
            ))}
          </ul>
        )}

        <div className="mt-4 flex max-w-md flex-col gap-3 sm:flex-row sm:items-end">
          <FormField label="Link skill" htmlFor="agent-link-skill" className="min-w-0 flex-1">
            <WbSelect
              id="agent-link-skill"
              value={linkSkillId}
              onChange={(e) => setLinkSkillId(e.target.value)}
            >
              <option value="">Select skill…</option>
              {unlinkableSkills.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </WbSelect>
          </FormField>
          <WbButton
            type="button"
            disabled={linkBusy || !linkSkillId}
            variant="primary"
            className="shrink-0"
            onClick={() => void linkSkill()}
          >
            {linkBusy ? "…" : "Link"}
          </WbButton>
        </div>
        {linkMsg ? <p className="text-sm text-ink-secondary">{linkMsg}</p> : null}
      </GuidedSection>

      <details className="wb-details text-sm text-ink-secondary">
        <summary className="text-red-800">Delete agent</summary>
        <WbButton
          type="button"
          disabled={deleteBusy}
          onClick={() => void deleteAgent()}
          variant="destructive"
          className="mt-4"
        >
          {deleteBusy ? "Deleting…" : "Delete agent"}
        </WbButton>
        {deleteMsg ? <p className="mt-2">{deleteMsg}</p> : null}
      </details>
    </div>
  );
}
