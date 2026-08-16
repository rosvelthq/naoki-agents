/**
 * Billing module (bil_)
 *
 * Catalog of packages (physical table name bil_plans), one subscription
 * row per organization, optional entitlement overrides, and Stripe
 * webhook event ids for idempotency. *_rid columns are Stripe RemoteIds,
 * not foreign keys to Naoki tables.
 *
 * Limits JSON uses the six features: seats, projects, repositories,
 * tickets, threads_per_ticket, mcp_servers. JSON null = unlimited;
 * integer 0 = zero.
 */

CREATE TABLE "bil_plans" (
    "id"
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    "code"
        TEXT NOT NULL,
    "interval"
        TEXT NOT NULL
        CHECK ("interval" IN ('month', 'year')),
    "billing_mode"
        TEXT NOT NULL
        CHECK ("billing_mode" IN ('flat', 'per_seat')),
    "name"
        TEXT NOT NULL,
    "description"
        TEXT NOT NULL
        DEFAULT '',
    "product_rid"
        TEXT NULL,
    "price_rid"
        TEXT NULL,
    "unit_amount_cents"
        INTEGER NOT NULL
        CHECK ("unit_amount_cents" >= 0),
    "currency"
        TEXT NOT NULL
        DEFAULT 'usd',
    "limits"
        JSONB NOT NULL,
    "is_public"
        BOOLEAN NOT NULL
        DEFAULT true,
    "active"
        BOOLEAN NOT NULL
        DEFAULT true,
    "sort"
        INTEGER NOT NULL
        DEFAULT 0,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now()
);

CREATE UNIQUE INDEX bil_plans_code_interval_active_uidx
ON "bil_plans" ("code", "interval")
WHERE "active";

CREATE UNIQUE INDEX bil_plans_price_rid_uidx
ON "bil_plans" ("price_rid")
WHERE "price_rid" IS NOT NULL;

CREATE INDEX bil_plans_catalog_idx
ON "bil_plans" ("is_public", "active", "sort");

ALTER TABLE "bil_plans" ENABLE ROW LEVEL SECURITY;

-- Default Free row only. Paid packages are inserted per environment by
-- operators (see docs/source/service/operations/billing.md). Do not seed
-- Pro/Scale/Enterprise here.
INSERT INTO "bil_plans" (
    "code", "interval", "billing_mode", "name", "description",
    "unit_amount_cents", "currency", "limits", "is_public", "active", "sort"
) VALUES
    (
        'free', 'month', 'flat', 'Free', 'Default package for every organization.',
        0, 'usd',
        '{"seats":1,"projects":1,"repositories":1,"tickets":50,"threads_per_ticket":3,"mcp_servers":2}'::jsonb,
        true, true, 10
    );

CREATE TABLE "bil_subscriptions" (
    "organization_id"
        UUID PRIMARY KEY
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    "plan_id"
        UUID NOT NULL
        REFERENCES "bil_plans" (id),
    "customer_rid"
        TEXT NULL,
    "subscription_rid"
        TEXT NULL,
    "status"
        TEXT NOT NULL
        CHECK ("status" IN (
            'TRIALING',
            'ACTIVE',
            'PAST_DUE',
            'INCOMPLETE',
            'PAUSED',
            'CANCELED'
        )),
    "seats"
        INTEGER NOT NULL
        DEFAULT 1
        CHECK ("seats" >= 1),
    "current_period_start"
        TIMESTAMPTZ NULL,
    "current_period_end"
        TIMESTAMPTZ NULL,
    "cancel_at_period_end"
        BOOLEAN NOT NULL
        DEFAULT false,
    "provider_created_at"
        TIMESTAMPTZ NULL,
    "synced_at"
        TIMESTAMPTZ NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now()
);

CREATE UNIQUE INDEX bil_subscriptions_customer_rid_uidx
ON "bil_subscriptions" ("customer_rid")
WHERE "customer_rid" IS NOT NULL;

CREATE UNIQUE INDEX bil_subscriptions_subscription_rid_uidx
ON "bil_subscriptions" ("subscription_rid")
WHERE "subscription_rid" IS NOT NULL;

ALTER TABLE "bil_subscriptions" ENABLE ROW LEVEL SECURITY;

INSERT INTO "bil_subscriptions" (
    "organization_id", "plan_id", "status", "seats"
)
SELECT
    o.id,
    p.id,
    'ACTIVE',
    1
FROM org_organizations o
CROSS JOIN "bil_plans" p
WHERE p.code = 'free'
  AND p.interval = 'month'
  AND p.active
ON CONFLICT ("organization_id") DO NOTHING;

CREATE TABLE "bil_entitlement_overrides" (
    "organization_id"
        UUID NOT NULL
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    "key"
        TEXT NOT NULL
        CHECK ("key" IN (
            'seats',
            'projects',
            'repositories',
            'tickets',
            'threads_per_ticket',
            'mcp_servers'
        )),
    "value"
        JSONB NOT NULL
        CHECK (
            jsonb_typeof("value") = 'null'
            OR (
                jsonb_typeof("value") = 'number'
                AND ("value")::numeric >= 0
                AND ("value")::numeric = trunc(("value")::numeric)
            )
        ),
    "reason"
        TEXT NOT NULL
        DEFAULT '',
    "created_by"
        UUID NULL
        REFERENCES idn_accounts (id)
        ON DELETE SET NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "key")
);

ALTER TABLE "bil_entitlement_overrides" ENABLE ROW LEVEL SECURITY;

CREATE TABLE "bil_webhook_events" (
    "event_rid"
        TEXT PRIMARY KEY,
    "type"
        TEXT NOT NULL,
    "provider_created_at"
        TIMESTAMPTZ NOT NULL,
    "processed_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now()
);

ALTER TABLE "bil_webhook_events" ENABLE ROW LEVEL SECURITY;
