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
};

export type VariableGroup = {
  key: string;
  name: string;
  repository_id?: string;
  repository_label?: string;
  byTarget: Partial<Record<ValueTarget, VariableEntry>>;
};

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
