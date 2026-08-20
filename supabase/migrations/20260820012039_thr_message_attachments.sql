-- Message image attachments (thr_ module).
CREATE TABLE thr_message_attachments (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    organization_id UUID NOT NULL REFERENCES org_organizations (id) ON DELETE CASCADE,
    message_id      UUID NOT NULL,
    object_id       UUID NOT NULL REFERENCES stg_objects (id) ON DELETE RESTRICT,
    purpose         TEXT NOT NULL DEFAULT 'context'
                    CHECK (purpose IN ('context', 'asset')),
    position        INTEGER NOT NULL DEFAULT 0,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    FOREIGN KEY (organization_id, message_id)
        REFERENCES thr_messages (organization_id, id)
        ON DELETE CASCADE
);

CREATE INDEX thr_message_attachments_message_idx
    ON thr_message_attachments (organization_id, message_id, position);

CREATE INDEX thr_message_attachments_object_idx
    ON thr_message_attachments (object_id);

ALTER TABLE thr_message_attachments ENABLE ROW LEVEL SECURITY;
