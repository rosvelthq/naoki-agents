export const VALUE_TARGETS = ["development", "preview", "production"] as const;
export type ValueTarget = (typeof VALUE_TARGETS)[number];

export type VariableEntry = {
  name: string;
  value_target: string;
  value?: string;
  sensitive: boolean;
  reference?: string;
  repository_id?: string;
  repository_label?: string;
};

export type VariableRepoOption = {
  repository_id: string;
  label: string;
};

export type VariableFormState = {
  repositoryId?: string;
  name: string;
  value: string;
  valueTargets: string[];
  sensitive: boolean;
  // Targets that already existed for this name when the dialog opened, i.e. the
  // ones this dialog is allowed to remove when they are unchecked on save. Empty
  // on Add so a colliding name is only ever extended, never overwritten.
  managedTargets: string[];
};

export type VariableGroup = {
  key: string;
  name: string;
  repository_id?: string;
  repository_label?: string;
  byTarget: Partial<Record<ValueTarget, VariableEntry>>;
};

// VariableRow is a single displayed line: one name × one value cluster. Targets
// that share the same plaintext value collapse into one row (Vercel-style "All
// Environments"); differing values — and every sensitive target — render as
// their own row so each is independently editable.
export type VariableRow = {
  key: string;
  name: string;
  repository_id?: string;
  repository_label?: string;
  targets: ValueTarget[];
  sensitive: boolean;
  // Shared plaintext value for the cluster; "" when sensitive (opaque).
  value: string;
  // Underlying entries backing this row (one per target) — used for delete.
  entries: VariableEntry[];
};

// buildVariableRows explodes grouped entries into display rows, clustering only
// targets that carry an identical non-sensitive value. `filter` narrows to a
// single environment tab; "all" clusters across environments.
export function buildVariableRows(
  rows: VariableEntry[],
  filter: "all" | ValueTarget,
): VariableRow[] {
  const out: VariableRow[] = [];
  for (const g of groupVariableEntries(rows)) {
    const present = VALUE_TARGETS.filter((t) => Boolean(g.byTarget[t]));
    const shown = filter === "all" ? present : present.filter((t) => t === filter);
    if (shown.length === 0) continue;

    const clusters: VariableRow[] = [];
    for (const t of shown) {
      const e = g.byTarget[t]!;
      const hit = e.sensitive
        ? undefined
        : clusters.find((c) => !c.sensitive && c.value === (e.value || ""));
      if (hit) {
        hit.targets.push(t);
        hit.entries.push(e);
      } else {
        clusters.push({
          key: "",
          name: g.name,
          repository_id: g.repository_id,
          repository_label: g.repository_label,
          targets: [t],
          sensitive: e.sensitive,
          value: e.sensitive ? "" : e.value || "",
          entries: [e],
        });
      }
    }
    for (const c of clusters) {
      c.key = `${g.repository_id || ""}::${g.name}::${c.targets.join(",")}`;
      out.push(c);
    }
  }
  return out;
}

export function groupVariableEntries(rows: VariableEntry[]): VariableGroup[] {
  const map = new Map<string, VariableGroup>();
  for (const row of rows) {
    const key = `${row.repository_id || ""}::${row.name}`;
    let g = map.get(key);
    if (!g) {
      g = {
        key,
        name: row.name,
        repository_id: row.repository_id,
        repository_label: row.repository_label,
        byTarget: {},
      };
      map.set(key, g);
    }
    const t = row.value_target as ValueTarget;
    if (VALUE_TARGETS.includes(t)) {
      g.byTarget[t] = row;
    }
  }
  return Array.from(map.values()).sort((a, b) => {
    const ra = a.repository_label || a.repository_id || "";
    const rb = b.repository_label || b.repository_id || "";
    if (ra !== rb) return ra.localeCompare(rb);
    return a.name.localeCompare(b.name);
  });
}
