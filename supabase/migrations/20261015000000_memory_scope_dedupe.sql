-- Scope-specific notes may repeat content in another project or repository.
DROP INDEX mem_org_memories_dedupe_idx;

CREATE UNIQUE INDEX mem_org_memories_dedupe_idx ON mem_org_memories (
    organization_id,
    coalesce(project_id, '00000000-0000-0000-0000-000000000000'::uuid),
    coalesce(repository_id, '00000000-0000-0000-0000-000000000000'::uuid),
    content_hash
) WHERE status <> 'REJECTED';
