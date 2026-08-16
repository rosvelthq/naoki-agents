import { describe, expect, it } from "vitest";

import {
  formatLimit,
  formatPlanPrice,
  isCurrentPlan,
  isPaidPlan,
  parseBillingEntitlements,
  parseBillingPlans,
  parseBillingRedirectUrl,
  parseBillingSubscription,
  isOverQuota,
  type BillingPlan,
} from "./billing";

const proMonth: BillingPlan = {
  code: "pro",
  interval: "month",
  billingMode: "per_seat",
  name: "Pro",
  description: "",
  unitAmountCents: 9900,
  currency: "usd",
  limits: { seats: 10 },
};

describe("parseBillingPlans", () => {
  it("reads public catalog rows and skips invalid entries", () => {
    const plans = parseBillingPlans({
      plans: [
        {
          code: "pro",
          interval: "month",
          billing_mode: "per_seat",
          name: "Pro",
          description: "Paid",
          unit_amount_cents: 9900,
          currency: "usd",
          limits: { seats: 10, projects: null },
        },
        { interval: "month" },
        null,
      ],
    });
    expect(plans).toHaveLength(1);
    expect(plans[0]).toEqual({
      code: "pro",
      interval: "month",
      billingMode: "per_seat",
      name: "Pro",
      description: "Paid",
      unitAmountCents: 9900,
      currency: "usd",
      limits: { seats: 10, projects: null },
    });
  });

  it("returns empty for missing payload", () => {
    expect(parseBillingPlans(null)).toEqual([]);
    expect(parseBillingPlans({})).toEqual([]);
  });
});

describe("parseBillingEntitlements", () => {
  it("reads package, status, and feature values", () => {
    const snap = parseBillingEntitlements({
      package: { code: "free", interval: "month", name: "Free" },
      status: "ACTIVE",
      values: {
        seats: { limit: 1, current: 1 },
        threads_per_ticket: { limit: 3, current: null },
      },
    });
    expect(snap).toEqual({
      package: { code: "free", interval: "month", name: "Free" },
      status: "ACTIVE",
      values: {
        seats: { limit: 1, current: 1 },
        threads_per_ticket: { limit: 3, current: null },
      },
    });
  });

  it("returns null without a package code", () => {
    expect(parseBillingEntitlements({ status: "ACTIVE" })).toBeNull();
  });
});

describe("parseBillingSubscription", () => {
  it("reads owner snapshot without remote ids", () => {
    const sub = parseBillingSubscription({
      plan_code: "pro",
      interval: "month",
      status: "ACTIVE",
      seats: 3,
      current_period_start: "2026-01-01T00:00:00Z",
      current_period_end: null,
      cancel_at_period_end: true,
    });
    expect(sub?.planCode).toBe("pro");
    expect(sub?.seats).toBe(3);
    expect(sub?.cancelAtPeriodEnd).toBe(true);
    expect(sub?.currentPeriodEnd).toBeNull();
  });
});

describe("parseBillingRedirectUrl", () => {
  it("extracts checkout and portal urls", () => {
    expect(parseBillingRedirectUrl({ checkout_url: "https://checkout.stripe.com/c" }, "checkout_url")).toBe(
      "https://checkout.stripe.com/c",
    );
    expect(parseBillingRedirectUrl({ portal_url: "https://billing.stripe.com/p" }, "portal_url")).toBe(
      "https://billing.stripe.com/p",
    );
    expect(parseBillingRedirectUrl({ checkout_url: "" }, "checkout_url")).toBeNull();
  });
});

describe("plan helpers", () => {
  it("labels free vs paid and current package", () => {
    expect(isPaidPlan({ ...proMonth, code: "free", unitAmountCents: 0 })).toBe(false);
    expect(isPaidPlan(proMonth)).toBe(true);
    expect(
      isCurrentPlan(proMonth, {
        package: { code: "pro", interval: "month", name: "Pro" },
        status: "ACTIVE",
        values: {},
      }),
    ).toBe(true);
    expect(
      isCurrentPlan(proMonth, {
        package: { code: "pro", interval: "year", name: "Pro" },
        status: "ACTIVE",
        values: {},
      }),
    ).toBe(false);
    expect(
      isCurrentPlan(
        proMonth,
        { package: { code: "free", interval: "month", name: "Free" }, status: "ACTIVE", values: {} },
        {
          planCode: "pro",
          interval: "month",
          status: "ACTIVE",
          seats: 1,
          currentPeriodStart: null,
          currentPeriodEnd: null,
          cancelAtPeriodEnd: false,
        },
      ),
    ).toBe(true);
  });

  it("formats prices and limits", () => {
    expect(formatPlanPrice({ ...proMonth, code: "free", unitAmountCents: 0 })).toBe("Free");
    expect(formatPlanPrice(proMonth)).toMatch(/\/ month$/);
    expect(formatLimit(null)).toBe("Unlimited");
    expect(formatLimit(10)).toBe("10");
  });
});

describe("isOverQuota", () => {
  it("is false at cap and for unlimited or missing current", () => {
    expect(
      isOverQuota({
        package: { code: "free", interval: "month", name: "Free" },
        status: "ACTIVE",
        values: {
          seats: { limit: 1, current: 1 },
          projects: { limit: null, current: 99 },
          threads_per_ticket: { limit: 1, current: 9 },
        },
      }),
    ).toBe(false);
  });

  it("is true when an org-level count exceeds a finite cap", () => {
    expect(
      isOverQuota({
        package: { code: "free", interval: "month", name: "Free" },
        status: "ACTIVE",
        values: { projects: { limit: 1, current: 2 } },
      }),
    ).toBe(true);
  });
});
