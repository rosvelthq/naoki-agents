-- Memory: what Naoki knows beyond the code it is looking at. Three owners,
-- three tables, so no read ever needs an OR across owners (a cross-org leak
-- waiting to happen, and a bad plan): the service runs one simple query per
-- owner and merges the results.
--
--   mem_plt_memories  Naoki's own recipes/FAQ/rules. No organization column at
--                     all. Only the boot seeder writes it, from the files
--                     embedded in the binary; the agent never does.
--   mem_org_memories  What an organization learned. organization_id is NOT NULL
--                     and leads every index.
--   mem_usr_memories  How to talk to one person. Per account, no org.
--
-- Embeddings are not computed yet: search is Postgres full text plus tags. The
-- halfvec column on platform notes exists (nullable, empty) so filling it later
-- is a job, not a migration.
CREATE EXTENSION IF NOT EXISTS vector;

-- Seeded from git. source_key is the seed file path and makes the seeder
-- idempotent; a key that disappears from git is archived, and deleted 90 days
-- after that. PRIVATE notes are for agents only and never reach the UI; PUBLIC
-- ones show public_summary there.
CREATE TABLE mem_plt_memories (
    id           UUID PRIMARY KEY DEFAULT uuidv7(),
    source_key   TEXT NOT NULL UNIQUE,
    kind         TEXT NOT NULL CHECK (kind IN ('RECIPE', 'FAQ', 'RULE')),
    visibility   TEXT NOT NULL DEFAULT 'PRIVATE' CHECK (visibility IN ('PUBLIC', 'PRIVATE')),
    public_summary TEXT CHECK (char_length(public_summary) <= 280),
    audience     TEXT[] NOT NULL DEFAULT '{}',
    tags         TEXT[] NOT NULL DEFAULT '{}',
    title        TEXT NOT NULL CHECK (char_length(title) BETWEEN 3 AND 140),
    body         TEXT NOT NULL CHECK (char_length(body) BETWEEN 1 AND 2000),
    status       TEXT NOT NULL DEFAULT 'ACTIVE' CHECK (status IN ('ACTIVE', 'ARCHIVED')),
    content_hash TEXT NOT NULL,
    -- tags stay out of the generated column: array_to_string is not immutable.
    search       TSVECTOR GENERATED ALWAYS AS (
                     setweight(to_tsvector('simple', title), 'A') ||
                     setweight(to_tsvector('simple', body), 'B')
                 ) STORED,
    embedding    halfvec(768),
    archived_at  TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT mem_plt_memories_public_needs_summary CHECK (
        visibility <> 'PUBLIC'
        OR (public_summary IS NOT NULL AND char_length(btrim(public_summary)) > 0)
    ),
    CONSTRAINT mem_plt_memories_archived_at CHECK (
        (status = 'ARCHIVED') = (archived_at IS NOT NULL)
    )
);

CREATE INDEX mem_plt_memories_status_idx ON mem_plt_memories (status);
CREATE INDEX mem_plt_memories_tags_gin_idx ON mem_plt_memories USING gin (tags);
CREATE INDEX mem_plt_memories_search_gin_idx ON mem_plt_memories USING gin (search);

ALTER TABLE mem_plt_memories ENABLE ROW LEVEL SECURITY;

