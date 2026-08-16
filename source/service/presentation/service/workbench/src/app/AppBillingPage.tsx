import { useCallback, useEffect, useMemo, useState } from "react";
import { useSearchParams } from "react-router-dom";

import { Badge } from "@/components/ui/badge";
import { AsyncFeedback } from "@/components/workbench/AsyncFeedback";
import { Callout } from "@/components/workbench/Callout";
import { DataTable } from "@/components/workbench/DataTable";
import { GuidedPageIntro } from "@/components/workbench/GuidedPageIntro";
import { GuidedSection } from "@/components/workbench/GuidedSection";
import { KeyValueGrid } from "@/components/workbench/KeyValueGrid";
import { RefreshButton } from "@/components/workbench/RefreshButton";
import { SessionGate } from "@/components/workbench/SessionGate";
import { WbButton } from "@/components/workbench/WbButton";
import { apiErrorMessage, apiFetch } from "@/lib/api";
import {
  BILLING_FEATURES,
  BILLING_FEATURE_LABELS,
  formatLimit,
  formatPlanPrice,
  isCurrentPlan,
  isPaidPlan,
  isOverQuota,
  parseBillingEntitlements,
  parseBillingPlans,
  parseBillingRedirectUrl,
  parseBillingSubscription,
  type BillingEntitlements,
  type BillingPlan,
  type BillingSubscription,
} from "@/lib/billing";
import { useAsyncList } from "@/lib/useAsyncList";
import { useWorkbenchSession } from "@/lib/useWorkbenchSession";

function formatPeriod(iso: string | null): string {
  if (!iso) {
    return "—";
  }
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) {
    return iso;
  }
  return d.toLocaleDateString();
}

