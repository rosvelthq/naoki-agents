import { useCallback, useState } from "react";

import { AsyncFeedback } from "@/components/workbench/AsyncFeedback";
import { Callout } from "@/components/workbench/Callout";
import { DataTable } from "@/components/workbench/DataTable";
import { FormField, WbInput, WbTextarea } from "@/components/workbench/FormField";
import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { SessionGate } from "@/components/workbench/SessionGate";
import { WbButton } from "@/components/workbench/WbButton";
import { apiErrorMessage, apiFetch, parseRawHeaders } from "@/lib/api";
import { useAsyncList } from "@/lib/useAsyncList";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";
import {
  mcpStatusLabel,
  parseMcpInspect,
  parseMcpJsonImport,
  parseMcpOAuthStart,
  parseMcpServers,
  savePendingMcpOAuth,
  type McpInspectResult,
  type McpServerRow,
  type McpServerStatus,
} from "@/lib/mcpServers";

const BASE_PATH = "/v1/mcp-servers";

function headersToText(headers: Record<string, string>): string {
  return Object.entries(headers)
    .map(([k, v]) => `${k}: ${v}`)
    .join("\n");
}

function textToHeaders(raw: string): Record<string, string> {
  const out: Record<string, string> = {};
  for (const { name, value } of parseRawHeaders(raw)) {
    out[name] = value;
  }
  return out;
}

function statusTone(status: McpServerStatus): string {
  switch (status) {
    case "connected":
      return "text-emerald-700";
    case "needs_authorization":
      return "text-amber-700";
    case "needs_attention":
      return "text-red-700";
    default:
      return "text-ink-muted";
  }
}

function scopeLabel(s: McpServerRow): string {
  const parts: string[] = [];
  if (s.isOrgScoped) parts.push("chat");
  if (s.isAllProjects) parts.push("all projects");
  if (s.projectIds.length > 0) parts.push(`${s.projectIds.length} linked`);
  return parts.length > 0 ? parts.join(" · ") : "unscoped";
}

