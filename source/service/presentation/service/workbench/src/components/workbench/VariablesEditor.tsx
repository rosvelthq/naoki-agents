import { useMemo, useState } from "react";

import { FormField, WbInput, WbSelect } from "@/components/workbench/FormField";
import { WbButton } from "@/components/workbench/WbButton";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import {
  VALUE_TARGETS,
  buildVariableRows,
  type VariableEntry,
  type VariableFormState,
  type VariableRow,
  type VariableRepoOption,
  type ValueTarget,
} from "@/components/workbench/variables/types";

export type {
  VariableEntry,
  VariableFormState,
  VariableRepoOption,
} from "@/components/workbench/variables/types";

type TargetFilter = "all" | ValueTarget;

type Props = {
  rows: VariableEntry[];
  busy: boolean;
  error?: string | null;
  emptyLabel: string;
  repositories?: VariableRepoOption[];
  suggestions?: string[];
  onSave: (form: VariableFormState) => void | Promise<void>;
  onDeleteEntries: (entries: VariableEntry[]) => void | Promise<void>;
};

function emptyForm(repositoryId?: string): VariableFormState {
  return {
    repositoryId,
    name: "",
    value: "",
    valueTargets: ["development"],
    sensitive: false,
    // Add is purely additive — it manages (and may delete) nothing pre-existing.
    managedTargets: [],
  };
}

function valueSummary(row: VariableRow): string {
  if (row.sensitive) return "••••••••••";
  return row.value || "—";
}

function environmentsLabel(targets: ValueTarget[]): string {
  if (targets.length === VALUE_TARGETS.length) return "All Environments";
  return targets.map((t) => t[0]!.toUpperCase() + t.slice(1)).join(", ");
}

const TABS: { id: TargetFilter; label: string }[] = [
  { id: "all", label: "All Environments" },
  { id: "development", label: "Development" },
  { id: "preview", label: "Preview" },
  { id: "production", label: "Production" },
];

