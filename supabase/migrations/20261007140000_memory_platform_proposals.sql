-- Platform memory proposals (F4). Lessons several organizations learned
-- independently about the same stack become PROPOSED platform notes. A
-- proposal is never read by an agent: every platform reader filters on
-- status = 'ACTIVE'. A person at Naoki approves one by committing it as a seed
-- file whose key is the proposal's source_key; the boot seeder's upsert then
-- turns that same row ACTIVE. The seeder's archive pass only touches ACTIVE
-- rows, so a proposal waiting for review is left alone.
--
-- archived_at stays tied to ARCHIVED alone (mem_plt_memories_archived_at): a
-- PROPOSED row, like an ACTIVE one, has no archived_at.
ALTER TABLE mem_plt_memories DROP CONSTRAINT mem_plt_memories_status_check;
ALTER TABLE mem_plt_memories ADD CONSTRAINT mem_plt_memories_status_check
    CHECK (status IN ('ACTIVE', 'PROPOSED', 'ARCHIVED'));

-- Why a proposal was made, as counts only (never organization or repository
-- ids), e.g. {"orgs": 3, "repositories": 4, "helpful": 11}. Seeds have '{}';
-- the seeder's upsert does not touch it, so a promoted proposal keeps it.
ALTER TABLE mem_plt_memories ADD COLUMN evidence JSONB NOT NULL DEFAULT '{}';
ALTER TABLE mem_plt_memories ADD CONSTRAINT mem_plt_memories_evidence_shape
    CHECK (jsonb_typeof(evidence) = 'object');
