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

function firstEnv(fileEnv: Record<string, string>, keys: string[]): string {
  for (const key of keys) {
    const v = process.env[key]?.trim() || fileEnv[key]?.trim();
    if (v) {
      return v;
    }
  }
  return "";
}

export default defineConfig(({ mode }) => {
  /** Presentation service `.env` (any FORMAT; INTERNAL__DATABASE_URLS__PRIMARY for local Supabase DB). */
  const envDir = path.resolve(__dirname, "..");
  const env = loadEnv(mode, envDir, "");
  let proxyTarget =
    firstEnv(env, ["VITE_PROXY_TARGET", "PRESENTATION__WORKBENCH__VITE__PROXY_TARGET", "PRESENTATION__API__BASE_URL"]) ||
    "http://127.0.0.1:8080";
  const baseURL = firstEnv(env, ["PRESENTATION__API__BASE_URL"]);
  if (baseURL?.startsWith("https://") && proxyTarget.startsWith("http://")) {
    proxyTarget = baseURL;
  }
  const workbenchPgUrl = firstEnv(env, [
    "PRESENTATION__WORKBENCH__DATABASE_URL",
    "INTERNAL__DATABASE_URLS__PRIMARY",
  ]);

  const tlsCert = resolveEnvPath(envDir, firstEnv(env, ["PRESENTATION__API__TLS__CERT"]));
  const tlsKey = resolveEnvPath(envDir, firstEnv(env, ["PRESENTATION__API__TLS__KEY"]));
  const devHttps =
    process.env.VITE_DEV_HTTPS === "true" ||
    env.VITE_DEV_HTTPS === "true" ||
    ((process.env.VITE_DEV_HTTPS ?? env.VITE_DEV_HTTPS) !== "false" && proxyTarget.startsWith("https://"));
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
          // Session SSE can block for environment boot; do not cut the stream.
          timeout: 0,
          proxyTimeout: 0,
          rewrite: (p) => {
            const stripped = p.replace(/^\/api/, "");
            return stripped === "" ? "/" : stripped;
          },
        },
      },
    },
  };
});
