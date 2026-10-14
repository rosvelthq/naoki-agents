CREATE TABLE thr_version_marks (
    "organization_id" UUID NOT NULL REFERENCES org_organizations (id) ON DELETE CASCADE,
    "turn_id" UUID NOT NULL,
    "ticket_id" UUID NOT NULL,
    "name" TEXT NULL CHECK (char_length("name") BETWEEN 1 AND 80),
    "favorite" BOOLEAN NOT NULL DEFAULT false,
    "updated_by" UUID NULL,
    "created_at" TIMESTAMPTZ NOT NULL DEFAULT now(),
    "updated_at" TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY ("organization_id", "turn_id")
);

CREATE INDEX thr_version_marks_ticket_idx
ON thr_version_marks ("organization_id", "ticket_id");

ALTER TABLE thr_version_marks ENABLE ROW LEVEL SECURITY;
