import type { VariableEntry, VariableFormState } from "./types";

// VariableWritePlan is the pure decision of a save: which value_targets to PUT
// (upsert) and which to DELETE. It is the single source of truth shared by the
// project-variables and ticket-overlay editors so both behave identically.
export type VariableWritePlan = {
  puts: string[];
  deletes: string[];
  // Non-empty when the form is invalid and no writes should run.
  error?: string;
};

// planVariableWrites decides the writes for one save.
//
// Rules:
//   - PUT every selected target, but only when a value is supplied. An empty
//     value means "keep existing", so it is valid only when no *new* target is
//     being introduced (otherwise there is nothing to store).
//   - DELETE a target only when it (a) already exists for this name, (b) was
//     unchecked (not in valueTargets), and (c) is one this dialog was managing
//     (managedTargets). Add manages nothing, so a name that collides with an
//     existing one is extended, never overwritten — and editing a single value
//     cluster never touches the name's other clusters.
export function planVariableWrites(
  form: Pick<VariableFormState, "name" | "value" | "valueTargets" | "managedTargets">,
  existingRows: Pick<VariableEntry, "name" | "value_target">[],
): VariableWritePlan {
  const name = form.name.trim();
  const keep = new Set(form.valueTargets);
  const existingTargets = new Set(
    existingRows.filter((r) => r.name === name).map((r) => r.value_target),
  );

  if (!form.value) {
    const added = form.valueTargets.filter((t) => !existingTargets.has(t));
    if (added.length > 0) {
      return { puts: [], deletes: [], error: "value is required when adding new environments" };
    }
  }

  const managed = new Set(form.managedTargets);
  const deletes = existingRows
    .filter(
      (r) => r.name === name && !keep.has(r.value_target) && managed.has(r.value_target),
    )
    .map((r) => r.value_target);

  const puts = form.value ? [...form.valueTargets] : [];
  return { puts, deletes };
}
