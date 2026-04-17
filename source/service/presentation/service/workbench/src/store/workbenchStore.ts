import { create } from "zustand";
import { persist } from "zustand/middleware";

import type { RoutePreset } from "@/data/routePresets";
import { requestUrl } from "@/lib/api";

export type LastResponse = {
  at: string;
  status: number;
  statusText: string;
  durationMs: number;
  bodyText: string;
  requestUrl: string;
  method: string;
};

type WorkbenchState = {
  useProxy: boolean;
  apiBaseUrl: string;
  bearerToken: string;
  refreshToken: string;
  organizationId: string;
  userId: string;
  userEmail: string;
  method: string;
  path: string;
  body: string;
  lastResponse: LastResponse | null;
  lastError: string | null;
  sending: boolean;
  setUseProxy: (useProxy: boolean) => void;
  setApiBaseUrl: (apiBaseUrl: string) => void;
  setBearerToken: (bearerToken: string) => void;
  setRefreshToken: (refreshToken: string) => void;
  setOrganizationId: (organizationId: string) => void;
  setUserId: (userId: string) => void;
  setUserEmail: (userEmail: string) => void;
  setSessionFromAuth: (session: {
    accessToken: string;
    refreshToken: string;
    userId: string;
    userEmail: string;
  }) => void;
  clearAuthSession: () => void;
  setMethod: (method: string) => void;
  setPath: (path: string) => void;
  setBody: (body: string) => void;
  applyPreset: (preset: RoutePreset) => void;
  sendRequest: () => Promise<void>;
};

export const useWorkbenchStore = create<WorkbenchState>()(
  persist(
    (set, get) => ({
      useProxy: true,
      apiBaseUrl: "http://127.0.0.1:8080",
      bearerToken: "",
      refreshToken: "",
      organizationId: "",
      userId: "",
      userEmail: "",
      method: "GET",
      path: "/healthz",
      body: "",
      lastResponse: null,
      lastError: null,
      sending: false,

      setUseProxy: (useProxy) => set({ useProxy }),
      setApiBaseUrl: (apiBaseUrl) => set({ apiBaseUrl }),
      setBearerToken: (bearerToken) => set({ bearerToken }),
      setRefreshToken: (refreshToken) => set({ refreshToken }),
      setOrganizationId: (organizationId) => set({ organizationId }),
      setUserId: (userId) => set({ userId }),
      setUserEmail: (userEmail) => set({ userEmail }),
      setSessionFromAuth: (session) =>
        set({
          bearerToken: session.accessToken,
          refreshToken: session.refreshToken,
          userId: session.userId,
          userEmail: session.userEmail,
        }),
      clearAuthSession: () =>
        set({
          bearerToken: "",
          refreshToken: "",
          userId: "",
          userEmail: "",
        }),
      setMethod: (method) => set({ method }),
      setPath: (path) => set({ path }),
      setBody: (body) => set({ body }),

      applyPreset: (preset) =>
        set({
          method: preset.method,
          path: preset.path,
          body: preset.defaultBody ?? "",
          lastError: null,
        }),

      sendRequest: async () => {
        const {
          useProxy,
          apiBaseUrl,
          method,
          path,
          body,
          bearerToken,
          organizationId,
        } = get();
        const m = method.toUpperCase();
        const url = requestUrl(useProxy, apiBaseUrl, path);
        const trimmedBody = body.trim();
        const sendsBody =
          trimmedBody.length > 0 && m !== "GET" && m !== "HEAD" && m !== "TRACE";

        if (sendsBody) {
          try {
            JSON.parse(trimmedBody);
          } catch {
            set({
              lastError: "Request body is not valid JSON.",
              lastResponse: null,
            });
            return;
          }
        }

        set({ sending: true, lastError: null });

        const headers = new Headers();
        if (sendsBody) {
          headers.set("Content-Type", "application/json");
        }
        if (bearerToken.trim()) {
          headers.set("Authorization", `Bearer ${bearerToken.trim()}`);
        }
        if (organizationId.trim()) {
          headers.set("X-Organization-Id", organizationId.trim());
        }

        const started = performance.now();
        try {
          const res = await fetch(url, {
            method: m,
            headers,
            body: sendsBody ? trimmedBody : undefined,
          });
          const durationMs = Math.round(performance.now() - started);
          const text = await res.text();
          set({
            sending: false,
            lastResponse: {
              at: new Date().toISOString(),
              status: res.status,
              statusText: res.statusText,
              durationMs,
              bodyText: text,
              requestUrl: url,
              method: m,
            },
          });
        } catch (e) {
          const durationMs = Math.round(performance.now() - started);
          const message = e instanceof Error ? e.message : String(e);
          set({
            sending: false,
            lastResponse: null,
            lastError: `${message} (${durationMs}ms)`,
          });
        }
      },
    }),
    {
      name: "presentation-service-workbench",
      partialize: (s) => ({
        useProxy: s.useProxy,
        apiBaseUrl: s.apiBaseUrl,
        bearerToken: s.bearerToken,
        refreshToken: s.refreshToken,
        organizationId: s.organizationId,
        userId: s.userId,
        userEmail: s.userEmail,
        method: s.method,
        path: s.path,
        body: s.body,
      }),
    },
  ),
);
