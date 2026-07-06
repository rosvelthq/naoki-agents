/**
 * idn_accounts.avatar_object_id
 *
 * Puntero al avatar de la cuenta (metadata en stg_objects). FK suelta a
 * stg_objects(id): el object vive en el bucket platform plt_public — esa
 * restricción la valida el use case identity, no un CHECK SQL (D-20).
 *
 * Archivo aparte de create_identity_tables porque una migración aplicada es
 * inmutable y este ALTER llega después de create_storage_tables (el puntero FK
 * no puede existir antes que stg_objects).
 */
ALTER TABLE idn_accounts
    ADD COLUMN "avatar_object_id"
        UUID,
    ADD CONSTRAINT idn_accounts_avatar_object_fk
        FOREIGN KEY ("avatar_object_id")
        REFERENCES stg_objects (id);
