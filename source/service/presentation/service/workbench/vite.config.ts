import fs from "node:fs";
import path from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig, loadEnv } from "vite";

import { workbenchPgDevPlugin } from "./vite-plugin-workbench-pg";

function resolveEnvPath(envDir: string, p: string): string {
  const t = p.trim();
  if (!t || path.isAbsolute(t)) {
    return t;
  }
  return path.resolve(envDir, t);
}

export default defineConfig(({ mode }) => {
  /** Same folder as presentation service `.env` (DATABASE_URL for local Supabase DB). */
  const envDir = path.resolve(__dirname, "..");
  const env = loadEnv(mode, envDir, "");
  let proxyTarget =
    env.VITE_PROXY_TARGET?.trim() ||
    env.PRESENTATION_BASE_URL?.trim() ||
    "http://127.0.0.1:8080";
  const baseURL = env.PRESENTATION_BASE_URL?.trim();
  if (baseURL?.startsWith("https://") && proxyTarget.startsWith("http://")) {
    proxyTarget = baseURL;
  }
  const workbenchPgUrl =
    env.WORKBENCH_DATABASE_URL?.trim() ||
    env.DATABASE_URL?.trim() ||
    "";

  const tlsCert = resolveEnvPath(envDir, env.PRESENTATION_TLS_CERT?.trim() || "");
  const tlsKey = resolveEnvPath(envDir, env.PRESENTATION_TLS_KEY?.trim() || "");
  const devHttps =
    env.VITE_DEV_HTTPS === "true" ||
    (env.VITE_DEV_HTTPS !== "false" && proxyTarget.startsWith("https://"));
  const https =
    devHttps && tlsCert && tlsKey
      ? {
          key: fs.readFileSync(tlsKey),
          cert: fs.readFileSync(tlsCert),
        }
      : undefined;

  return {
    envDir,
    envPrefix: ["VITE_"],
    plugins: [react(), tailwindcss(), workbenchPgDevPlugin(workbenchPgUrl || undefined)],
    resolve: {
      alias: {
        "@": path.resolve(__dirname, "src"),
      },
    },
    server: {
      host: true,
      port: 5173,
      https,
      proxy: {
        "/api": {
          target: proxyTarget,
          changeOrigin: true,
          secure: false,
          rewrite: (p) => {
            const stripped = p.replace(/^\/api/, "");
            return stripped === "" ? "/" : stripped;
          },
        },
      },
    },
  };
});
