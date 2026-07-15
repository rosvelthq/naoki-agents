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
  groupVariableEntries,
  type VariableEntry,
  type VariableFormState,
  type VariableGroup,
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
  };
}

function groupTargets(g: VariableGroup): ValueTarget[] {
  return VALUE_TARGETS.filter((t) => Boolean(g.byTarget[t]));
}

function valueSummary(g: VariableGroup, filter: TargetFilter): string {
  if (filter !== "all") {
    const e = g.byTarget[filter];
    if (!e) return "••••••••••";
    if (e.sensitive) return "••••••••••";
    return e.value || "—";
  }
  const entries = groupTargets(g).map((t) => g.byTarget[t]!);
  if (entries.length === 0) return "••••••••••";
  if (entries.some((e) => e.sensitive)) return "••••••••••";
  const values = new Set(entries.map((e) => e.value || ""));
  if (values.size === 1) return entries[0].value || "—";
  return "Multiple values";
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

  const groups = useMemo(() => {
    let list = groupVariableEntries(rows);
    if (filter !== "all") list = list.filter((g) => Boolean(g.byTarget[filter]));
    const q = query.trim().toLowerCase();
    if (q) list = list.filter((g) => g.name.toLowerCase().includes(q));
    return list;
  }, [rows, filter, query]);

  function openAdd(name = "") {
    setEditingName(null);
    setForm({ ...emptyForm(form.repositoryId || defaultRepo), name });
    setDialogOpen(true);
  }

  function openEdit(g: VariableGroup) {
    const allTargets = groupTargets(g);
    // When filtered to one env, only edit that row — do not rewrite other targets.
    const targets =
      filter !== "all" && g.byTarget[filter] ? ([filter] as ValueTarget[]) : allTargets;
    const primary =
      (filter !== "all" && g.byTarget[filter]) ||
      g.byTarget.development ||
      g.byTarget.preview ||
      g.byTarget.production ||
      Object.values(g.byTarget)[0];

    let value = primary && !primary.sensitive ? primary.value || "" : "";
    if (filter === "all" && targets.length > 1) {
      const entries = targets.map((t) => g.byTarget[t]!);
      const plain = new Set(
        entries.filter((e) => !e.sensitive).map((e) => e.value || ""),
      );
      // Differing or sensitive values → blank so Save does not collapse them.
      if (entries.some((e) => e.sensitive) || plain.size > 1) {
        value = "";
      }
    }

    setEditingName(g.name);
    setForm({
      repositoryId: g.repository_id || defaultRepo,
      name: g.name,
      value,
      valueTargets: targets.length > 0 ? targets : ["development"],
      sensitive: primary?.sensitive ?? false,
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

  async function handleDeleteGroup(g: VariableGroup) {
    const entries =
      filter === "all"
        ? groupTargets(g).map((t) => g.byTarget[t]!)
        : g.byTarget[filter]
          ? [g.byTarget[filter]!]
          : [];
    if (entries.length === 0) return;
    try {
      await onDeleteEntries(entries);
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

      {groups.length === 0 ? (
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
              {groups.map((g, i) => {
                const targets = groupTargets(g);
                return (
                  <tr
                    key={g.key}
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
                              {g.repository_label || g.repository_id}
                            </p>
                          ) : null}
                          <p className="truncate font-medium text-ink">{g.name}</p>
                          <p className="truncate text-xs text-ink-muted">
                            {environmentsLabel(targets)}
                          </p>
                        </div>
                      </div>
                    </td>
                    <td className="px-4 py-3 align-middle">
                      <code className="block truncate font-mono text-xs text-ink-secondary">
                        {valueSummary(g, filter)}
                      </code>
                    </td>
                    <td className="px-4 py-3 align-middle">
                      <div className="flex items-center justify-end gap-1">
                        <WbButton type="button" size="sm" disabled={busy} onClick={() => openEdit(g)}>
                          Edit
                        </WbButton>
                        <WbButton
                          type="button"
                          size="sm"
                          disabled={busy}
                          onClick={() => void handleDeleteGroup(g)}
                        >
                          Delete
                        </WbButton>
                      </div>
                    </td>
                  </tr>
                );
              })}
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
