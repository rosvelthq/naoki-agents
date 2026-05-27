import path from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig, loadEnv } from "vite";

import { workbenchPgDevPlugin } from "./vite-plugin-workbench-pg";

export default defineConfig(({ mode }) => {
  /** Same folder as presentation service `.env` (DATABASE_URL for local Supabase DB). */
  const envDir = path.resolve(__dirname, "..");
  const env = loadEnv(mode, envDir, "");
  const proxyTarget = env.VITE_PROXY_TARGET || "http://127.0.0.1:8080";
  const workbenchPgUrl =
    env.WORKBENCH_DATABASE_URL?.trim() ||
    env.DATABASE_URL?.trim() ||
    "";

  return {
    envDir,
    plugins: [react(), tailwindcss(), workbenchPgDevPlugin(workbenchPgUrl || undefined)],
    resolve: {
      alias: {
        "@": path.resolve(__dirname, "src"),
      },
    },
    server: {
      port: 5173,
      proxy: {
        "/api": {
          target: proxyTarget,
          changeOrigin: true,
          rewrite: (p) => {
            const stripped = p.replace(/^\/api/, "");
            return stripped === "" ? "/" : stripped;
          },
        },
      },
    },
  };
});
