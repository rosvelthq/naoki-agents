import { useCallback, useEffect, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";

import { FormField, WbInput, WbTextarea } from "@/components/workbench/FormField";
import { GuidedBreadcrumb } from "@/components/workbench/GuidedBreadcrumb";
import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { KeyValueGrid } from "@/components/workbench/KeyValueGrid";
import { WbButton } from "@/components/workbench/WbButton";
import type { SkillRow } from "@/app/types";
import { parseSkill } from "@/lib/catalogParsers";
import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";

export function AppSkillDetailPage() {
  const { skillId = "" } = useParams();
  const navigate = useNavigate();
  const { useProxy, apiBaseUrl, bearerToken, organizationId } = useWorkbenchSession();

  const [skill, setSkill] = useState<SkillRow | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loading, setLoading] = useState(true);

  const [editName, setEditName] = useState("");
  const [editDescription, setEditDescription] = useState("");
  const [editContent, setEditContent] = useState("");
  const [editBusy, setEditBusy] = useState(false);
  const [editMsg, setEditMsg] = useState<string | null>(null);

  const [deleteBusy, setDeleteBusy] = useState(false);
  const [deleteMsg, setDeleteMsg] = useState<string | null>(null);

  const loadSkill = useCallback(async () => {
    setLoading(true);
    setError(null);
    if (!bearerToken.trim() || !skillId.trim()) {
      setError("Missing session or skill id.");
      setLoading(false);
      return;
    }
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: `/v1/skills/${encodeURIComponent(skillId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (!res.ok) {
      setError(apiErrorMessage(res));
      setSkill(null);
      setLoading(false);
      return;
    }
    const parsed = parseSkill(res.json);
    if (!parsed) {
      setError("Unexpected response.");
      setLoading(false);
      return;
    }
    setSkill(parsed);
    setEditName(parsed.name);
    setEditDescription(parsed.description);
    setEditContent(parsed.content);
    setLoading(false);
  }, [skillId, useProxy, apiBaseUrl, bearerToken, organizationId]);

  useEffect(() => {
    void loadSkill();
  }, [loadSkill]);

  async function updateSkill(e: React.FormEvent) {
    e.preventDefault();
    setEditBusy(true);
    setEditMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "PATCH",
      path: `/v1/skills/${encodeURIComponent(skillId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body: {
        name: editName.trim(),
        description: editDescription.trim(),
        content: editContent.trim(),
      },
    });
    setEditBusy(false);
    if (!res.ok) {
      setEditMsg(apiErrorMessage(res));
      return;
    }
    setEditMsg("Updated.");
    await loadSkill();
  }

  async function deleteSkill() {
    if (!window.confirm("Delete this skill?")) return;
    setDeleteBusy(true);
    setDeleteMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "DELETE",
      path: `/v1/skills/${encodeURIComponent(skillId)}`,
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    setDeleteBusy(false);
    if (!res.ok) {
      setDeleteMsg(apiErrorMessage(res));
      return;
    }
    navigate("/app/skills");
  }

  if (loading) return <p className="text-sm text-ink-secondary">Loading skill…</p>;
  if (error) return <p className="text-sm text-red-700">{error}</p>;
  if (!skill) return null;

  return (
    <div className="wb-stack">
      <GuidedBreadcrumb
        items={[
          { label: "Skills", to: "/app/skills" },
          { label: skill.name, current: true },
        ]}
      />

      <GuidedPageIntro title={skill.name} description={<code className="text-xs">{skill.id}</code>} />

      <GuidedSection title="Details" divided>
        <KeyValueGrid
          rows={[
            { label: "Created", value: skill.createdAt || "—" },
            { label: "Updated", value: skill.updatedAt || "—" },
          ]}
        />
      </GuidedSection>

      <GuidedSection title="Edit" divided>
        <form className="grid max-w-2xl gap-4" onSubmit={(e) => void updateSkill(e)}>
          <FormField label="Name" htmlFor="skill-edit-name">
            <WbInput
              id="skill-edit-name"
              value={editName}
              onChange={(e) => setEditName(e.target.value)}
              required
            />
          </FormField>
          <FormField label="Description" htmlFor="skill-edit-description">
            <WbInput
              id="skill-edit-description"
              value={editDescription}
              onChange={(e) => setEditDescription(e.target.value)}
            />
          </FormField>
          <FormField label="Content" htmlFor="skill-edit-content">
            <WbTextarea
              id="skill-edit-content"
              value={editContent}
              onChange={(e) => setEditContent(e.target.value)}
              rows={8}
              required
            />
          </FormField>
          <WbButton type="submit" disabled={editBusy} variant="primary" className="w-fit">
            {editBusy ? "Saving…" : "Save"}
          </WbButton>
        </form>
        {editMsg ? <p className="text-sm text-ink-secondary">{editMsg}</p> : null}
      </GuidedSection>

      <details className="wb-details text-sm text-ink-secondary">
        <summary className="text-red-800">Delete skill</summary>
        <WbButton
          type="button"
          disabled={deleteBusy}
          onClick={() => void deleteSkill()}
          variant="destructive"
          className="mt-4"
        >
          {deleteBusy ? "Deleting…" : "Delete skill"}
        </WbButton>
        {deleteMsg ? <p className="mt-2">{deleteMsg}</p> : null}
      </details>
    </div>
  );
}
