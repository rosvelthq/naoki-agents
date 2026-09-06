import { FormEvent, Fragment, useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import { parseAuthSession } from "@/app/parseSession";
import { apiErrorMessage, apiFetch, requestOtp, verifyOtp } from "@/lib/api";
import { getSupabaseBrowserClient } from "@/lib/supabaseWorkbench";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { WorkbenchSeedEmailCombobox } from "@/components/WorkbenchSeedEmailCombobox";
import { WbInput, WbTextarea } from "@/components/workbench/FormField";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { useWorkbenchStore } from "@/store/workbenchStore";
import { cn } from "@/lib/utils";

const passwordSignupEnabled = import.meta.env.VITE_AUTH_SIGNUP_ENABLED === "true";
const passwordLoginEnabled = import.meta.env.VITE_AUTH_PASSWORD_LOGIN_ENABLED === "true";
const passwordTabDisabled = !passwordSignupEnabled && !passwordLoginEnabled;

type OrgRow = { id: string; name: string; isAdministrator: boolean };

function SessionChip({ children, dim }: { children: ReactNode; dim?: boolean }) {
  return (
    <span className={cn("font-medium", dim ? "text-ink-muted" : undefined)}>{children}</span>
  );
}

export function WorkbenchHeader() {
  const useProxy = useWorkbenchStore((s) => s.useProxy);
  const apiBaseUrl = useWorkbenchStore((s) => s.apiBaseUrl);
  const bearerToken = useWorkbenchStore((s) => s.bearerToken);
  const organizationId = useWorkbenchStore((s) => s.organizationId);
  const userEmail = useWorkbenchStore((s) => s.userEmail);
  const userId = useWorkbenchStore((s) => s.userId);
  const activeAccountId = useWorkbenchStore((s) => s.activeAccountId);
  const savedAccounts = useWorkbenchStore((s) => s.savedAccounts);
  const rawHeaders = useWorkbenchStore((s) => s.rawHeaders);

  const setUseProxy = useWorkbenchStore((s) => s.setUseProxy);
  const setApiBaseUrl = useWorkbenchStore((s) => s.setApiBaseUrl);
  const setSessionFromAuth = useWorkbenchStore((s) => s.setSessionFromAuth);
  const setOrganizationId = useWorkbenchStore((s) => s.setOrganizationId);
  const recordOrgNames = useWorkbenchStore((s) => s.recordOrgNames);
  const orgNameById = useWorkbenchStore((s) => s.orgNameById);
  const setRawHeaders = useWorkbenchStore((s) => s.setRawHeaders);
  const switchToAccount = useWorkbenchStore((s) => s.switchToAccount);
  const removeSavedAccount = useWorkbenchStore((s) => s.removeSavedAccount);
  const addManualAccount = useWorkbenchStore((s) => s.addManualAccount);
  const authDialogOpen = useWorkbenchStore((s) => s.authDialogOpen);
  const openAuthDialog = useWorkbenchStore((s) => s.openAuthDialog);
  const closeAuthDialog = useWorkbenchStore((s) => s.closeAuthDialog);

  const [configOpen, setConfigOpen] = useState(false);
  const [accountMenuOpen, setAccountMenuOpen] = useState(false);
  const [addCloseOnSuccess, setAddCloseOnSuccess] = useState(true);
  const addCloseOnSuccessRef = useRef(true);
  const [authMessage, setAuthMessage] = useState<{ kind: "ok" | "err"; text: string } | null>(null);
  const [busy, setBusy] = useState<"in" | "up" | "otpSend" | "otpVerify" | "imp" | null>(null);
  const [authEmail, setAuthEmail] = useState("");
  const [authPassword, setAuthPassword] = useState("");
  const [manualBearer, setManualBearer] = useState("");
  const [impersonateEmail, setImpersonateEmail] = useState("");
  const [otpStage, setOtpStage] = useState<"request" | "verify">("request");
  const [otpEmail, setOtpEmail] = useState("");
  const [otpRequestEmail, setOtpRequestEmail] = useState("");
  const [otpCode, setOtpCode] = useState("");
  const [resendAt, setResendAt] = useState<number | null>(null);
  const [resendNow, setResendNow] = useState(() => Date.now());
  const otpCodeRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    if (resendAt === null) {
      return;
    }
    const id = window.setInterval(() => setResendNow(Date.now()), 1000);
    return () => window.clearInterval(id);
  }, [resendAt]);

  useEffect(() => {
    if (otpStage === "verify") {
      otpCodeRef.current?.focus();
    }
  }, [otpStage]);

  useEffect(() => {
    addCloseOnSuccessRef.current = addCloseOnSuccess;
  }, [addCloseOnSuccess]);
  const [accountOrgsById, setAccountOrgsById] = useState<Record<string, OrgRow[]>>({});
  const [accountOrgStateById, setAccountOrgStateById] = useState<
    Record<string, "idle" | "loading" | "ok" | "err">
  >({});
  const [accountOrgErrorById, setAccountOrgErrorById] = useState<Record<string, string>>({});

  const signedIn = Boolean(bearerToken.trim());

  const orgSelectOptions = useMemo((): OrgRow[] => {
    const activeRows = activeAccountId === "anonymous" ? [] : (accountOrgsById[activeAccountId] ?? []);
    const id = organizationId.trim();
    if (id && !activeRows.some((o) => o.id === id)) {
      return [...activeRows, { id, name: "Unknown org (stale id)", isAdministrator: false }];
    }
    return activeRows;
  }, [activeAccountId, accountOrgsById, organizationId]);

  const sessionButtonContent = useMemo((): ReactNode => {
    if (activeAccountId === "anonymous" || !signedIn) {
      return <SessionChip dim>Anonymous</SessionChip>;
    }
    const who = userEmail || userId || "User";
    const oid = organizationId.trim();
    if (!oid) {
      return (
        <span className="inline min-w-0">
          {who}
          <span className="text-primary-foreground/60"> · </span>
          <SessionChip dim>No org</SessionChip>
        </span>
      );
    }
    const row = orgSelectOptions.find((o) => o.id === oid);
    const oname = row?.name ?? oid;
    return (
      <span>
        {who} · {oname}
      </span>
    );
  }, [activeAccountId, signedIn, userEmail, userId, organizationId, orgSelectOptions]);

  useEffect(() => {
    if (!accountMenuOpen) {
      return;
    }
    if (savedAccounts.length === 0) {
      setAccountOrgsById({});
      setAccountOrgStateById({});
      setAccountOrgErrorById({});
      return;
    }
    let cancelled = false;
    void (async () => {
      const accountsToLoad = savedAccounts.filter((account) => Boolean(account.bearerToken.trim()));
      if (accountsToLoad.length === 0) {
        setAccountOrgsById({});
        setAccountOrgStateById({});
        setAccountOrgErrorById({});
        return;
      }
      setAccountOrgStateById((prev) => {
        const next = { ...prev };
        for (const account of accountsToLoad) {
          next[account.id] = "loading";
        }
        return next;
      });
      setAccountOrgErrorById((prev) => {
        const next = { ...prev };
        for (const account of accountsToLoad) {
          next[account.id] = "";
        }
        return next;
      });
      const results = await Promise.all(
        accountsToLoad.map(async (account) => {
          const res = await apiFetch({
            useProxy,
            apiBaseUrl,
            method: "GET",
            path: "/v1/me/organizations",
            bearerToken: account.bearerToken,
            withOrgHeader: false,
            rawHeaders,
          });
          if (!res.ok) {
            return { accountId: account.id, ok: false as const, error: apiErrorMessage(res), rows: [] as OrgRow[] };
          }
          const body = res.json as { organizations?: unknown };
          const rows = Array.isArray(body.organizations) ? body.organizations : [];
          const next = rows
            .map((item) => {
              if (!item || typeof item !== "object") {
                return null;
              }
              const row = item as Record<string, unknown>;
              if (typeof row.id !== "string" || typeof row.name !== "string") {
                return null;
              }
              return { id: row.id, name: row.name, isAdministrator: row.isAdministrator === true };
            })
            .filter((item): item is OrgRow => Boolean(item));
          return { accountId: account.id, ok: true as const, rows: next };
        }),
      );
      if (cancelled) {
        return;
      }
      setAccountOrgsById((prev) => {
        const next = { ...prev };
        for (const result of results) {
          next[result.accountId] = result.ok ? result.rows : [];
        }
        return next;
      });
      setAccountOrgStateById((prev) => {
        const next = { ...prev };
        for (const result of results) {
          next[result.accountId] = result.ok ? "ok" : "err";
        }
        return next;
      });
      setAccountOrgErrorById((prev) => {
        const next = { ...prev };
        for (const result of results) {
          next[result.accountId] = result.ok ? "" : result.error;
        }
        return next;
      });
      const mergedRows = results.flatMap((result) => (result.ok ? result.rows : []));
      if (mergedRows.length > 0) {
        recordOrgNames(mergedRows);
      }
      const st = useWorkbenchStore.getState();
      const oid = st.organizationId.trim();
      if (oid) {
        const activeRows = st.activeAccountId === "anonymous" ? [] : (results.find((r) => r.accountId === st.activeAccountId && r.ok)?.rows ?? []);
        const match = activeRows.find((o) => o.id === oid);
        if (match) {
          const acc = st.savedAccounts.find((a) => a.id === st.activeAccountId);
          if (acc && (acc.organizationName !== match.name)) {
            st.setOrganizationId(oid, match.name);
          }
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [accountMenuOpen, apiBaseUrl, rawHeaders, useProxy, recordOrgNames, savedAccounts]);

  async function signIn() {
    setBusy("in");
    setAuthMessage(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: "/v1/auth/login",
      withOrgHeader: false,
      body: { email: authEmail.trim(), password: authPassword },
      rawHeaders,
    });
    setBusy(null);
    if (!res.ok) {
      setAuthMessage({ kind: "err", text: apiErrorMessage(res) });
      return;
    }
    const parsed = parseAuthSession(res.json);
    if (!parsed) {
      setAuthMessage({ kind: "err", text: "Unexpected login response shape." });
      return;
    }
    setSessionFromAuth({ ...parsed, userEmail: parsed.userEmail || authEmail.trim() });
    setAuthPassword("");
    setAuthMessage({ kind: "ok", text: "Signed in and switched active account." });
    if (addCloseOnSuccessRef.current) {
      closeAuthDialog();
    }
  }

  async function signUp() {
    setBusy("up");
    setAuthMessage(null);
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: "/v1/auth/signup",
      withOrgHeader: false,
      body: { email: authEmail.trim(), password: authPassword },
      rawHeaders,
    });
    setBusy(null);
    if (!res.ok) {
      setAuthMessage({ kind: "err", text: apiErrorMessage(res) });
      return;
    }
    const parsed = parseAuthSession(res.json);
    if (!parsed) {
      setAuthMessage({ kind: "err", text: "Unexpected signup response shape." });
      return;
    }
    setSessionFromAuth({ ...parsed, userEmail: parsed.userEmail || authEmail.trim() });
    setAuthPassword("");
    setAuthMessage({ kind: "ok", text: "Account created and activated." });
    if (addCloseOnSuccessRef.current) {
      closeAuthDialog();
    }
  }

  async function sendOtpCode(emailOverride?: string) {
    const email = (emailOverride ?? otpRequestEmail).trim();
    if (!email) {
      setAuthMessage({ kind: "err", text: "Email is required." });
      return;
    }
    setBusy("otpSend");
    setAuthMessage(null);
    const res = await requestOtp({ useProxy, apiBaseUrl, rawHeaders, email });
    setBusy(null);
    if (!res.ok) {
      if (res.status === 429) {
        setResendAt(Date.now() + 60_000);
      }
      setAuthMessage({ kind: "err", text: apiErrorMessage(res) });
      return;
    }
    setOtpEmail(email);
    setOtpStage("verify");
    setOtpCode("");
    setAuthMessage({ kind: "ok", text: `Code sent to ${email}.` });
  }

  async function verifyOtpCode() {
    const code = otpCode.trim();
    const email = otpEmail.trim() || otpRequestEmail.trim();
    if (!email || !code) {
      setAuthMessage({ kind: "err", text: "Email and code are required." });
      return;
    }
    setBusy("otpVerify");
    setAuthMessage(null);
    const res = await verifyOtp({ useProxy, apiBaseUrl, rawHeaders, email, code });
    setBusy(null);
    if (!res.ok) {
      if (res.status === 429) {
        setResendAt(Date.now() + 60_000);
      }
      setAuthMessage({ kind: "err", text: apiErrorMessage(res) });
      return;
    }
    const parsed = parseAuthSession(res.json);
    if (!parsed) {
      setAuthMessage({ kind: "err", text: "Unexpected verify response shape." });
      return;
    }
    setSessionFromAuth({ ...parsed, userEmail: parsed.userEmail || email });
    setAuthMessage({ kind: "ok", text: "Signed in via email code." });
    setOtpCode("");
    setOtpStage("request");
    setOtpRequestEmail("");
    setOtpEmail("");
    if (addCloseOnSuccessRef.current) {
      closeAuthDialog();
    }
  }

  function changeOtpEmail() {
    setOtpRequestEmail((prev) => (otpEmail.trim() ? otpEmail.trim() : prev));
    setOtpStage("request");
    setOtpCode("");
    setOtpEmail("");
    setAuthMessage(null);
  }

  const resendDisabled = resendAt !== null && resendAt > resendNow;
  const resendSecondsLeft = resendDisabled ? Math.ceil((resendAt! - resendNow) / 1000) : 0;

  const trimmedAuthEmail = authEmail.trim();
  const passwordAuthReady =
    trimmedAuthEmail.length > 0 &&
    authPassword.length > 0 &&
    trimmedAuthEmail.includes("@");

  const trimmedOtpRequestEmail = otpRequestEmail.trim();
  const otpSendReady = trimmedOtpRequestEmail.length > 0 && trimmedOtpRequestEmail.includes("@");

  const otpVerifyEmail = otpEmail.trim() || trimmedOtpRequestEmail;
  const otpVerifyReady =
    otpVerifyEmail.length > 0 && otpVerifyEmail.includes("@") && otpCode.trim().length > 0;

  const otpComboSendDisabled =
    busy !== null ||
    resendDisabled ||
    (otpStage === "request" ? !otpSendReady : !otpEmail.trim());

  const otpSendButtonLabel =
    busy === "otpSend"
      ? "Sending..."
      : resendDisabled
        ? `Send in ${resendSecondsLeft}s`
        : otpStage === "verify"
          ? "Send again"
          : "Send code";

  const bearerSubmitReady = manualBearer.trim().length > 0;

  const impersonateTargetEmail = impersonateEmail.trim();
  const impersonateReady = impersonateTargetEmail.includes("@");

  async function impersonateLogin(emailRaw: string) {
    const email = emailRaw.trim();
    if (!email.includes("@")) {
      setAuthMessage({ kind: "err", text: "Enter a valid email (password = email for seeded users)." });
      return;
    }
    setBusy("imp");
    setAuthMessage(null);
    const password = email;

    const supabase = getSupabaseBrowserClient();
    if (supabase) {
      const { data, error } = await supabase.auth.signInWithPassword({ email, password });
      if (!error && data.session?.access_token && data.user?.id) {
        void supabase.auth.signOut();
        setSessionFromAuth({
          accessToken: data.session.access_token,
          refreshToken: data.session.refresh_token ?? "",
          userId: data.user.id,
          userEmail: data.user.email ?? email,
        });
        setAuthMessage({ kind: "ok", text: "Signed in via Supabase (password = email)." });
        setBusy(null);
        if (addCloseOnSuccessRef.current) {
          closeAuthDialog();
        }
        return;
      }
    }

    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "POST",
      path: "/v1/auth/login",
      withOrgHeader: false,
      body: { email, password },
      rawHeaders,
    });
    setBusy(null);
    if (!res.ok) {
      const hint = getSupabaseBrowserClient() ? "" : " Configure VITE_SUPABASE_URL + VITE_SUPABASE_PUBLISHABLE_KEY to try Supabase auth first.";
      setAuthMessage({ kind: "err", text: `${apiErrorMessage(res)}${hint}` });
      return;
    }
    const parsed = parseAuthSession(res.json);
    if (!parsed) {
      setAuthMessage({ kind: "err", text: "Unexpected login response shape." });
      return;
    }
    setSessionFromAuth({ ...parsed, userEmail: parsed.userEmail || email });
    setAuthMessage({ kind: "ok", text: "Signed in via API (password = email)." });
    if (addCloseOnSuccessRef.current) {
      closeAuthDialog();
    }
  }

  async function signInAsImpersonatedSeedUser() {
    if (!impersonateTargetEmail.includes("@")) {
      setAuthMessage({ kind: "err", text: "Enter an email (password = email for seeded users)." });
      return;
    }
    await impersonateLogin(impersonateTargetEmail);
  }

  function addBearerAccount(event: FormEvent) {
    event.preventDefault();
    if (!manualBearer.trim()) {
      setAuthMessage({ kind: "err", text: "Bearer token is required." });
      return;
    }
    addManualAccount({
      bearerToken: manualBearer.trim(),
    });
    setManualBearer("");
    setAuthMessage({ kind: "ok", text: "Bearer account added and activated." });
    if (addCloseOnSuccessRef.current) {
      closeAuthDialog();
    }
  }

  return (
    <>
      <div className="flex items-center justify-between gap-4">
        <div className="min-w-0 text-sm text-ink-muted">Session & workspace</div>
        <div className="flex shrink-0 items-center gap-2">
          <Button type="button" variant="outline" size="sm" onClick={() => setConfigOpen(true)}>
            Config
          </Button>
          <DropdownMenu modal={false} open={accountMenuOpen} onOpenChange={setAccountMenuOpen}>
            <DropdownMenuTrigger asChild>
              <Button
                type="button"
                variant="default"
                size="sm"
                className="max-w-[min(100%,20rem)] gap-1.5"
              >
                <span className="truncate">{sessionButtonContent}</span>
              </Button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="max-w-[min(24rem,calc(100vw-1.5rem))]">
              <DropdownMenuItem
                onSelect={() => {
                  switchToAccount("anonymous");
                }}
                className={
                  activeAccountId === "anonymous"
                    ? "bg-mint-100 text-mint-900 shadow-sm data-highlighted:bg-mint-200/90 data-highlighted:text-mint-900"
                    : undefined
                }
              >
                <SessionChip dim>Anonymous</SessionChip>
              </DropdownMenuItem>
              {savedAccounts.length > 0 ? <DropdownMenuSeparator /> : null}
              {savedAccounts.map((account) => {
                const accountLabel = account.userEmail || account.userId || account.id;
                const isActive = activeAccountId === account.id;
                const hasNoOrg = isActive && !organizationId.trim();
                const noOrgClass = hasNoOrg
                  ? "bg-mint-100/90 text-mint-900 shadow-sm data-[highlighted]:bg-mint-200/80"
                  : undefined;
                const accountOrgState = accountOrgStateById[account.id] ?? "idle";
                const accountOrgError = accountOrgErrorById[account.id] ?? "";
                const fetchedRows = accountOrgsById[account.id] ?? [];
                const fallbackOid = account.organizationId.trim();
                const fallbackOrgLabel =
                  fallbackOid
                    ? (orgNameById[fallbackOid] || account.organizationName?.trim() || fallbackOid)
                    : "";
                const accountOrgOptions =
                  fetchedRows.length > 0
                    ? fetchedRows
                    : fallbackOid
                      ? [{ id: fallbackOid, name: fallbackOrgLabel, isAdministrator: false }]
                      : [];
                const inactiveOid = account.organizationId.trim();
                const inactiveOrgLabel =
                  !isActive && inactiveOid
                    ? (orgNameById[inactiveOid] || account.organizationName?.trim() || "")
                    : "";
                return (
                  <Fragment key={account.id}>
                    <DropdownMenuLabel className="flex min-w-0 items-center justify-between gap-3 pt-1 pb-0.5 px-1">
                      <span className="min-w-0 truncate text-sm font-medium text-ink-secondary/75">{accountLabel}</span>
                      <button
                        type="button"
                        aria-label={`Remove ${accountLabel}`}
                        className="inline-flex size-3.5 shrink-0 items-center justify-center rounded-full bg-foreground/20 text-foreground/80 opacity-90 transition-[opacity,background-color] hover:opacity-100 hover:bg-foreground/35 focus:outline-none focus-visible:ring-2 focus-visible:ring-ring/50"
                        onClick={(event) => {
                          event.preventDefault();
                          event.stopPropagation();
                          removeSavedAccount(account.id);
                        }}
                      >
                        <span className="pb-px text-[9px] font-extrabold leading-none" aria-hidden>
                          −
                        </span>
                      </button>
                    </DropdownMenuLabel>
                    <DropdownMenuItem
                      onSelect={() => {
                        switchToAccount(account.id);
                        setOrganizationId("");
                      }}
                      className={noOrgClass}
                    >
                      <SessionChip dim>No org</SessionChip>
                    </DropdownMenuItem>
                    {accountOrgState === "loading" ? (
                      <DropdownMenuItem className="text-ink-muted" disabled>
                        Loading orgs…
                      </DropdownMenuItem>
                    ) : null}
                    {accountOrgState === "err" ? (
                      <DropdownMenuItem className="flex-wrap py-2.5 text-sm leading-snug text-red-700" disabled>
                        {accountOrgError}
                      </DropdownMenuItem>
                    ) : null}
                    {accountOrgState === "ok"
                      ? accountOrgOptions.map((org) => {
                          const orgSelected = isActive && organizationId.trim() === org.id;
                          return (
                            <DropdownMenuItem
                              key={org.id}
                              onSelect={() => {
                                switchToAccount(account.id);
                                setOrganizationId(org.id, org.name);
                              }}
                              className={
                                orgSelected
                                  ? "bg-mint-100 text-mint-900 shadow-sm data-highlighted:bg-mint-200/90 data-highlighted:text-mint-900"
                                  : undefined
                              }
                            >
                              <span className="min-w-0 truncate">
                                {org.name}
                                {org.isAdministrator ? " (Admin)" : ""}
                              </span>
                            </DropdownMenuItem>
                          );
                        })
                      : null}
                    {!isActive && inactiveOid && accountOrgState !== "ok" ? (
                      <DropdownMenuItem
                        onSelect={() => {
                          switchToAccount(account.id);
                          setOrganizationId(
                            inactiveOid,
                            orgNameById[inactiveOid] || account.organizationName?.trim() || "",
                          );
                        }}
                      >
                        <span
                          className={
                            inactiveOrgLabel
                              ? "min-w-0 max-w-full truncate"
                              : "min-w-0 max-w-full truncate font-mono text-sm"
                          }
                          title={inactiveOrgLabel || inactiveOid}
                        >
                          {inactiveOrgLabel
                            ? inactiveOrgLabel
                            : inactiveOid.length > 14
                              ? `${inactiveOid.slice(0, 12)}…`
                              : inactiveOid}
                        </span>
                        <span className="sr-only"> (saved org)</span>
                      </DropdownMenuItem>
                    ) : null}
                  </Fragment>
                );
              })}
              <DropdownMenuSeparator />
              <DropdownMenuItem
                onSelect={() => {
                  openAuthDialog();
                }}
              >
                Authenticate
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
        </div>
      </div>

      <Dialog open={configOpen} onOpenChange={setConfigOpen}>
        <DialogContent className="max-h-[92vh] max-w-xl overflow-y-auto sm:max-w-xl">
          <DialogHeader>
            <DialogTitle>Workspace config</DialogTitle>
          </DialogHeader>
          <div className="space-y-4">
            <label className="flex cursor-pointer items-center gap-3">
              <input
                type="checkbox"
                className="size-4 rounded border-border-strong text-primary focus:ring-accent"
                checked={useProxy}
                onChange={(e) => setUseProxy(e.target.checked)}
              />
              <span className="text-sm font-medium text-ink-secondary">
                Use Vite proxy (<code className="rounded bg-mint-100 px-1 text-xs">/api</code>)
              </span>
            </label>
            <div className="space-y-1">
              <label className="text-sm font-medium text-ink-secondary">API base URL (direct mode)</label>
              <WbInput
                value={apiBaseUrl}
                disabled={useProxy}
                onChange={(e) => setApiBaseUrl(e.target.value)}
                placeholder="http://127.0.0.1:8080"
              />
            </div>
            <div className="space-y-1">
              <label className="text-sm font-medium text-ink-secondary">Raw headers (global)</label>
              <WbTextarea
                className="font-mono text-xs"
                rows={7}
                value={rawHeaders}
                onChange={(e) => setRawHeaders(e.target.value)}
                placeholder={"X-Debug: true\nX-Request-Id: test-123\n# comment"}
                spellCheck={false}
              />
            </div>
          </div>
        </DialogContent>
      </Dialog>

      <Dialog
        open={authDialogOpen}
        onOpenChange={(open) => {
          if (!open) {
            closeAuthDialog();
          }
        }}
      >
        <DialogContent
          className="flex max-h-[92vh] w-full max-w-2xl flex-col gap-0 overflow-hidden p-0 sm:max-w-2xl"
          showCloseButton={false}
          aria-labelledby="add-account-title"
        >
          <Tabs defaultValue="impersonate" className="flex min-h-0 flex-col gap-0">
            <div className="flex shrink-0 flex-col gap-3 border-b border-border/60 px-5 pt-5 pb-3 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
              <DialogTitle id="add-account-title" className="text-lg font-semibold text-ink">
                Add account
              </DialogTitle>
                <TabsList className="grid w-full min-w-0 grid-cols-2 gap-0.5 p-0.5 sm:grid-cols-4 sm:gap-0.5 sm:max-w-[min(100%,24rem)] sm:shrink-0">
                  <TabsTrigger value="impersonate" className="min-w-0 text-xs sm:text-sm">
                    Impersonate
                  </TabsTrigger>
                  <TabsTrigger
                    value="password"
                    className="min-w-0 text-xs sm:text-sm"
                    disabled={passwordTabDisabled}
                  >
                    Password
                  </TabsTrigger>
                  <TabsTrigger value="otp" className="min-w-0 text-xs sm:text-sm">
                    OTP
                  </TabsTrigger>
                  <TabsTrigger value="bearer" className="min-w-0 text-xs sm:text-sm">
                    Bearer
                  </TabsTrigger>
                </TabsList>
              </div>
              <div className="min-h-0 max-h-[min(70vh,calc(92vh-9rem))] overflow-y-auto px-5 py-4">
                <div className="flex flex-col">
                  {authMessage ? (
                    <div
                      className={
                        authMessage.kind === "ok"
                          ? "mb-4 rounded border border-mint-300 bg-mint-100 px-3 py-2 text-sm text-mint-900"
                          : "mb-4 rounded border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-900"
                      }
                    >
                      {authMessage.text}
                    </div>
                  ) : null}
                  <div className="flex w-full flex-col">
                    <TabsContent value="impersonate" className="mt-0 outline-none" tabIndex={-1}>
                      <div className="flex flex-col gap-3">
                        <label className="block space-y-1.5" htmlFor="impersonate-email">
                          <span className="text-xs text-ink-secondary">Account email</span>
                          <WorkbenchSeedEmailCombobox
                            id="impersonate-email"
                            value={impersonateEmail}
                            onChange={setImpersonateEmail}
                            onPickAccount={(email) => {
                              void impersonateLogin(email);
                            }}
                            disabled={busy !== null}
                          />
                          <span className="text-[11px] text-ink-muted">
                            Not in the list? Type the full email.
                          </span>
                        </label>
                        <Button
                          type="button"
                          size="sm"
                          className="w-fit"
                          onClick={() => void signInAsImpersonatedSeedUser()}
                          disabled={busy !== null || !impersonateReady}
                        >
                          {busy === "imp" ? "Signing in…" : "Sign in"}
                        </Button>
                      </div>
                    </TabsContent>
                    <TabsContent value="password" className="mt-0 outline-none" tabIndex={-1}>
                      <p className="text-xs font-medium text-ink-secondary">Sign with password</p>
                      {passwordTabDisabled ? (
                        <p className="mt-2 text-xs text-ink-muted">
                          Password signup and login are disabled. Set{" "}
                          <code className="text-[11px]">INTERNAL__AUTH__SIGNUP_ENABLED</code> and/or{" "}
                          <code className="text-[11px]">INTERNAL__AUTH__PASSWORD_LOGIN_ENABLED</code>{" "}
                          in the API <code className="text-[11px]">.env</code>, then restart the workbench.
                          Use the OTP tab to sign in.
                        </p>
                      ) : null}
                      <div className="mt-3 flex flex-col justify-between flex-1">
                        <div className="space-y-3">
                          <WbInput
                            type="email"
                            value={authEmail}
                            onChange={(e) => setAuthEmail(e.target.value)}
                            placeholder="email@example.com"
                            required
                            disabled={passwordTabDisabled}
                          />
                          <WbInput
                            type="password"
                            value={authPassword}
                            onChange={(e) => setAuthPassword(e.target.value)}
                            placeholder="Password"
                            required
                            disabled={passwordTabDisabled}
                          />
                        </div>
                        <div className="flex flex-wrap items-center gap-2 pt-1">
                          <Button
                            type="button"
                            size="sm"
                            onClick={() => void signIn()}
                            disabled={!passwordLoginEnabled || busy !== null || !passwordAuthReady}
                          >
                            {busy === "in" ? "Signing in..." : "Sign in"}
                          </Button>
                          <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            onClick={() => void signUp()}
                            disabled={!passwordSignupEnabled || busy !== null || !passwordAuthReady}
                          >
                            {busy === "up" ? "Signing up..." : "Sign up"}
                          </Button>
                        </div>
                      </div>
                    </TabsContent>
                    <TabsContent value="otp" className="mt-0 outline-none" tabIndex={-1}>
                      <div className="flex items-baseline justify-between gap-2">
                        <p className="text-xs font-medium text-ink-secondary">Sign with OTP</p>
                        {otpStage === "verify" ? (
                          <Button
                            type="button"
                            variant="link"
                            size="sm"
                            onClick={changeOtpEmail}
                            className="h-auto shrink-0 px-0 py-0 text-xs font-medium underline-offset-2"
                          >
                            Change email
                          </Button>
                        ) : null}
                      </div>
                      <div className="mt-3 flex flex-col justify-between flex-1">
                        <div className="space-y-3">
                          <div
                            className={
                              "flex w-full min-w-0 min-h-0 items-stretch overflow-hidden rounded-[min(var(--radius-md),10px)] border border-border bg-panel shadow-[0_1px_2px_rgb(15_31_26/0.03)] transition-[border-color,box-shadow] " +
                              "focus-within:border-accent focus-within:shadow-[0_0_0_3px_color-mix(in_srgb,var(--color-accent)_22%,transparent)]"
                            }
                          >
                            <input
                              className="min-h-0 min-w-0 flex-1 border-0 bg-transparent px-3 py-2 text-sm leading-[1.4] text-ink shadow-none outline-none ring-0 read-only:cursor-default read-only:text-ink-secondary placeholder:text-ink-muted focus:ring-0"
                              type="email"
                              readOnly={otpStage === "verify"}
                              value={otpStage === "verify" ? otpEmail : otpRequestEmail}
                              onChange={
                                otpStage === "request"
                                  ? (e) => setOtpRequestEmail(e.target.value)
                                  : undefined
                              }
                              placeholder="email@example.com"
                              autoComplete="email"
                              aria-label={
                                otpStage === "verify"
                                  ? "Email address for verification code"
                                  : undefined
                              }
                            />
                            <Button
                              type="button"
                              variant="secondary"
                              size="sm"
                              onClick={() =>
                                void sendOtpCode(otpStage === "verify" ? otpEmail : undefined)
                              }
                              disabled={otpComboSendDisabled}
                              className="h-auto min-h-0 shrink-0 self-stretch rounded-none border-0 border-l border-border px-3 py-0 text-xs shadow-none sm:text-[0.8125rem]"
                            >
                              {otpSendButtonLabel}
                            </Button>
                          </div>
                          <WbInput
                            ref={otpCodeRef}
                            inputMode="numeric"
                            autoComplete="one-time-code"
                            value={otpCode}
                            onChange={(e) => setOtpCode(e.target.value)}
                            placeholder="6-digit code"
                          />
                        </div>
                        <div className="flex flex-wrap items-center gap-2 pt-1">
                          <Button
                            type="button"
                            size="sm"
                            onClick={() => void verifyOtpCode()}
                            disabled={busy !== null || !otpVerifyReady}
                          >
                            {busy === "otpVerify" ? "Verifying..." : "Verify"}
                          </Button>
                        </div>
                      </div>
                    </TabsContent>
                    <TabsContent value="bearer" className="mt-0 outline-none" tabIndex={-1}>
                      <form className="flex flex-col gap-2" onSubmit={addBearerAccount}>
                        <p className="text-xs font-medium text-ink-secondary">Impersonate with Bearer token</p>
                        <WbTextarea
                          className="flex-1 resize-y font-mono text-xs"
                          rows={4}
                          value={manualBearer}
                          onChange={(e) => setManualBearer(e.target.value)}
                          placeholder="Paste bearer token"
                          aria-label="Bearer token"
                          required
                        />
                        <Button type="submit" size="sm" className="w-fit" disabled={!bearerSubmitReady}>
                          Add bearer account
                        </Button>
                      </form>
                    </TabsContent>
                  </div>
                </div>
              </div>
              <div className="flex shrink-0 items-center justify-between gap-4 border-t border-border/60 px-5 py-3">
                <label htmlFor="add-account-close-on-success" className="flex cursor-pointer items-center gap-2.5 text-sm text-ink-secondary">
                  <input
                    id="add-account-close-on-success"
                    type="checkbox"
                    className="size-4 rounded border-border-strong text-primary focus:ring-accent"
                    checked={addCloseOnSuccess}
                    onChange={(e) => setAddCloseOnSuccess(e.target.checked)}
                  />
                  Close on success
                </label>
                <Button type="button" variant="outline" size="sm" onClick={() => closeAuthDialog()}>
                  Close
                </Button>
              </div>
          </Tabs>
        </DialogContent>
      </Dialog>
    </>
  );
}
