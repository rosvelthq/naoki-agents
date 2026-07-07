/**
 * org_organizations.logo_object_id / org_agents.avatar_object_id
 *
 * Punteros a objects org-scoped (metadata en stg_objects). FK compuesta
 * (organization_id, id) → stg_objects(organization_id, id): el object referido
 * pertenece a la misma organización que lo apunta (aislamiento cross-org).
 *
 * Archivo aparte de create_organizations_tables porque una migración aplicada
 * es inmutable y estos ALTER llegan después de create_storage_tables.
 */
ALTER TABLE org_organizations
    ADD COLUMN "logo_object_id"
        UUID,
    ADD CONSTRAINT org_organizations_logo_object_fk
        FOREIGN KEY ("id", "logo_object_id")
        REFERENCES stg_objects ("organization_id", "id");

ALTER TABLE org_agents
    ADD COLUMN "avatar_object_id"
        UUID,
    ADD CONSTRAINT org_agents_avatar_object_fk
        FOREIGN KEY ("organization_id", "avatar_object_id")
        REFERENCES stg_objects ("organization_id", "id");
