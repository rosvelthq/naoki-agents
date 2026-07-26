/**
 * slack_integrations
 *
 * One row per organization. Holds the incoming-webhook credential obtained
 * through Slack OAuth v2 (scope `incoming-webhook`): each org connects its own
 * Slack workspace and picks a channel, and Slack returns a webhook URL bound to
 * that channel. Outbound ticket notifications POST to this webhook.
 *
 * The webhook URL is a secret (anyone holding it can post to the channel); it
 * is never returned by any endpoint and must stay out of logs.
 */
-- TODO(security): move webhook_url to envelope encryption (pgsodium or app KMS).
CREATE TABLE slack_integrations (
    "id"
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    "organization_id"
        UUID NOT NULL
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    "team_id"
        TEXT NOT NULL,
    "team_name"
        TEXT NOT NULL
        DEFAULT '',
    "channel_id"
        TEXT NOT NULL,
    "channel_name"
        TEXT NOT NULL
        DEFAULT '',
    "webhook_url"
        TEXT NOT NULL,
    "configured_by"
        UUID NULL
        REFERENCES idn_accounts (id)
        ON DELETE SET NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    UNIQUE ("organization_id")
);

ALTER TABLE slack_integrations ENABLE ROW LEVEL SECURITY;
