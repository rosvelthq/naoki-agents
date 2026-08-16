/** Types + parsers for `/v1/billing/*`. Mirrors handlers/billing DTOs (snake_case JSON). */

export const BILLING_FEATURES = [
  "seats",
  "projects",
  "repositories",
  "tickets",
  "threads_per_ticket",
  "mcp_servers",
] as const;

export type BillingFeature = (typeof BILLING_FEATURES)[number];

export const BILLING_FEATURE_LABELS: Record<BillingFeature, string> = {
  seats: "Seats",
  projects: "Projects",
  repositories: "Repositories",
  tickets: "Tickets",
  threads_per_ticket: "Threads per ticket",
  mcp_servers: "MCP servers",
};

export type BillingPlan = {
  code: string;
  interval: string;
  billingMode: string;
  name: string;
  description: string;
  unitAmountCents: number;
  currency: string;
  limits: Record<string, number | null>;
};

export type BillingEntitlementValue = {
  limit: number | null;
  current: number | null;
};

export type BillingEntitlements = {
  package: { code: string; interval: string; name: string };
  status: string;
  values: Record<string, BillingEntitlementValue>;
};

export type BillingSubscription = {
  planCode: string;
  interval: string;
  status: string;
  seats: number;
  currentPeriodStart: string | null;
  currentPeriodEnd: string | null;
  cancelAtPeriodEnd: boolean;
};

function asString(v: unknown): string {
  return typeof v === "string" ? v : "";
}

function asNumber(v: unknown): number {
  return typeof v === "number" && Number.isFinite(v) ? v : 0;
}

function asNullableNumber(v: unknown): number | null {
  if (v === null || v === undefined) {
    return null;
  }
  return typeof v === "number" && Number.isFinite(v) ? v : null;
}

function parseLimits(raw: unknown): Record<string, number | null> {
  if (!raw || typeof raw !== "object") {
    return {};
  }
  const out: Record<string, number | null> = {};
  for (const [key, val] of Object.entries(raw as Record<string, unknown>)) {
    out[key] = asNullableNumber(val);
  }
  return out;
}

export function parseBillingPlans(json: unknown): BillingPlan[] {
  if (!json || typeof json !== "object") {
    return [];
  }
  const plans = (json as Record<string, unknown>).plans;
  if (!Array.isArray(plans)) {
    return [];
  }
  const out: BillingPlan[] = [];
  for (const raw of plans) {
    if (!raw || typeof raw !== "object") {
      continue;
    }
    const p = raw as Record<string, unknown>;
    const code = asString(p.code);
    if (!code) {
      continue;
    }
    out.push({
      code,
      interval: asString(p.interval),
      billingMode: asString(p.billing_mode),
      name: asString(p.name),
      description: asString(p.description),
      unitAmountCents: asNumber(p.unit_amount_cents),
      currency: asString(p.currency) || "usd",
      limits: parseLimits(p.limits),
    });
  }
  return out;
}

export function parseBillingEntitlements(json: unknown): BillingEntitlements | null {
  if (!json || typeof json !== "object") {
    return null;
  }
  const o = json as Record<string, unknown>;
  const pkg = o.package;
  if (!pkg || typeof pkg !== "object") {
    return null;
  }
  const p = pkg as Record<string, unknown>;
  const code = asString(p.code);
  if (!code) {
    return null;
  }
  const valuesRaw = o.values;
  const values: Record<string, BillingEntitlementValue> = {};
  if (valuesRaw && typeof valuesRaw === "object") {
    for (const [key, val] of Object.entries(valuesRaw as Record<string, unknown>)) {
      if (!val || typeof val !== "object") {
        continue;
      }
      const entry = val as Record<string, unknown>;
      values[key] = {
        limit: asNullableNumber(entry.limit),
        current: asNullableNumber(entry.current),
      };
    }
  }
  return {
    package: {
      code,
      interval: asString(p.interval),
      name: asString(p.name),
    },
    status: asString(o.status),
    values,
  };
}

export function parseBillingSubscription(json: unknown): BillingSubscription | null {
  if (!json || typeof json !== "object") {
    return null;
  }
  const o = json as Record<string, unknown>;
  const planCode = asString(o.plan_code);
  if (!planCode) {
    return null;
  }
  return {
    planCode,
    interval: asString(o.interval),
    status: asString(o.status),
    seats: asNumber(o.seats),
    currentPeriodStart: typeof o.current_period_start === "string" ? o.current_period_start : null,
    currentPeriodEnd: typeof o.current_period_end === "string" ? o.current_period_end : null,
    cancelAtPeriodEnd: o.cancel_at_period_end === true,
  };
}

export function parseBillingRedirectUrl(json: unknown, key: "checkout_url" | "portal_url"): string | null {
  if (!json || typeof json !== "object") {
    return null;
  }
  const url = (json as Record<string, unknown>)[key];
  return typeof url === "string" && url.trim() !== "" ? url : null;
}

export function formatPlanPrice(plan: BillingPlan): string {
  if (plan.code === "free" || plan.unitAmountCents <= 0) {
    return "Free";
  }
  const amount = plan.unitAmountCents / 100;
  let formatted: string;
  try {
    formatted = new Intl.NumberFormat(undefined, {
      style: "currency",
      currency: plan.currency.toUpperCase(),
    }).format(amount);
  } catch {
    formatted = `${amount.toFixed(2)} ${plan.currency}`;
  }
  return `${formatted} / ${plan.interval}`;
}

export function formatLimit(value: number | null): string {
  if (value === null) {
    return "Unlimited";
  }
  return String(value);
}

export function isPaidPlan(plan: BillingPlan): boolean {
  return plan.code !== "free";
}

export function isCurrentPlan(
  plan: BillingPlan,
  entitlements: BillingEntitlements | null,
  subscription: BillingSubscription | null = null,
): boolean {
  if (subscription) {
    return plan.code === subscription.planCode && plan.interval === subscription.interval;
  }
  if (!entitlements) {
    return false;
  }
  return plan.code === entitlements.package.code && plan.interval === entitlements.package.interval;
}

export function isOverQuota(entitlements: BillingEntitlements | null): boolean {
  if (!entitlements) {
    return false;
  }
  for (const feature of BILLING_FEATURES) {
    if (feature === "threads_per_ticket") {
      continue;
    }
    const entry = entitlements.values[feature];
    if (!entry || entry.limit === null || entry.current === null) {
      continue;
    }
    if (entry.current > entry.limit) {
      return true;
    }
  }
  return false;
}
