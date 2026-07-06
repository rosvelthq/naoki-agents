import type { IncomingMessage, ServerResponse } from "node:http";

import type { Plugin } from "vite";

const PATH = "/__workbench__/pg/idn-accounts";

/**
 * DEV ONLY: Postgres query wired into the Vite dev server so the browser never sees the DB URL.
 * Rows include `auth.users.email` when `idn_accounts.rid` matches (read access to `auth` schema required). */
export function workbenchPgDevPlugin(connectionString: string | undefined): Plugin {
  const url = connectionString?.trim();
  return {
    name: "workbench-pg-dev",
    configureServer(server) {
      if (!url) {
        server.config.logger.info(`[workbench-pg] no DB URL (${PATH} disabled — set INTERNAL__DATABASE_URLS__PRIMARY or PRESENTATION__WORKBENCH__DATABASE_URL)`);
        return;
      }
      server.middlewares.use((req: IncomingMessage, res: ServerResponse, next: () => void) => {
        if (req.method !== "GET" || req.url?.split("?")[0] !== PATH) {
          next();
          return;
        }
        void (async () => {
          try {
            const { Client } = await import("pg");
            const client = new Client({ connectionString: url });
            await client.connect();
            try {
              const q = await client.query<{ id: string; name: string; email: string | null }>(
                `SELECT ia.id::text AS id,
                        ia.name AS name,
                        au.email::text AS email
                   FROM idn_accounts ia
                   LEFT JOIN auth.users au ON au.id = ia.rid
                  ORDER BY lower(COALESCE(NULLIF(trim(au.email), ''), ia.name))
                  LIMIT 500`,
              );
              res.statusCode = 200;
              res.setHeader("Content-Type", "application/json; charset=utf-8");
              res.end(JSON.stringify({ accounts: q.rows }));
            } finally {
              await client.end().catch(() => {});
            }
          } catch (e) {
            res.statusCode = 503;
            res.setHeader("Content-Type", "application/json; charset=utf-8");
            res.end(
              JSON.stringify({
                error: e instanceof Error ? e.message : "database query failed",
              }),
            );
          }
        })();
      });
    },
  };
}
