import { useCallback, useState } from "react";
import { Link } from "react-router-dom";

import { AsyncFeedback } from "@/components/workbench/AsyncFeedback";
import { DataTable } from "@/components/workbench/DataTable";
import { FormField, WbInput, WbTextarea } from "@/components/workbench/FormField";
import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { SessionGate } from "@/components/workbench/SessionGate";
import { WbButton } from "@/components/workbench/WbButton";
import { parseSkills } from "@/lib/catalogParsers";
import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useAsyncList } from "@/lib/useAsyncList";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";

export function AppSkillsPage() {
  const { useProxy, apiBaseUrl, bearerToken, organizationId, signedIn, orgReady } =
    useWorkbenchSession();

  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [content, setContent] = useState("");
  const [createBusy, setCreateBusy] = useState(false);
  const [createMsg, setCreateMsg] = useState<string | null>(null);

  const canLoad = signedIn && orgReady;

  const loadSkills = useCallback(async () => {
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: "/v1/skills",
      bearerToken,
      organizationId,
      withOrgHeader: true,
    });
    if (!res.ok) {
      throw new Error(apiErrorMessage(res));
    }
    return parseSkills(res.json);
  }, [useProxy, apiBaseUrl, bearerToken, organizationId]);

  const { items: skills, status, error, refresh, loading } = useAsyncList({
    enabled: canLoad,
    load: loadSkills,
  });

  async function createSkill(e: React.FormEvent) {
    e.preventDefault();
    if (!canLoad) {
      setCreateMsg("Sign in and pick an organization.");
      return;
    }
    setCreateBusy(true);
    setCreateMsg(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: "/v1/skills",
      bearerToken,
      organizationId,
      withOrgHeader: true,
      body: {
        name: name.trim(),
        description: description.trim(),
        content: content.trim(),
      },
    });
    setCreateBusy(false);
    if (!res.ok) {
      setCreateMsg(apiErrorMessage(res));
      return;
    }
    setCreateMsg(`Created skill "${name.trim()}".`);
    setName("");
    setDescription("");
    setContent("");
    await refresh();
  }

  return (
    <div className="wb-stack">
      <GuidedPageIntro
        title="Skills"
        description="Reusable skill definitions linked to organization agents."
      />

      <GuidedSection title="New skill" divided>
        <form className="grid max-w-2xl gap-4" onSubmit={(e) => void createSkill(e)}>
          <FormField label="Name" htmlFor="skill-name">
            <WbInput
              id="skill-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              required
            />
          </FormField>
          <FormField label="Description" htmlFor="skill-description">
            <WbInput
              id="skill-description"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </FormField>
          <FormField label="Content" htmlFor="skill-content">
            <WbTextarea
              id="skill-content"
              value={content}
              onChange={(e) => setContent(e.target.value)}
              rows={5}
              required
            />
          </FormField>
          <WbButton type="submit" disabled={createBusy} variant="primary" className="w-fit">
            {createBusy ? "Creating…" : "Create skill"}
          </WbButton>
        </form>
        {createMsg ? (
          <p className="text-sm text-ink-secondary" role="status">
            {createMsg}
          </p>
        ) : null}
      </GuidedSection>

      <GuidedSection
        title="Skills"
        actions={
          <RefreshButton loading={loading} disabled={!canLoad} onClick={() => void refresh()} />
        }
      >
        <AsyncFeedback
          canLoad={canLoad}
          gate={<SessionGate requirement="org" />}
          status={status}
          error={error}
          empty={
            skills.length === 0 ? (
              <p className="text-sm text-ink-secondary">No skills yet.</p>
            ) : undefined
          }
        />

        {skills.length > 0 ? (
          <DataTable>
            <thead>
              <tr>
                <th>Name</th>
                <th>Description</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {skills.map((s) => (
                <tr key={s.id}>
                  <td className="font-medium text-ink">{s.name}</td>
                  <td className="max-w-md truncate text-ink-secondary">{s.description || "—"}</td>
                  <td className="text-right">
                    <Link
                      to={`/app/skills/${encodeURIComponent(s.id)}`}
                      className="font-medium text-primary hover:underline"
                    >
                      Open
                    </Link>
                  </td>
                </tr>
              ))}
            </tbody>
          </DataTable>
        ) : null}
      </GuidedSection>
    </div>
  );
}