-- What an organization learned from its own work. organization_id is never
-- NULL and every index starts with it, so the planner can only reach a note
-- through its org. The scope is the organization, narrowed by project and/or
-- repository when the note is about one.
CREATE TABLE mem_org_memories (
    id              UUID PRIMARY KEY DEFAULT uuidv7(),
    organization_id UUID NOT NULL REFERENCES org_organizations (id) ON DELETE CASCADE,
    project_id      UUID,
    repository_id   UUID REFERENCES vcs_repositories (id) ON DELETE CASCADE,
    kind            TEXT NOT NULL CHECK (kind IN ('LESSON', 'FACT', 'DIRECTIVE_PROPOSAL', 'MAP')),
    status          TEXT NOT NULL DEFAULT 'ACTIVE'
                    CHECK (status IN ('ACTIVE', 'PROPOSED', 'ARCHIVED', 'REJECTED')),
    audience        TEXT[] NOT NULL DEFAULT '{}',
    tags            TEXT[] NOT NULL DEFAULT '{}',
    title           TEXT NOT NULL CHECK (char_length(title) BETWEEN 3 AND 140),
    body            TEXT NOT NULL CHECK (char_length(body) BETWEEN 1 AND 2000),
    origin          TEXT NOT NULL CHECK (origin IN ('AGENT', 'HUMAN', 'SYSTEM', 'REPO_DOC')),
    content_hash    TEXT NOT NULL,
    -- How far to believe the note, 0..100. Content summarized from a repo's own
    -- AGENTS.md / CLAUDE.md (origin REPO_DOC) starts at 50, everything else at 100;
    -- Go sets it, the default only covers rows written without one.
    trust           SMALLINT NOT NULL DEFAULT 100 CHECK (trust BETWEEN 0 AND 100),
    -- NAOKIFILE sha or commit the note was true for; lets a reader tell a stale note.
    anchor          TEXT,
    -- Counters are applied in batch by the consolidation job; no read of memory
    -- writes to the database during a turn.
    uses            INTEGER NOT NULL DEFAULT 0 CHECK (uses >= 0),
    helpful         INTEGER NOT NULL DEFAULT 0 CHECK (helpful >= 0),
    harmful         INTEGER NOT NULL DEFAULT 0 CHECK (harmful >= 0),
    last_used_at    TIMESTAMPTZ,
    created_by      UUID REFERENCES idn_accounts (id) ON DELETE SET NULL,
    created_by_job  UUID,
    approved_by     UUID REFERENCES idn_accounts (id) ON DELETE SET NULL,
    superseded_by   UUID REFERENCES mem_org_memories (id) ON DELETE SET NULL,
    archived_at     TIMESTAMPTZ,
    -- Where the note came from, so a person can audit it: up to 10 entries of
    -- {kind: JOB|TICKET|THREAD|MESSAGE|IMAGE_BUILD, ref_id, excerpt (<= 500)}.
    -- ref_id is text because the sources live in different tables. The shape of
    -- each entry is validated in Go; the database only guards the container.
    sources         JSONB NOT NULL DEFAULT '[]',
    search          TSVECTOR GENERATED ALWAYS AS (
                        setweight(to_tsvector('simple', title), 'A') ||
                        setweight(to_tsvector('simple', body), 'B')
                    ) STORED,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),

    FOREIGN KEY (organization_id, project_id)
        REFERENCES prj_projects (organization_id, id) ON DELETE CASCADE,

    -- A proposal for an org directive is never ACTIVE memory: it waits for an
    -- admin (PROPOSED) or ends rejected/archived, and its body is the rationale.
    CONSTRAINT mem_org_memories_proposal_shape CHECK (
        kind <> 'DIRECTIVE_PROPOSAL'
        OR (status IN ('PROPOSED', 'REJECTED', 'ARCHIVED') AND char_length(btrim(body)) > 0)
    ),
    -- A MAP (where things live, entry points, how to run and test, conventions)
    -- describes one repository.
    CONSTRAINT mem_org_memories_map_needs_repository CHECK (
        kind <> 'MAP' OR repository_id IS NOT NULL
    ),
    CONSTRAINT mem_org_memories_archived_at CHECK (
        (status = 'ARCHIVED') = (archived_at IS NOT NULL)
    ),
    CONSTRAINT mem_org_memories_sources_shape CHECK (
        jsonb_typeof(sources) = 'array' AND jsonb_array_length(sources) <= 10
    )
);

-- The same lesson written twice for the same repository (or for the whole org
-- when repository_id is NULL) is one note. A rejected note does not block it
-- from being proposed again later.
CREATE UNIQUE INDEX mem_org_memories_dedupe_idx ON mem_org_memories (
    organization_id,
    coalesce(repository_id, '00000000-0000-0000-0000-000000000000'::uuid),
    content_hash
) WHERE status <> 'REJECTED';

-- One live map per repository; a new one replaces the old only after the old is archived.
CREATE UNIQUE INDEX mem_org_memories_repo_map_idx ON mem_org_memories (organization_id, repository_id)
    WHERE kind = 'MAP' AND status = 'ACTIVE';

CREATE INDEX mem_org_memories_org_repository_status_idx ON mem_org_memories (organization_id, repository_id, status);
CREATE INDEX mem_org_memories_org_project_status_idx ON mem_org_memories (organization_id, project_id, status);
CREATE INDEX mem_org_memories_tags_gin_idx ON mem_org_memories USING gin (tags);
CREATE INDEX mem_org_memories_search_gin_idx ON mem_org_memories USING gin (search);

ALTER TABLE mem_org_memories ENABLE ROW LEVEL SECURITY;

-- How to talk to one person, one row per note like the other two tables. A row
-- with a key is a profile field (at most one per account and key); a row
-- without is a free note ("call me Sir"). Which values each key accepts, and
-- the cap of 10 free notes per account, are enforced in Go.
CREATE TABLE mem_usr_memories (
    id         UUID PRIMARY KEY DEFAULT uuidv7(),
    account_id UUID NOT NULL REFERENCES idn_accounts (id) ON DELETE CASCADE,
    key        TEXT CHECK (key IN ('technical_level', 'details', 'address', 'language', 'length') OR key IS NULL),
    body       TEXT NOT NULL CHECK (char_length(body) BETWEEN 1 AND 200),
    origin     TEXT NOT NULL DEFAULT 'USER' CHECK (origin IN ('USER', 'AGENT')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX mem_usr_memories_profile_key_idx ON mem_usr_memories (account_id, key) WHERE key IS NOT NULL;
CREATE INDEX mem_usr_memories_account_idx ON mem_usr_memories (account_id);

ALTER TABLE mem_usr_memories ENABLE ROW LEVEL SECURITY;
