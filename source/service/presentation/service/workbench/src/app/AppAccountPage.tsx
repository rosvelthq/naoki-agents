import { useState } from "react";

import { parseAuthSession } from "@/app/parseSession";
import { apiFetch, apiErrorMessage } from "@/lib/api";
import { useWorkbenchStore } from "@/store/workbenchStore";

export function AppAccountPage() {
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);
  const userEmail = useWorkbenchStore((s) => s.userEmail);
  const userId = useWorkbenchStore((s) => s.userId);
  const setSessionFromAuth = useWorkbenchStore((s) => s.setSessionFromAuth);
  const clearAuthSession = useWorkbenchStore((s) => s.clearAuthSession);

  const [signInEmail, setSignInEmail] = useState("");
  const [signInPassword, setSignInPassword] = useState("");
  const [signUpEmail, setSignUpEmail] = useState("");
  const [signUpPassword, setSignUpPassword] = useState("");
  const [busy, setBusy] = useState<"in" | "up" | "out" | null>(null);
  const [message, setMessage] = useState<{ kind: "ok" | "err"; text: string } | null>(null);

  const signedIn = Boolean(bearerToken);

  async function signIn(e: React.FormEvent) {
    e.preventDefault();
    setBusy("in");
    setMessage(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: "/v1/auth/login",
      withOrgHeader: false,
      body: { email: signInEmail.trim(), password: signInPassword },
    });
    setBusy(null);
    if (!res.ok) {
      setMessage({ kind: "err", text: apiErrorMessage(res) });
      return;
    }
    const parsed = parseAuthSession(res.json);
    if (!parsed) {
      setMessage({ kind: "err", text: "Unexpected login response shape." });
      return;
    }
    setSessionFromAuth({
      ...parsed,
      userEmail: parsed.userEmail || signInEmail.trim(),
    });
    setMessage({ kind: "ok", text: "Signed in." });
  }

  async function signUp(e: React.FormEvent) {
    e.preventDefault();
    setBusy("up");
    setMessage(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: "/v1/auth/signup",
      withOrgHeader: false,
      body: { email: signUpEmail.trim(), password: signUpPassword },
    });
    setBusy(null);
    if (!res.ok) {
      setMessage({ kind: "err", text: apiErrorMessage(res) });
      return;
    }
    const parsed = parseAuthSession(res.json);
    if (!parsed) {
      setMessage({ kind: "err", text: "Unexpected signup response shape." });
      return;
    }
    setSessionFromAuth({
      ...parsed,
      userEmail: parsed.userEmail || signUpEmail.trim(),
    });
    setMessage({ kind: "ok", text: "Account ready — you are signed in." });
  }

  async function signOut() {
    setBusy("out");
    setMessage(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: "/v1/auth/logout",
      bearerToken,
      withOrgHeader: false,
    });
    setBusy(null);
    clearAuthSession();
    if (!res.ok && res.status !== 401) {
      setMessage({ kind: "err", text: apiErrorMessage(res) });
      return;
    }
    setMessage({ kind: "ok", text: "Signed out locally." });
  }

  return (
    <div className="space-y-8">
      {message ? (
        <div
          className={
            message.kind === "ok"
              ? "rounded-md border border-mint-300 bg-mint-100 px-4 py-2 text-sm text-mint-900"
              : "rounded-md border border-red-200 bg-red-50 px-4 py-2 text-sm text-red-900"
          }
        >
          {message.text}
        </div>
      ) : null}

      {signedIn ? (
        <section className="wb-card wb-card-pad">
          <h3 className="text-sm font-semibold text-ink-secondary">Current session</h3>
          <p className="mt-2 text-sm text-ink-secondary">
            Signed in as <span className="font-medium">{userEmail || userId}</span>
          </p>
          <button
            type="button"
            onClick={() => void signOut()}
            disabled={busy !== null}
            className="mt-4 rounded-md bg-mint-900 px-4 py-2 text-sm font-medium text-white hover:bg-mint-800 disabled:opacity-50"
          >
            {busy === "out" ? "Signing out…" : "Sign out"}
          </button>
        </section>
      ) : null}

      <div className="grid gap-8 lg:grid-cols-2">
        <section className="wb-card wb-card-pad">
          <h3 className="text-sm font-semibold text-ink-secondary">Sign in</h3>
          <form className="mt-4 space-y-3" onSubmit={(e) => void signIn(e)}>
            <div className="space-y-1">
              <label className="text-xs font-medium text-ink-secondary" htmlFor="si-email">
                Email
              </label>
              <input
                id="si-email"
                type="email"
                autoComplete="username"
                className="w-full rounded-md border border-border-strong px-3 py-2 text-sm shadow-sm focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent"
                value={signInEmail}
                onChange={(e) => setSignInEmail(e.target.value)}
                required
              />
            </div>
            <div className="space-y-1">
              <label className="text-xs font-medium text-ink-secondary" htmlFor="si-pass">
                Password
              </label>
              <input
                id="si-pass"
                type="password"
                autoComplete="current-password"
                className="w-full rounded-md border border-border-strong px-3 py-2 text-sm shadow-sm focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent"
                value={signInPassword}
                onChange={(e) => setSignInPassword(e.target.value)}
                required
              />
            </div>
            <button
              type="submit"
              disabled={busy !== null}
              className="rounded-md bg-primary px-4 py-2 text-sm font-medium text-white hover:bg-primary-hover disabled:opacity-50"
            >
              {busy === "in" ? "Signing in…" : "Sign in"}
            </button>
          </form>
        </section>

        <section className="wb-card wb-card-pad">
          <h3 className="text-sm font-semibold text-ink-secondary">Sign up</h3>
          <form className="mt-4 space-y-3" onSubmit={(e) => void signUp(e)}>
            <div className="space-y-1">
              <label className="text-xs font-medium text-ink-secondary" htmlFor="su-email">
                Email
              </label>
              <input
                id="su-email"
                type="email"
                autoComplete="email"
                className="w-full rounded-md border border-border-strong px-3 py-2 text-sm shadow-sm focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent"
                value={signUpEmail}
                onChange={(e) => setSignUpEmail(e.target.value)}
                required
              />
            </div>
            <div className="space-y-1">
              <label className="text-xs font-medium text-ink-secondary" htmlFor="su-pass">
                Password
              </label>
              <input
                id="su-pass"
                type="password"
                autoComplete="new-password"
                className="w-full rounded-md border border-border-strong px-3 py-2 text-sm shadow-sm focus:border-accent focus:outline-none focus:ring-1 focus:ring-accent"
                value={signUpPassword}
                onChange={(e) => setSignUpPassword(e.target.value)}
                required
              />
            </div>
            <button
              type="submit"
              disabled={busy !== null}
              className="rounded-md bg-primary px-4 py-2 text-sm font-medium text-white hover:bg-primary-hover disabled:opacity-50"
            >
              {busy === "up" ? "Creating account…" : "Create account"}
            </button>
          </form>
        </section>
      </div>
    </div>
  );
}
