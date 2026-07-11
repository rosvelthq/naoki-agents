/**
 * Interactive sessions (chat as ticket): kind discriminator, session lease state, RBAC.
 */

-- ---------------------------------------------------------------------------
-- tkt_tickets.kind
-- ---------------------------------------------------------------------------
ALTER TABLE tkt_tickets
  ADD COLUMN "kind" TEXT NOT NULL DEFAULT 'STANDARD'
    CHECK ("kind" IN ('STANDARD', 'INTERACTIVE'));

CREATE INDEX idx_tkt_tickets_org_kind_status
  ON tkt_tickets ("organization_id", "kind", "status");

-- ---------------------------------------------------------------------------
-- tkt_session_state (1:1 lease + turn counter for INTERACTIVE tickets)
-- ---------------------------------------------------------------------------
CREATE TABLE tkt_session_state (
    "organization_id"
        UUID NOT NULL,
    "ticket_id"
        UUID NOT NULL,
    "current_send_id"
        UUID NULL,
    "current_send_account_id"
        UUID NULL
        REFERENCES idn_accounts (id)
        ON DELETE SET NULL,
    "current_send_started_at"
        TIMESTAMPTZ NULL,
    "turn_count"
        INTEGER NOT NULL
        DEFAULT 0
        CHECK ("turn_count" >= 0),
    "chat_thread_id"
        UUID NULL,
    "worklog_thread_id"
        UUID NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),
    "updated_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "ticket_id"),
    FOREIGN KEY ("organization_id", "ticket_id")
        REFERENCES tkt_tickets ("organization_id", "id")
        ON DELETE CASCADE,
    CONSTRAINT tkt_session_state_lease_all_or_none CHECK (
        (
            "current_send_id" IS NULL
            AND "current_send_account_id" IS NULL
            AND "current_send_started_at" IS NULL
        )
        OR (
            "current_send_id" IS NOT NULL
            AND "current_send_account_id" IS NOT NULL
            AND "current_send_started_at" IS NOT NULL
        )
    )
);

ALTER TABLE tkt_session_state ENABLE ROW LEVEL SECURITY;

-- ---------------------------------------------------------------------------
-- Org RBAC (ticket-keyed session routes use requirePerm)
-- ---------------------------------------------------------------------------
INSERT INTO org_permissions (resource, action, description) VALUES
    ('session', 'create', 'Start interactive workspace sessions'),
    ('session', 'use', 'Use interactive workspace sessions')
ON CONFLICT (resource, action) DO NOTHING;

INSERT INTO org_role_permissions (role_id, permission_id)
SELECT admin.id, perm.id
FROM org_roles AS admin
CROSS JOIN org_permissions AS perm
WHERE admin.name = 'admin'
  AND perm.resource = 'session';

INSERT INTO org_role_permissions (role_id, permission_id)
SELECT member.id, perm.id
FROM org_roles AS member
INNER JOIN org_permissions AS perm
    ON perm.resource = 'session'
    AND perm.action IN ('create', 'use')
WHERE member.name = 'member';

-- ---------------------------------------------------------------------------
-- Project RBAC (project-keyed create/list use requirePrjPerm)
-- ---------------------------------------------------------------------------
INSERT INTO prj_permissions (resource, action, description) VALUES
    ('session', 'create', 'Start interactive workspace sessions'),
    ('session', 'use', 'Use interactive workspace sessions')
ON CONFLICT (resource, action) DO NOTHING;

INSERT INTO prj_role_permissions (role_id, permission_id)
SELECT admin.id, perm.id
FROM prj_roles AS admin
CROSS JOIN prj_permissions AS perm
WHERE admin.name = 'admin'
  AND perm.resource = 'session';

INSERT INTO prj_role_permissions (role_id, permission_id)
SELECT member.id, perm.id
FROM prj_roles AS member
INNER JOIN prj_permissions AS perm
    ON perm.resource = 'session'
    AND perm.action IN ('create', 'use')
WHERE member.name = 'member';
