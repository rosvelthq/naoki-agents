import { create } from "zustand";
import { persist } from "zustand/middleware";

import type { RoutePreset } from "@/data/routePresets";
import { parseRawHeaders, requestUrl } from "@/lib/api";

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
  savedAccounts: WorkbenchAccount[];
  activeAccountId: string;
  useProxy: boolean;
  apiBaseUrl: string;
  bearerToken: string;
  refreshToken: string;
  organizationId: string;
  userId: string;
  userEmail: string;
  rawHeaders: string;
  method: string;
  path: string;
  body: string;
  lastResponse: LastResponse | null;
  lastError: string | null;
  sending: boolean;
  orgNameById: Record<string, string>;
  /** Transient UI — not persisted. Opens the workspace auth dialog from guided pages. */
  authDialogOpen: boolean;
  openAuthDialog: () => void;
  closeAuthDialog: () => void;
  setUseProxy: (useProxy: boolean) => void;
  setApiBaseUrl: (apiBaseUrl: string) => void;
  setBearerToken: (bearerToken: string) => void;
  setRefreshToken: (refreshToken: string) => void;
  setOrganizationId: (organizationId: string, organizationName?: string) => void;
  /** Merges org id→name from /v1/me/organizations (used to label other saved accounts' org rows). */
  recordOrgNames: (rows: { id: string; name: string }[]) => void;
  setUserId: (userId: string) => void;
  setUserEmail: (userEmail: string) => void;
  setRawHeaders: (rawHeaders: string) => void;
  setSessionFromAuth: (session: {
    accessToken: string;
    refreshToken: string;
    userId: string;
    userEmail: string;
  }) => void;
  clearAuthSession: () => void;
  switchToAccount: (accountId: string) => void;
  removeSavedAccount: (accountId: string) => void;
  addManualAccount: (account: {
    userId?: string;
    userEmail?: string;
    bearerToken: string;
    refreshToken?: string;
    organizationId?: string;
    organizationName?: string;
  }) => void;
  setMethod: (method: string) => void;
  setPath: (path: string) => void;
  setBody: (body: string) => void;
  applyPreset: (preset: RoutePreset) => void;
  sendRequest: () => Promise<void>;
};

export type WorkbenchAccount = {
  id: string;
  userId: string;
  userEmail: string;
  bearerToken: string;
  refreshToken: string;
  organizationId: string;
  /** Display label for the last selected org, persisted for inactive accounts (API name not refetched). */
  organizationName: string;
  lastUsedAt: string;
};

function accountIdFrom(userId: string, userEmail: string): string {
  const uid = userId.trim();
  const email = userEmail.trim().toLowerCase();
  if (uid && email) {
    return `${uid}:${email}`;
  }
  if (uid) {
    return uid;
  }
  if (email) {
    return email;
  }
  return `account:${Date.now()}`;
}

function defaultApiBaseUrl(): string {
  const fromEnv = import.meta.env.VITE_API_BASE_URL?.trim();
  if (fromEnv) {
    return fromEnv;
  }
  return "http://127.0.0.1:8080";
}