export function AppBillingPage() {
  const { useProxy, apiBaseUrl, bearerToken, organizationId, signedIn, orgReady } =
    useWorkbenchSession();
  const [params, setParams] = useSearchParams();
  const checkoutReturn = params.get("checkout");

  const canLoad = signedIn && orgReady;
  const env = { useProxy, apiBaseUrl, bearerToken, organizationId };

  const [entitlements, setEntitlements] = useState<BillingEntitlements | null>(null);
  const [subscription, setSubscription] = useState<BillingSubscription | null>(null);
  const [isOwner, setIsOwner] = useState(false);
  const [billingOff, setBillingOff] = useState(false);
  const [snapError, setSnapError] = useState<string | null>(null);
  const [snapLoading, setSnapLoading] = useState(false);

  const [actionBusy, setActionBusy] = useState<string | null>(null);
  const [actionMsg, setActionMsg] = useState<string | null>(null);

  const loadPlans = useCallback(async (): Promise<BillingPlan[]> => {
    const res = await apiFetch({
      useProxy,
      apiBaseUrl,
      method: "GET",
      path: "/v1/billing/plans",
      bearerToken,
      withOrgHeader: false,
    });
    if (!res.ok) {
      if (res.status === 404) {
        setBillingOff(true);
        return [];
      }
      throw new Error(apiErrorMessage(res));
    }
    setBillingOff(false);
    return parseBillingPlans(res.json);
  }, [useProxy, apiBaseUrl, bearerToken]);

  const { items: plans, status, error, refresh, loading } = useAsyncList({
    enabled: signedIn,
    load: loadPlans,
  });

  const loadSnapshot = useCallback(async (): Promise<string | null> => {
    if (!canLoad) {
      setEntitlements(null);
      setSubscription(null);
      setIsOwner(false);
      setSnapError(null);
      return null;
    }
    setSnapLoading(true);
    setSnapError(null);
    const entRes = await apiFetch({
      ...env,
      method: "GET",
      path: "/v1/billing/entitlements",
      withOrgHeader: true,
    });
    if (!entRes.ok) {
      setEntitlements(null);
      setSubscription(null);
      setIsOwner(false);
      if (entRes.status === 404) {
        setBillingOff(true);
        setSnapError(null);
      } else {
        setSnapError(apiErrorMessage(entRes));
      }
      setSnapLoading(false);
      return null;
    }
    setBillingOff(false);
    const nextEntitlements = parseBillingEntitlements(entRes.json);
    setEntitlements(nextEntitlements);

    const subRes = await apiFetch({
      ...env,
      method: "GET",
      path: "/v1/billing/subscription",
      withOrgHeader: true,
    });
    let nextSubscription: BillingSubscription | null = null;
    if (subRes.status === 403) {
      setIsOwner(false);
      setSubscription(null);
    } else if (!subRes.ok) {
      setIsOwner(false);
      setSubscription(null);
      if (subRes.status !== 404) {
        setSnapError(apiErrorMessage(subRes));
      }
    } else {
      setIsOwner(true);
      nextSubscription = parseBillingSubscription(subRes.json);
      setSubscription(nextSubscription);
    }
    setSnapLoading(false);
    return nextSubscription?.planCode ?? nextEntitlements?.package.code ?? null;
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [canLoad, useProxy, apiBaseUrl, bearerToken, organizationId]);

  useEffect(() => {
    void loadSnapshot();
  }, [loadSnapshot]);

  useEffect(() => {
    if (checkoutReturn !== "success" || !canLoad) {
      return;
    }
    let cancelled = false;
    let timeoutId = 0;
    const delays = [800, 1500, 1500, 2000];
    const run = async (i: number) => {
      if (cancelled || i >= delays.length) {
        return;
      }
      const billedCode = await loadSnapshot();
      if (cancelled || (billedCode && billedCode !== "free")) {
        return;
      }
      timeoutId = window.setTimeout(() => {
        void run(i + 1);
      }, delays[i]);
    };
    void run(0);
    return () => {
      cancelled = true;
      window.clearTimeout(timeoutId);
    };
  }, [checkoutReturn, canLoad, loadSnapshot]);

  async function refreshAll() {
    await Promise.all([refresh(), loadSnapshot()]);
  }

  async function startCheckout(plan: BillingPlan) {
    if (!canLoad) {
      return;
    }
    const key = `${plan.code}:${plan.interval}`;
    setActionBusy(key);
    setActionMsg(null);
    const res = await apiFetch({
      ...env,
      method: "POST",
      path: "/v1/billing/checkout",
      withOrgHeader: true,
      body: { plan_code: plan.code, interval: plan.interval },
    });
    setActionBusy(null);
    if (!res.ok) {
      if (res.status === 409) {
        setActionMsg("This organization already has a paid subscription. Use Manage billing.");
        return;
      }
      if (res.status === 403) {
        setActionMsg("Only the organization owner can start Checkout.");
        return;
      }
      setActionMsg(apiErrorMessage(res));
      return;
    }
    const url = parseBillingRedirectUrl(res.json, "checkout_url");
    if (!url) {
      setActionMsg("Checkout did not return a URL.");
      return;
    }
    window.location.assign(url);
  }

  async function startPortal() {
    if (!canLoad) {
      return;
    }
    setActionBusy("portal");
    setActionMsg(null);
    const res = await apiFetch({
      ...env,
      method: "POST",
      path: "/v1/billing/portal",
      withOrgHeader: true,
    });
    setActionBusy(null);
    if (!res.ok) {
      if (res.status === 403) {
        setActionMsg("Only the organization owner can open the billing portal.");
        return;
      }
      setActionMsg(apiErrorMessage(res));
      return;
    }
    const url = parseBillingRedirectUrl(res.json, "portal_url");
    if (!url) {
      setActionMsg("Portal did not return a URL.");
      return;
    }
    window.location.assign(url);
  }

  const billed = useMemo(() => {
    if (subscription) {
      const match = plans.find(
        (plan) => plan.code === subscription.planCode && plan.interval === subscription.interval,
      );
      return {
        code: subscription.planCode,
        interval: subscription.interval,
        name: match?.name ?? subscription.planCode,
        status: subscription.status,
      };
    }
    if (!entitlements) {
      return null;
    }
    return {
      code: entitlements.package.code,
      interval: entitlements.package.interval,
      name: entitlements.package.name,
      status: entitlements.status,
    };
  }, [subscription, entitlements, plans]);

  const usageRows = useMemo(() => {
    if (!entitlements) {
      return [];
    }
    return BILLING_FEATURES.map((feature) => {
      const entry = entitlements.values[feature] ?? { limit: null, current: null };
      const currentLabel =
        feature === "threads_per_ticket" || entry.current === null ? "—" : String(entry.current);
      return {
        feature,
        label: BILLING_FEATURE_LABELS[feature],
        current: currentLabel,
        limit: formatLimit(entry.limit),
      };
    });
  }, [entitlements]);

  const overQuota = useMemo(() => isOverQuota(entitlements), [entitlements]);

  return (
    <div className="wb-stack">
      <GuidedPageIntro
        title="Billing"
        description="Current package and usage for this organization. Owners can start Stripe Checkout or open the Customer Portal."
        actions={
          <RefreshButton
            loading={loading || snapLoading}
            disabled={!signedIn}
            onClick={() => void refreshAll()}
          />
        }
      />

      {!signedIn ? <SessionGate requirement="bearer" /> : null}
      {signedIn && !orgReady ? <SessionGate requirement="org" /> : null}

      {checkoutReturn === "success" ? (
        <Callout tone="success" title="Checkout complete">
          Stripe finished. Usage updates after the webhook lands — refresh if the package still looks like Free.
          <WbButton
            type="button"
            size="sm"
            className="mt-3"
            onClick={() => {
              params.delete("checkout");
              setParams(params, { replace: true });
            }}
          >
            Dismiss
          </WbButton>
        </Callout>
      ) : null}
      {checkoutReturn === "cancel" ? (
        <Callout tone="warning" title="Checkout canceled">
          No charge was made. You can pick a plan again below.
          <WbButton
            type="button"
            size="sm"
            className="mt-3"
            onClick={() => {
              params.delete("checkout");
              setParams(params, { replace: true });
            }}
          >
            Dismiss
          </WbButton>
        </Callout>
      ) : null}

      {billingOff ? (
        <Callout tone="info" title="Billing is off">
          The API is running with <code>INTERNAL__BILLING__ENABLED=false</code>. Plans, Checkout, and
          Portal are unregistered until that flag is true.
        </Callout>
      ) : null}

      {snapError ? (
        <Callout tone="warning" title="Could not load entitlements">
          {snapError}
        </Callout>
      ) : null}

      {overQuota ? (
        <Callout tone="warning" title="Over quota">
          This organization is over a plan limit. Creates and jobs stay paused until you delete down
          to the cap or upgrade. Reads and deletes still work.
        </Callout>
      ) : null}

      {canLoad && billed ? (
        <GuidedSection
          title="Current package"
          description={`${billed.name} · ${billed.interval} · ${billed.status}`}
          divided
        >
          <KeyValueGrid
            rows={[
              { label: "Code", value: <span className="font-mono text-sm">{billed.code}</span> },
              { label: "Status", value: billed.status },
              ...(subscription
                ? [
                    { label: "Seats billed", value: String(subscription.seats) },
                    {
                      label: "Period",
                      value: `${formatPeriod(subscription.currentPeriodStart)} – ${formatPeriod(subscription.currentPeriodEnd)}`,
                    },
                    {
                      label: "Cancel at period end",
                      value: subscription.cancelAtPeriodEnd ? "Yes" : "No",
                    },
                  ]
                : []),
            ]}
          />
          {!isOwner ? (
            <p className="text-sm text-ink-muted">Only the organization owner can change the plan.</p>
          ) : (
            <WbButton
              type="button"
              disabled={actionBusy === "portal"}
              onClick={() => void startPortal()}
            >
              {actionBusy === "portal" ? "Opening…" : "Manage billing"}
            </WbButton>
          )}
        </GuidedSection>
      ) : null}

      {canLoad && usageRows.length > 0 ? (
        <GuidedSection title="Usage" divided>
          <DataTable>
            <thead>
              <tr>
                <th>Feature</th>
                <th>Used</th>
                <th>Limit</th>
              </tr>
            </thead>
            <tbody>
              {usageRows.map((row) => (
                <tr key={row.feature}>
                  <td>{row.label}</td>
                  <td className="tabular-nums">{row.current}</td>
                  <td className="tabular-nums">{row.limit}</td>
                </tr>
              ))}
            </tbody>
          </DataTable>
        </GuidedSection>
      ) : null}

      <GuidedSection
        title="Plans"
        description="Public catalog. Checkout needs a price_rid on the plan row and an organization owner."
      >
        <AsyncFeedback
          canLoad={signedIn}
          status={status}
          error={error}
          gate={<SessionGate requirement="bearer" />}
          empty={status === "ok" && plans.length === 0 && !billingOff ? <p>No public plans.</p> : null}
        />
        {signedIn && plans.length > 0 ? (
          <DataTable>
            <thead>
              <tr>
                <th>Plan</th>
                <th>Price</th>
                <th>Mode</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {plans.map((plan) => {
                const current = isCurrentPlan(plan, entitlements, subscription);
                const key = `${plan.code}:${plan.interval}`;
                return (
                  <tr key={key} className={current ? "bg-mint-50/80" : undefined}>
                    <td>
                      <div className="flex items-center gap-2">
                        <span className="font-medium">{plan.name}</span>
                        {current ? <Badge variant="secondary">Current</Badge> : null}
                      </div>
                      <div className="text-xs text-ink-muted">
                        {plan.code} · {plan.interval}
                      </div>
                    </td>
                    <td>{formatPlanPrice(plan)}</td>
                    <td className="text-ink-muted">{plan.billingMode.replace("_", " ")}</td>
                    <td className="text-right">
                      {current ? null : isPaidPlan(plan) && isOwner ? (
                        <WbButton
                          type="button"
                          size="sm"
                          variant="primary"
                          disabled={actionBusy === key}
                          onClick={() => void startCheckout(plan)}
                        >
                          {actionBusy === key ? "Redirecting…" : "Upgrade"}
                        </WbButton>
                      ) : null}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </DataTable>
        ) : null}
        {actionMsg ? <p className="text-sm text-ink-secondary">{actionMsg}</p> : null}
      </GuidedSection>
    </div>
  );
}
