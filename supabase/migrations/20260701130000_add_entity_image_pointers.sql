/**
 * Entity image pointers.
 *
 * Avatar (per org member), org logo, and agent image are "single current
 * image" relationships — one pointer per entity, replaced in place — as
 * opposed to the many-per-owner attachment model of med_images itself.
 *
 * Each pointer is a composite FK into med_images (organization_id, id),
 * so the referenced image is guaranteed to live in the same organization
 * as the entity: the org prefix is enforced by the database, not just by
 * convention. NULL means "no image" (MATCH SIMPLE skips the check).
 *
 * The avatar lives on org_members, NOT on the global idn_accounts:
 * med_images is org-scoped, so an account (which spans organizations)
 * cannot hold a single cross-org image. Avatars are therefore per-org
 * membership, consistent with the rest of the org-isolation model.
 *
 * No ON DELETE action: a med_images row that is still pointed at cannot
 * be deleted (the set/clear use cases repoint or NULL the pointer before
 * deleting the old image, so this never blocks the normal flow).
 */

ALTER TABLE org_members
    ADD COLUMN "avatar_image_id" UUID,
    ADD CONSTRAINT org_members_avatar_image_fk
        FOREIGN KEY ("organization_id", "avatar_image_id")
        REFERENCES med_images ("organization_id", "id");

ALTER TABLE org_organizations
    ADD COLUMN "logo_image_id" UUID,
    ADD CONSTRAINT org_organizations_logo_image_fk
        FOREIGN KEY ("id", "logo_image_id")
        REFERENCES med_images ("organization_id", "id");

ALTER TABLE org_agents
    ADD COLUMN "image_id" UUID,
    ADD CONSTRAINT org_agents_image_fk
        FOREIGN KEY ("organization_id", "image_id")
        REFERENCES med_images ("organization_id", "id");
