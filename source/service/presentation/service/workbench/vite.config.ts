import fs from "node:fs";
import os from "node:os";
import path from "node:path";
import tailwindcss from "@tailwindcss/vite";
import react from "@vitejs/plugin-react";
import { defineConfig, loadEnv } from "vite";

import { workbenchPgDevPlugin } from "./vite-plugin-workbench-pg";

const FILE_PREFIX = "file:";

function firstEnv(fileEnv: Record<string, string>, keys: string[]): string {
  for (const key of keys) {
    const v = process.env[key]?.trim() || fileEnv[key]?.trim();
    if (v) {
      return v;
    }
  }
  return "";
}

/** Same rules as Go env.GetBytes: inline PEM body, or file:/path (optional ~/). */
function loadPemBytes(envDir: string, value: string): Buffer | undefined {
  if (!value) {
    return undefined;
  }
  const trimmed = value.trim();
  if (!trimmed.startsWith(FILE_PREFIX)) {
    return Buffer.from(value);
  }
  let filePath = trimmed.slice(FILE_PREFIX.length).trim();
  if (!filePath) {
    throw new Error(`${FILE_PREFIX} prefix with empty path`);
  }
  if (filePath === "~" || filePath.startsWith("~/")) {
    const home = os.homedir();
    filePath = filePath === "~" ? home : path.join(home, filePath.slice(2));
  }
  if (!path.isAbsolute(filePath)) {
    filePath = path.resolve(envDir, filePath);
  }
  return fs.readFileSync(filePath);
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

  const tlsCertRaw = firstEnv(env, ["PRESENTATION__API__TLS__CERT"]);
  const tlsKeyRaw = firstEnv(env, ["PRESENTATION__API__TLS__KEY"]);
  const tlsCert = loadPemBytes(envDir, tlsCertRaw);
  const tlsKey = loadPemBytes(envDir, tlsKeyRaw);
  const devHttps =
    process.env.VITE_DEV_HTTPS === "true" ||
    env.VITE_DEV_HTTPS === "true" ||
    ((process.env.VITE_DEV_HTTPS ?? env.VITE_DEV_HTTPS) !== "false" && proxyTarget.startsWith("https://"));
  const https =
    devHttps && tlsCert && tlsKey
      ? {
          key: tlsKey,
          cert: tlsCert,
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
      // Localhost only: workbenchPgDevPlugin serves account emails without a session.
      // `npm run dev -- --host` opens it to the network.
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