export const useWorkbenchStore = create<WorkbenchState>()(
  persist(
    (set, get) => ({
      savedAccounts: [],
      activeAccountId: "anonymous",
      useProxy: true,
      apiBaseUrl: defaultApiBaseUrl(),
      bearerToken: "",
      refreshToken: "",
      organizationId: "",
      userId: "",
      userEmail: "",
      rawHeaders: "",
      method: "GET",
      path: "/healthz",
      body: "",
      lastResponse: null,
      lastError: null,
      sending: false,
      orgNameById: {},
      authDialogOpen: false,

      openAuthDialog: () => set({ authDialogOpen: true }),
      closeAuthDialog: () => set({ authDialogOpen: false }),
      setUseProxy: (useProxy) => set({ useProxy }),
      setApiBaseUrl: (apiBaseUrl) => set({ apiBaseUrl }),
      setBearerToken: (bearerToken) => set({ bearerToken }),
      setRefreshToken: (refreshToken) => set({ refreshToken }),
      setOrganizationId: (organizationId, organizationName) =>
        set((state) => {
          const id = organizationId.trim();
          if (!state.bearerToken.trim() || state.activeAccountId === "anonymous") {
            return { organizationId: id };
          }
          return {
            organizationId: id,
            savedAccounts: state.savedAccounts.map((account) => {
              if (account.id !== state.activeAccountId) {
                return account;
              }
              const prevId = account.organizationId?.trim() ?? "";
              if (!id) {
                return { ...account, organizationId: "", organizationName: "" };
              }
              if (organizationName !== undefined) {
                return { ...account, organizationId: id, organizationName };
              }
              if (id === prevId) {
                return { ...account, organizationId: id, organizationName: account.organizationName ?? "" };
              }
              return { ...account, organizationId: id, organizationName: "" };
            }),
          };
        }),
      recordOrgNames: (rows) =>
        set((state) => {
          if (rows.length === 0) {
            return {};
          }
          const prev = state.orgNameById ?? {};
          const orgNameById = { ...prev };
          for (const r of rows) {
            if (r.id && r.name) {
              orgNameById[r.id] = r.name;
            }
          }
          return { orgNameById };
        }),
      setUserId: (userId) => set({ userId }),
      setUserEmail: (userEmail) => set({ userEmail }),
      setRawHeaders: (rawHeaders) => set({ rawHeaders }),
      setSessionFromAuth: (session) =>
        set((state) => {
          const accountId = accountIdFrom(session.userId, session.userEmail);
          const existing = state.savedAccounts.find((a) => a.id === accountId);
          const newOrgId =
            state.activeAccountId !== "anonymous" && state.activeAccountId === accountId
              ? state.organizationId
              : "";
          const newOrgName =
            newOrgId && existing && existing.organizationId?.trim() === newOrgId.trim()
              ? (existing.organizationName ?? "")
              : "";
          const account: WorkbenchAccount = {
            id: accountId,
            userId: session.userId,
            userEmail: session.userEmail,
            bearerToken: session.accessToken,
            refreshToken: session.refreshToken,
            organizationId: newOrgId,
            organizationName: newOrgName,
            lastUsedAt: new Date().toISOString(),
          };
          return {
            bearerToken: session.accessToken,
            refreshToken: session.refreshToken,
            userId: session.userId,
            userEmail: session.userEmail,
            organizationId: existing?.organizationId ?? "",
            activeAccountId: accountId,
            savedAccounts: existing
              ? state.savedAccounts.map((a) => (a.id === accountId ? { ...a, ...account } : a))
              : [account, ...state.savedAccounts],
          };
        }),
      clearAuthSession: () =>
        set({
          bearerToken: "",
          refreshToken: "",
          organizationId: "",
          userId: "",
          userEmail: "",
          activeAccountId: "anonymous",
        }),
      switchToAccount: (accountId) =>
        set((state) => {
          if (accountId === "anonymous") {
            return {
              bearerToken: "",
              refreshToken: "",
              organizationId: "",
              userId: "",
              userEmail: "",
              activeAccountId: "anonymous",
            };
          }
          const account = state.savedAccounts.find((candidate) => candidate.id === accountId);
          if (!account) {
            return {};
          }
          return {
            bearerToken: account.bearerToken,
            refreshToken: account.refreshToken,
            organizationId: account.organizationId,
            userId: account.userId,
            userEmail: account.userEmail,
            activeAccountId: account.id,
            savedAccounts: state.savedAccounts.map((candidate) =>
              candidate.id === account.id
                ? { ...candidate, lastUsedAt: new Date().toISOString() }
                : candidate,
            ),
          };
        }),
      removeSavedAccount: (accountId) =>
        set((state) => {
          const nextAccounts = state.savedAccounts.filter((account) => account.id !== accountId);
          if (state.activeAccountId !== accountId) {
            return { savedAccounts: nextAccounts };
          }
          return {
            savedAccounts: nextAccounts,
            bearerToken: "",
            refreshToken: "",
            organizationId: "",
            userId: "",
            userEmail: "",
            activeAccountId: "anonymous",
          };
        }),
      addManualAccount: (account) =>
        set((state) => {
          const nextId = accountIdFrom(account.userId ?? "", account.userEmail ?? "");
          const nextAccount: WorkbenchAccount = {
            id: nextId,
            userId: account.userId?.trim() ?? "",
            userEmail: account.userEmail?.trim() ?? "",
            bearerToken: account.bearerToken.trim(),
            refreshToken: account.refreshToken?.trim() ?? "",
            organizationId: account.organizationId?.trim() ?? "",
            organizationName: account.organizationName?.trim() ?? "",
            lastUsedAt: new Date().toISOString(),
          };
          const existing = state.savedAccounts.find((candidate) => candidate.id === nextId);
          return {
            savedAccounts: existing
              ? state.savedAccounts.map((candidate) =>
                  candidate.id === nextId ? { ...candidate, ...nextAccount } : candidate,
                )
              : [nextAccount, ...state.savedAccounts],
            activeAccountId: nextId,
            bearerToken: nextAccount.bearerToken,
            refreshToken: nextAccount.refreshToken,
            organizationId: nextAccount.organizationId,
            userId: nextAccount.userId,
            userEmail: nextAccount.userEmail,
          };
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
          rawHeaders,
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
        for (const header of parseRawHeaders(rawHeaders)) {
          headers.set(header.name, header.value);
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
        rawHeaders: s.rawHeaders,
        savedAccounts: s.savedAccounts,
        activeAccountId: s.activeAccountId,
        orgNameById: s.orgNameById,
        method: s.method,
        path: s.path,
        body: s.body,
      }),
      onRehydrateStorage: () => (_state, err) => {
        if (err) {
          return;
        }
        const envBase = import.meta.env.VITE_API_BASE_URL?.trim();
        if (!envBase?.startsWith("https://")) {
          return;
        }
        useWorkbenchStore.setState((s) => {
          if (!s.apiBaseUrl.startsWith("http://") || s.apiBaseUrl.startsWith("https://")) {
            return {};
          }
          return { apiBaseUrl: envBase, useProxy: true };
        });
      },
    },
  ),
);