export function AppMcpServersPage() {
  const { useProxy, apiBaseUrl, bearerToken, organizationId, signedIn, orgReady } =
    useWorkbenchSession();

  const env = { useProxy, apiBaseUrl, bearerToken, organizationId };
  const canLoad = signedIn && orgReady;

  // Create / edit form.
  const [name, setName] = useState("");
  const [editing, setEditing] = useState(false);
  const [url, setUrl] = useState("");
  const [description, setDescription] = useState("");
  const [isOrgScoped, setIsOrgScoped] = useState(false);
  const [isAllProjects, setIsAllProjects] = useState(false);
  const [headersText, setHeadersText] = useState("");
  const [saveBusy, setSaveBusy] = useState(false);
  const [saveMsg, setSaveMsg] = useState<string | null>(null);

  // mcp.json import.
  const [importText, setImportText] = useState("");
  const [importBusy, setImportBusy] = useState(false);
  const [importMsg, setImportMsg] = useState<string | null>(null);

  // Per-row inspect (Test) results, keyed by server name.
  const [inspecting, setInspecting] = useState<string | null>(null);
  const [inspectResults, setInspectResults] = useState<Record<string, McpInspectResult>>({});
  const [connecting, setConnecting] = useState<string | null>(null);
  const [rowError, setRowError] = useState<string | null>(null);

  const loadServers = useCallback(async (): Promise<McpServerRow[]> => {
    const res = await apiFetch({ ...env, method: "GET", path: BASE_PATH, withOrgHeader: true });
    if (!res.ok) {
      throw new Error(apiErrorMessage(res));
    }
    return parseMcpServers(res.json);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [useProxy, apiBaseUrl, bearerToken, organizationId]);

  const { items: servers, status, error, refresh, loading } = useAsyncList({
    enabled: canLoad,
    load: loadServers,
  });

  function resetForm() {
    setName("");
    setEditing(false);
    setUrl("");
    setDescription("");
    setIsOrgScoped(false);
    setIsAllProjects(false);
    setHeadersText("");
  }

  function startEdit(s: McpServerRow) {
    setName(s.name);
    setEditing(true);
    setUrl(s.url);
    setDescription(s.description);
    setIsOrgScoped(s.isOrgScoped);
    setIsAllProjects(s.isAllProjects);
    setHeadersText(headersToText(s.headers));
    setSaveMsg(null);
  }

  async function upsertServer(e: React.FormEvent) {
    e.preventDefault();
    if (!canLoad) {
      setSaveMsg("Sign in and pick an organization first.");
      return;
    }
    const trimmedName = name.trim();
    if (!trimmedName) {
      setSaveMsg("Name is required.");
      return;
    }
    setSaveBusy(true);
    setSaveMsg(null);
    const body: Record<string, unknown> = {
      url: url.trim(),
      description: description.trim(),
      enabled: true,
      is_org_scoped: isOrgScoped,
      is_all_projects: isAllProjects,
    };
    const headers = textToHeaders(headersText);
    if (Object.keys(headers).length > 0) {
      body.headers = headers;
    }
    const res = await apiFetch({
      ...env,
      method: "PUT",
      path: `${BASE_PATH}/${encodeURIComponent(trimmedName)}`,
      withOrgHeader: true,
      body,
    });
    setSaveBusy(false);
    if (!res.ok) {
      setSaveMsg(apiErrorMessage(res));
      return;
    }
    setSaveMsg(`${editing ? "Updated" : "Created"} server "${trimmedName}".`);
    resetForm();
    await refresh();
  }

  async function deleteServer(s: McpServerRow) {
    if (!window.confirm(`Delete MCP server "${s.name}"? This cannot be undone.`)) {
      return;
    }
    setRowError(null);
    const res = await apiFetch({
      ...env,
      method: "DELETE",
      path: `${BASE_PATH}/${encodeURIComponent(s.name)}`,
      withOrgHeader: true,
    });
    if (!res.ok) {
      setRowError(apiErrorMessage(res));
      return;
    }
    setInspectResults((prev) => {
      const next = { ...prev };
      delete next[s.name];
      return next;
    });
    await refresh();
  }

  async function testServer(s: McpServerRow) {
    setInspecting(s.name);
    setRowError(null);
    const res = await apiFetch({
      ...env,
      method: "POST",
      path: `${BASE_PATH}/${encodeURIComponent(s.name)}/inspect`,
      withOrgHeader: true,
    });
    setInspecting(null);
    if (!res.ok) {
      setRowError(apiErrorMessage(res));
      return;
    }
    setInspectResults((prev) => ({ ...prev, [s.name]: parseMcpInspect(res.json) }));
  }

  // Kicks off OAuth: ask the API for the authorization-server redirect, show
  // the AS domain for explicit consent, stash the server/org so the public
  // callback can finish the exchange, then redirect.
  async function connectServer(s: McpServerRow) {
    setConnecting(s.name);
    setRowError(null);
    const res = await apiFetch({
      ...env,
      method: "POST",
      path: `${BASE_PATH}/${encodeURIComponent(s.name)}/oauth/start`,
      withOrgHeader: true,
    });
    setConnecting(null);
    if (!res.ok) {
      setRowError(apiErrorMessage(res));
      return;
    }
    const start = parseMcpOAuthStart(res.json);
    if (!start) {
      setRowError("Authorization server did not return a redirect URL.");
      return;
    }
    const host = start.authorizationServer || "the authorization server";
    if (!window.confirm(`You'll be redirected to ${host} to authorize "${s.name}". Continue?`)) {
      return;
    }
    savePendingMcpOAuth({
      name: s.name,
      organizationId,
      authorizationServer: start.authorizationServer,
    });
    window.location.href = start.redirectUrl;
  }

  async function importMcpJson(e: React.FormEvent) {
    e.preventDefault();
    if (!canLoad) {
      setImportMsg("Sign in and pick an organization first.");
      return;
    }
    let parsed;
    try {
      parsed = parseMcpJsonImport(importText);
    } catch (err) {
      setImportMsg(err instanceof Error ? err.message : String(err));
      return;
    }
    if (parsed.entries.length === 0) {
      setImportMsg(
        parsed.rejected.length > 0
          ? `Nothing to import. Rejected: ${parsed.rejected.map((r) => `${r.name} (${r.reason})`).join(", ")}`
          : "No servers found in that JSON.",
      );
      return;
    }
    setImportBusy(true);
    setImportMsg(null);
    let ok = 0;
    const failed: string[] = [];
    for (const entry of parsed.entries) {
      const body: Record<string, unknown> = {
        url: entry.url,
        description: entry.description,
        enabled: true,
        // Imported servers default to chat-usable; adjust per server after.
        is_org_scoped: true,
        is_all_projects: false,
      };
      if (Object.keys(entry.headers).length > 0) {
        body.headers = entry.headers;
      }
      const res = await apiFetch({
        ...env,
        method: "PUT",
        path: `${BASE_PATH}/${encodeURIComponent(entry.name)}`,
        withOrgHeader: true,
        body,
      });
      if (res.ok) {
        ok += 1;
      } else {
        failed.push(`${entry.name} (${apiErrorMessage(res)})`);
      }
    }
    setImportBusy(false);
    const parts = [`Imported ${ok} server${ok === 1 ? "" : "s"}.`];
    if (parsed.rejected.length > 0) {
      parts.push(`Skipped: ${parsed.rejected.map((r) => `${r.name} — ${r.reason}`).join("; ")}.`);
    }
    if (failed.length > 0) {
      parts.push(`Failed: ${failed.join("; ")}.`);
    }
    setImportMsg(parts.join(" "));
    if (ok > 0) {
      setImportText("");
      await refresh();
    }
  }

  return (
    <div className="wb-stack">
      <GuidedPageIntro
        title="MCP servers"
        description="Organization catalog of external Model Context Protocol servers (remote HTTP). Mark a server chat-usable (is_org_scoped) to expose it to the assistant chat, or all-projects to expose it to every ticket loop; otherwise link it to specific projects."
      />

      <GuidedSection title={editing ? `Edit "${name}"` : "New server"} divided>
        <form className="grid max-w-3xl gap-4" onSubmit={(e) => void upsertServer(e)}>
          <div className="grid gap-4 sm:grid-cols-2">
            <FormField label="Name" htmlFor="mcp-name" hint="Org-unique slug. Immutable when editing.">
              <WbInput
                id="mcp-name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                disabled={editing}
                required
              />
            </FormField>
            <FormField label="URL" htmlFor="mcp-url" hint="Remote streamable-HTTP endpoint (https).">
              <WbInput
                id="mcp-url"
                value={url}
                onChange={(e) => setUrl(e.target.value)}
                placeholder="https://mcp.example.com"
                required
              />
            </FormField>
          </div>
          <FormField label="Description" htmlFor="mcp-description">
            <WbInput
              id="mcp-description"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </FormField>
          <div className="flex flex-col gap-2">
            <label className="flex items-center gap-2 text-sm text-ink-secondary">
              <input
                type="checkbox"
                checked={isOrgScoped}
                onChange={(e) => setIsOrgScoped(e.target.checked)}
              />
              Usable in the assistant chat (is_org_scoped)
            </label>
            <label className="flex items-center gap-2 text-sm text-ink-secondary">
              <input
                type="checkbox"
                checked={isAllProjects}
                onChange={(e) => setIsAllProjects(e.target.checked)}
              />
              Usable in every project (is_all_projects)
            </label>
          </div>
          <FormField
            label="Headers"
            htmlFor="mcp-headers"
            hint="One per line as `Name: value`. Values are encrypted at rest (pgcrypto). Don't set Authorization here if the server supports OAuth — use Connect instead."
          >
            <WbTextarea
              id="mcp-headers"
              value={headersText}
              onChange={(e) => setHeadersText(e.target.value)}
              rows={3}
              placeholder={"Authorization: Bearer …\nX-Api-Key: …"}
            />
          </FormField>
          <div className="flex items-center gap-3">
            <WbButton type="submit" disabled={saveBusy} variant="primary" className="w-fit">
              {saveBusy ? "Saving…" : editing ? "Update server" : "Create server"}
            </WbButton>
            {editing ? (
              <WbButton type="button" variant="ghost" className="w-fit" onClick={resetForm}>
                Cancel
              </WbButton>
            ) : null}
          </div>
        </form>
        {saveMsg ? (
          <p className="text-sm text-ink-secondary" role="status">
            {saveMsg}
          </p>
        ) : null}
      </GuidedSection>

      <GuidedSection title="Import mcp.json" divided>
        <p className="mb-3 text-sm text-ink-muted">
          Paste a standard <code className="text-xs">mcpServers</code> block. Remote HTTP entries are
          imported as chat-usable (is_org_scoped); stdio entries are skipped.
        </p>
        <form className="grid max-w-3xl gap-3" onSubmit={(e) => void importMcpJson(e)}>
          <WbTextarea
            aria-label="mcp.json"
            value={importText}
            onChange={(e) => setImportText(e.target.value)}
            rows={6}
            placeholder={'{\n  "mcpServers": {\n    "example": { "url": "https://mcp.example.com" }\n  }\n}'}
          />
          <WbButton type="submit" disabled={importBusy} className="w-fit">
            {importBusy ? "Importing…" : "Import"}
          </WbButton>
        </form>
        {importMsg ? (
          <p className="mt-2 text-sm text-ink-secondary" role="status">
            {importMsg}
          </p>
        ) : null}
      </GuidedSection>

      <GuidedSection
        title="Servers"
        actions={
          <RefreshButton loading={loading} disabled={!canLoad} onClick={() => void refresh()} />
        }
      >
        <AsyncFeedback
          canLoad={canLoad}
          gate={<SessionGate requirement="org" />}
          status={status}
          error={error}
          empty={servers.length === 0 ? <p className="text-sm text-ink-secondary">No MCP servers yet.</p> : undefined}
        />

        {rowError ? (
          <Callout tone="warning" className="mb-3">
            {rowError}
          </Callout>
        ) : null}

        {servers.length > 0 ? (
          <DataTable>
            <thead>
              <tr>
                <th>Name</th>
                <th>Scope</th>
                <th>Status</th>
                <th className="text-right">Actions</th>
              </tr>
            </thead>
            <tbody>
              {servers.map((s) => {
                const result = inspectResults[s.name];
                return (
                  <tr key={s.name}>
                    <td className="font-medium text-ink">
                      {s.name}
                      {!s.enabled ? (
                        <span className="ml-2 text-xs text-ink-muted">(disabled)</span>
                      ) : null}
                      <div className="font-mono text-[11px] text-ink-subtle">{s.url}</div>
                      {result ? (
                        <div className="mt-1 text-xs font-normal text-ink-muted">
                          {result.reachable ? (
                            result.tools.length > 0 ? (
                              <span>
                                {result.tools.length} tool{result.tools.length === 1 ? "" : "s"}:{" "}
                                {result.tools.map((t) => t.name).join(", ")}
                              </span>
                            ) : (
                              <span>Reachable — no tools reported.</span>
                            )
                          ) : (
                            <span className="text-red-700">Unreachable: {result.error || "no details"}</span>
                          )}
                        </div>
                      ) : null}
                    </td>
                    <td className="text-ink-muted">{scopeLabel(s)}</td>
                    <td className={statusTone(s.status)}>{mcpStatusLabel(s.status)}</td>
                    <td className="text-right">
                      <div className="flex justify-end gap-2">
                        <WbButton
                          type="button"
                          variant="ghost"
                          className="h-7 px-2 text-xs"
                          disabled={inspecting === s.name}
                          onClick={() => void testServer(s)}
                        >
                          {inspecting === s.name ? "Testing…" : "Test"}
                        </WbButton>
                        {s.status !== "connected" ? (
                          <WbButton
                            type="button"
                            variant="primary"
                            className="h-7 px-2 text-xs"
                            disabled={connecting === s.name}
                            onClick={() => void connectServer(s)}
                          >
                            {connecting === s.name ? "Connecting…" : "Connect"}
                          </WbButton>
                        ) : null}
                        <WbButton
                          type="button"
                          variant="ghost"
                          className="h-7 px-2 text-xs"
                          onClick={() => startEdit(s)}
                        >
                          Edit
                        </WbButton>
                        <WbButton
                          type="button"
                          variant="destructive"
                          className="h-7 px-2 text-xs"
                          onClick={() => void deleteServer(s)}
                        >
                          Delete
                        </WbButton>
                      </div>
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </DataTable>
        ) : null}
      </GuidedSection>
    </div>
  );
}
