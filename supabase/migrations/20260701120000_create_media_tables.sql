/**
 * med_images
 *
 * Metadata for user-uploaded images (avatars, org logos, project/ticket
 * attachments). The binary lives in Supabase Storage under object_path;
 * this table is the org-scoped source of truth for who owns it.
 *
 * owner_kind is the Open/Closed seam (see core/domain/image): a new owner
 * class is a new value here plus a validator entry — no schema change.
 *
 * object_path is GENERATED from (organization_id, owner_kind, id) so the
 * org prefix is structural: every object is keyed "{org}/{kind}/{id}" and
 * a client-supplied path can never escape its organization.
 */
CREATE TABLE med_images (
    "organization_id"
        UUID NOT NULL
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    "id"
        UUID NOT NULL
        DEFAULT uuidv7(),
    "owner_kind"
        TEXT NOT NULL,
    "owner_id"
        UUID NOT NULL,
    "bucket"
        TEXT NOT NULL,
    "object_path"
        TEXT
        GENERATED ALWAYS AS (
            organization_id::text || '/' || owner_kind || '/' || id::text
        ) STORED,
    "content_type"
        TEXT NOT NULL,
    "size_bytes"
        BIGINT NOT NULL,
    "checksum"
        TEXT NOT NULL DEFAULT '',
    "uploaded_by"
        UUID
        REFERENCES idn_accounts (id)
        ON DELETE SET NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    PRIMARY KEY ("organization_id", "id")
);

CREATE INDEX med_images_owner_idx
ON med_images ("organization_id", "owner_kind", "owner_id");

-- Deny-all: no policies means no client (even with the publishable key)
-- can read med_images directly. All access is mediated by the backend
-- service role, mirroring the rest of the schema.
ALTER TABLE med_images ENABLE ROW LEVEL SECURITY;

/**
 * Private media bucket. public = false → no anonymous access; downloads
 * are served only via short-lived signed URLs minted by the backend
 * after org membership is verified.
 */
INSERT INTO storage.buckets (id, name, public)
VALUES ('media', 'media', false)
ON CONFLICT (id) DO NOTHING;

-- storage.objects already has RLS enabled by Supabase, and the bucket is
-- owned by supabase_storage_admin — we can't (and don't need to) ALTER it.
-- With no policy granting SELECT/INSERT on the media bucket to
-- `authenticated`, clients cannot touch the bucket directly — the service
-- role (used by the backend) bypasses RLS. A future client→Storage
-- direct-access policy would key on split_part(name,'/',1)::uuid + org
-- membership, mirroring
-- 20260527060929_configure_realtime_broadcast_policies.sql.
