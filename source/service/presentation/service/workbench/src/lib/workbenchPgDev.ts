/**
 * Dev-server route served by vite-plugin-workbench-pg.ts (never in production bundle behavior:
 * middleware exists only during `vite dev`).
 */
export const WORKBENCH_PG_IDN_ACCOUNTS_PATH = "/__workbench__/pg/idn-accounts";

export type IdnAccountDevRow = { id: string; name: string; email: string | null };

export async function fetchIdnAccountsFromWorkbenchDev(): Promise<IdnAccountDevRow[] | null> {
  if (!import.meta.env.DEV) {
    return null;
  }
  try {
    const res = await fetch(WORKBENCH_PG_IDN_ACCOUNTS_PATH);
    if (!res.ok) {
      return null;
    }
    const body: unknown = await res.json();
    if (!body || typeof body !== "object") {
      return null;
    }
    const accounts = (body as { accounts?: unknown }).accounts;
    if (!Array.isArray(accounts)) {
      return null;
    }
    const out: IdnAccountDevRow[] = [];
    for (const row of accounts) {
      if (!row || typeof row !== "object") {
        continue;
      }
      const r = row as Record<string, unknown>;
      if (typeof r.id !== "string") {
        continue;
      }
      const rawEmail = typeof r.email === "string" ? r.email.trim() : null;
      const email = rawEmail && rawEmail.length > 0 ? rawEmail : null;
      const name = typeof r.name === "string" ? r.name : "";
      out.push({ id: r.id, name, email });
    }
    return out;
  } catch {
    return null;
  }
}