/** Vercel-like environment variables list + Add/Edit dialog. */
export function VariablesEditor({
  rows,
  busy,
  error,
  emptyLabel,
  repositories,
  suggestions = [],
  onSave,
  onDeleteEntries,
}: Props) {
  const showRepo = Array.isArray(repositories) && repositories.length > 0;
  const defaultRepo = repositories?.[0]?.repository_id;

  const [filter, setFilter] = useState<TargetFilter>("all");
  const [query, setQuery] = useState("");
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editingName, setEditingName] = useState<string | null>(null);
  const [form, setForm] = useState<VariableFormState>(() => emptyForm(defaultRepo));

  const displayRows = useMemo(() => {
    let list = buildVariableRows(rows, filter);
    const q = query.trim().toLowerCase();
    if (q) list = list.filter((r) => r.name.toLowerCase().includes(q));
    return list;
  }, [rows, filter, query]);

  function openAdd(name = "") {
    setEditingName(null);
    setForm({ ...emptyForm(form.repositoryId || defaultRepo), name });
    setDialogOpen(true);
  }

  function openEdit(row: VariableRow) {
    // A row is a single value cluster — its value is well defined (or masked
    // when sensitive), so it prefills cleanly and edits only its own targets.
    setEditingName(row.name);
    setForm({
      repositoryId: row.repository_id || defaultRepo,
      name: row.name,
      value: row.sensitive ? "" : row.value,
      valueTargets: row.targets.length > 0 ? row.targets : ["development"],
      sensitive: row.sensitive,
      // Only this cluster's targets may be removed on save; the same name's
      // other clusters/targets are left untouched.
      managedTargets: row.targets,
    });
    setDialogOpen(true);
  }

  function toggleTarget(t: string) {
    const cur = form.valueTargets;
    const next = cur.includes(t) ? cur.filter((x) => x !== t) : [...cur, t];
    setForm((f) => ({ ...f, valueTargets: next.length > 0 ? next : cur }));
  }

  async function handleSave() {
    try {
      await onSave(form);
      setDialogOpen(false);
      setEditingName(null);
      setForm(emptyForm(form.repositoryId || defaultRepo));
    } catch {
      // Parent surfaces error; keep dialog open so the edit is not discarded.
    }
  }

  async function handleDeleteRow(row: VariableRow) {
    if (row.entries.length === 0) return;
    try {
      await onDeleteEntries(row.entries);
    } catch {
      // Parent surfaces error.
    }
  }

  return (
    <div className="space-y-0">
      {error ? <p className="mb-3 text-sm text-destructive">{error}</p> : null}

      {/* Tabs — Vercel style underline */}
      <div className="flex items-end justify-between gap-3 border-b border-border">
        <nav className="-mb-px flex gap-0 overflow-x-auto">
          {TABS.map((tab) => (
            <button
              key={tab.id}
              type="button"
              disabled={busy}
              onClick={() => setFilter(tab.id)}
              className={
                filter === tab.id
                  ? "shrink-0 border-b-2 border-ink px-3 pb-2.5 pt-1 text-sm font-medium text-ink"
                  : "shrink-0 border-b-2 border-transparent px-3 pb-2.5 pt-1 text-sm text-ink-muted hover:text-ink"
              }
            >
              {tab.label}
            </button>
          ))}
        </nav>
        <WbButton
          type="button"
          variant="primary"
          size="sm"
          disabled={busy}
          className="mb-1.5 shrink-0"
          onClick={() => openAdd()}
        >
          Add Environment Variable
        </WbButton>
      </div>

      {/* Search row */}
      <div className="py-3">
        <WbInput
          placeholder="Search variables…"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          disabled={busy}
          className="h-9 max-w-sm rounded-md"
        />
      </div>

      {suggestions.length > 0 ? (
        <div className="mb-3 flex flex-wrap items-center gap-1.5">
          <span className="text-xs text-ink-muted">Suggested</span>
          {suggestions.slice(0, 8).map((key) => (
            <button
              key={key}
              type="button"
              disabled={busy}
              className="rounded-md border border-border px-2 py-0.5 font-mono text-[11px] text-ink-secondary hover:bg-muted/50"
              onClick={() => openAdd(key)}
            >
              {key}
            </button>
          ))}
        </div>
      ) : null}

      {displayRows.length === 0 ? (
        <div className="rounded-lg border border-border px-4 py-10 text-center text-sm text-ink-secondary">
          {emptyLabel}
        </div>
      ) : (
        <div className="overflow-x-auto rounded-lg border border-border">
          <table className="w-full table-fixed border-collapse text-sm">
            <colgroup>
              <col className="w-[38%]" />
              <col className="w-[42%]" />
              <col className="w-[20%]" />
            </colgroup>
            <tbody>
              {displayRows.map((row, i) => (
                <tr
                  key={row.key}
                  className={i === 0 ? undefined : "border-t border-border"}
                >
                  <td className="px-4 py-3 align-middle">
                    <div className="flex min-w-0 items-center gap-3">
                      <div className="flex size-8 shrink-0 items-center justify-center rounded-full border border-border bg-muted/30 text-[11px] text-ink-muted">
                        {"<>"}
                      </div>
                      <div className="min-w-0">
                        {showRepo ? (
                          <p className="truncate font-mono text-[10px] text-ink-muted">
                            {row.repository_label || row.repository_id}
                          </p>
                        ) : null}
                        <p className="truncate font-medium text-ink">{row.name}</p>
                        <p className="truncate text-xs text-ink-muted">
                          {environmentsLabel(row.targets)}
                        </p>
                      </div>
                    </div>
                  </td>
                  <td className="px-4 py-3 align-middle">
                    <code className="block truncate font-mono text-xs text-ink-secondary">
                      {valueSummary(row)}
                    </code>
                  </td>
                  <td className="px-4 py-3 align-middle">
                    <div className="flex items-center justify-end gap-1">
                      <WbButton type="button" size="sm" disabled={busy} onClick={() => openEdit(row)}>
                        Edit
                      </WbButton>
                      <WbButton
                        type="button"
                        size="sm"
                        disabled={busy}
                        onClick={() => void handleDeleteRow(row)}
                      >
                        Delete
                      </WbButton>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      <Dialog open={dialogOpen} onOpenChange={setDialogOpen}>
        <DialogContent className="sm:max-w-md" showCloseButton>
          <DialogHeader>
            <DialogTitle>
              {editingName ? "Edit Environment Variable" : "Add Environment Variable"}
            </DialogTitle>
            <DialogDescription>
              Select environments to write. Each selected environment stores its own value.
            </DialogDescription>
          </DialogHeader>

          <div className="space-y-3">
            {showRepo ? (
              <FormField label="Repository" htmlFor="var-repo">
                <WbSelect
                  id="var-repo"
                  value={form.repositoryId || ""}
                  disabled={busy || Boolean(editingName)}
                  onChange={(e) => setForm((f) => ({ ...f, repositoryId: e.target.value }))}
                >
                  {(repositories || []).map((r) => (
                    <option key={r.repository_id} value={r.repository_id}>
                      {r.label}
                    </option>
                  ))}
                </WbSelect>
              </FormField>
            ) : null}

            <FormField label="Key" htmlFor="var-name">
              <WbInput
                id="var-name"
                placeholder="DATABASE_URL"
                value={form.name}
                disabled={busy || Boolean(editingName)}
                onChange={(e) => setForm((f) => ({ ...f, name: e.target.value }))}
                className="font-mono"
              />
            </FormField>

            <FormField label="Value" htmlFor="var-value">
              <WbInput
                id="var-value"
                placeholder={editingName ? "leave blank to keep existing" : "value"}
                value={form.value}
                disabled={busy}
                onChange={(e) => setForm((f) => ({ ...f, value: e.target.value }))}
              />
            </FormField>

            <div>
              <p className="mb-2 text-xs font-medium text-ink-secondary">Environments</p>
              <div className="space-y-2 rounded-md border border-border p-3">
                {VALUE_TARGETS.map((t) => (
                  <label key={t} className="flex items-center gap-2 text-sm text-ink">
                    <input
                      type="checkbox"
                      className="size-3.5 accent-primary"
                      checked={form.valueTargets.includes(t)}
                      disabled={busy}
                      onChange={() => toggleTarget(t)}
                    />
                    <span className="capitalize">{t}</span>
                  </label>
                ))}
              </div>
            </div>

            <label className="flex items-center gap-2 text-sm text-ink-secondary">
              <input
                type="checkbox"
                className="size-3.5 accent-primary"
                checked={form.sensitive}
                disabled={busy}
                onChange={(e) => setForm((f) => ({ ...f, sensitive: e.target.checked }))}
              />
              Sensitive (one-way)
            </label>
          </div>

          <DialogFooter>
            <WbButton type="button" disabled={busy} onClick={() => setDialogOpen(false)}>
              Cancel
            </WbButton>
            <WbButton
              type="button"
              variant="primary"
              disabled={
                busy ||
                !form.name.trim() ||
                form.valueTargets.length === 0 ||
                (!form.value && !editingName) ||
                (showRepo && !form.repositoryId)
              }
              onClick={() => void handleSave()}
            >
              Save
            </WbButton>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
