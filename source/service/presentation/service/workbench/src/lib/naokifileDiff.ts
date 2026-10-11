import { createTwoFilesPatch, diffLines } from "diff";

/** Unified diff between authored YAML and normalized YAML (empty when equal). */
export function naokifileNormalizedPatch(authored: string, normalized: string): string {
  if (authored === normalized) return "";
  return createTwoFilesPatch("authored", "normalized", authored, normalized, undefined, undefined, {
    context: 3,
  });
}

export type DiffLine = {
  kind: "added" | "removed" | "same";
  text: string;
};

export type DiffRow = {
  /** "=" unchanged, "-" only in base, "+" only in incoming, "~" replaced. */
  marker: "=" | "-" | "+" | "~";
  left: string | null;
  right: string | null;
  leftNo: number | null;
  rightNo: number | null;
};

/**
 * Aligns a diff into side-by-side rows.
 *
 * A removed run and the added run that follows it are zipped into replacement
 * rows, so an edited line shows old and new on the same row instead of as two
 * unrelated stripes.
 */
export function naokifileDiffRows(base: string, incoming: string): DiffRow[] {
  const rows: DiffRow[] = [];
  let leftNo = 0;
  let rightNo = 0;

  const flush = (removed: string[], added: string[]) => {
    const pairs = Math.min(removed.length, added.length);
    for (let i = 0; i < pairs; i += 1) {
      rows.push({
        marker: "~",
        left: removed[i],
        right: added[i],
        leftNo: (leftNo += 1),
        rightNo: (rightNo += 1),
      });
    }
    for (let i = pairs; i < removed.length; i += 1) {
      rows.push({ marker: "-", left: removed[i], right: null, leftNo: (leftNo += 1), rightNo: null });
    }
    for (let i = pairs; i < added.length; i += 1) {
      rows.push({ marker: "+", left: null, right: added[i], leftNo: null, rightNo: (rightNo += 1) });
    }
  };

  let pendingRemoved: string[] = [];
  let pendingAdded: string[] = [];

  for (const part of diffLines(base, incoming)) {
    const lines = part.value.replace(/\n$/, "").split("\n");
    if (part.removed) {
      pendingRemoved.push(...lines);
      continue;
    }
    if (part.added) {
      pendingAdded.push(...lines);
      continue;
    }
    flush(pendingRemoved, pendingAdded);
    pendingRemoved = [];
    pendingAdded = [];
    for (const line of lines) {
      rows.push({
        marker: "=",
        left: line,
        right: line,
        leftNo: (leftNo += 1),
        rightNo: (rightNo += 1),
      });
    }
  }
  flush(pendingRemoved, pendingAdded);
  return rows;
}

export function naokifileDiffLines(authored: string, normalized: string): DiffLine[] {
  if (authored === normalized) return [];
  const parts = diffLines(authored, normalized);
  const out: DiffLine[] = [];
  for (const part of parts) {
    const kind: DiffLine["kind"] = part.added ? "added" : part.removed ? "removed" : "same";
    const lines = part.value.replace(/\n$/, "").split("\n");
    for (const line of lines) {
      out.push({ kind, text: line });
    }
  }
  return out;
}
