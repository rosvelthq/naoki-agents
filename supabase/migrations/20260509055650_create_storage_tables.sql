/**
 * stg_buckets
 *
 * Catálogo de buckets físicos (Supabase Storage). Provision desde app
 * (bootstrap platform, create organization) — no triggers ni sync en SQL.
 *   PLATFORM     → storage_name plt_{slug}  (MVP: plt_public, slug public)
 *   ORGANIZATION → storage_name org_{organization_id}  (una fila por org)
 */
CREATE TABLE stg_buckets (
    "id"
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    "scope_kind"
        TEXT NOT NULL
        CHECK ("scope_kind" IN ('ORGANIZATION', 'PLATFORM')),
    "organization_id"
        UUID
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    "slug"
        TEXT,
    "storage_name"
        TEXT NOT NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now(),

    CONSTRAINT stg_buckets_org_scope_chk
        CHECK (
            ("scope_kind" = 'ORGANIZATION' AND "organization_id" IS NOT NULL AND "slug" IS NULL)
            OR ("scope_kind" = 'PLATFORM' AND "organization_id" IS NULL AND "slug" IS NOT NULL)
        ),
    CONSTRAINT stg_buckets_storage_name_org_chk
        CHECK (
            "scope_kind" <> 'ORGANIZATION'
            OR "storage_name" = 'org_' || "organization_id"::text
        ),
    CONSTRAINT stg_buckets_storage_name_platform_chk
        CHECK (
            "scope_kind" <> 'PLATFORM'
            OR "storage_name" = 'plt_' || "slug"
        )
);

CREATE UNIQUE INDEX stg_buckets_platform_slug_idx
    ON stg_buckets ("slug")
    WHERE "scope_kind" = 'PLATFORM';

CREATE UNIQUE INDEX stg_buckets_one_per_org_idx
    ON stg_buckets ("organization_id")
    WHERE "scope_kind" = 'ORGANIZATION';

ALTER TABLE stg_buckets ENABLE ROW LEVEL SECURITY;

/**
 * stg_objects
 *
 * Metadata de objects; los bytes viven en Supabase Storage bajo object_key.
 * organization_id: nullable; obligatorio para objects org (FK compuesta en punteros).
 * La app elige bucket_id + organization_id al insertar — sin trigger.
 * object_key: path relativo dentro del bucket.
 */
CREATE TABLE stg_objects (
    "id"
        UUID PRIMARY KEY
        DEFAULT uuidv7(),
    "bucket_id"
        UUID NOT NULL
        REFERENCES stg_buckets (id)
        ON DELETE RESTRICT,
    "organization_id"
        UUID
        REFERENCES org_organizations (id)
        ON DELETE CASCADE,
    "object_key"
        TEXT NOT NULL,
    "content_type"
        TEXT NOT NULL,
    "size_bytes"
        BIGINT NOT NULL,
    "checksum"
        TEXT NOT NULL
        DEFAULT '',
    "uploaded_by"
        UUID
        REFERENCES idn_accounts (id)
        ON DELETE SET NULL,
    "created_at"
        TIMESTAMPTZ NOT NULL
        DEFAULT now()
);

-- Destino de las FK compuestas (org_organizations.logo_object_id,
-- org_agents.avatar_object_id) → stg_objects(organization_id, id). Debe ser un
-- índice único NO parcial: Postgres no acepta un unique index parcial como
-- destino de FK. Como "id" ya es PK (único global), (organization_id, id) es
-- trivialmente único incluso para filas con organization_id NULL.
CREATE UNIQUE INDEX stg_objects_organization_id_id_idx
    ON stg_objects ("organization_id", "id");

CREATE INDEX stg_objects_bucket_idx
    ON stg_objects ("bucket_id");

ALTER TABLE stg_objects ENABLE ROW LEVEL SECURITY;

/**
 * Object pointers (deferred FKs)
 *
 * Estas columnas se declaran en create_identity_tables / create_organizations_tables
 * (su hogar natural), pero las FK viven aquí: apuntan a stg_objects, que se crea
 * en esta migración (más tardía en el orden de carga).
 */
ALTER TABLE idn_accounts
    ADD CONSTRAINT idn_accounts_avatar_object_fk
        FOREIGN KEY ("avatar_object_id")
        REFERENCES stg_objects (id);

ALTER TABLE org_organizations
    ADD CONSTRAINT org_organizations_logo_object_fk
        FOREIGN KEY ("id", "logo_object_id")
        REFERENCES stg_objects ("organization_id", "id");

ALTER TABLE org_agents
    ADD CONSTRAINT org_agents_avatar_object_fk
        FOREIGN KEY ("organization_id", "avatar_object_id")
        REFERENCES stg_objects ("organization_id", "id");

/**
 * Seed del bucket platform MVP (plt_public), idempotente.
 * Bucket privado (public = false): el servido es vía URL firmada (D-27).
 */
INSERT INTO storage.buckets (id, name, public)
VALUES ('plt_public', 'plt_public', false)
ON CONFLICT (id) DO NOTHING;

INSERT INTO stg_buckets (scope_kind, slug, storage_name)
SELECT 'PLATFORM', 'public', 'plt_public'
WHERE NOT EXISTS (
    SELECT 1 FROM stg_buckets WHERE scope_kind = 'PLATFORM' AND slug = 'public'
);
