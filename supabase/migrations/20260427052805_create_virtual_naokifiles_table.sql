-- virtual_naokifiles persists draft / agent-proposed NAOKIFILEs that
-- have not (yet) been committed to the repository. One row per
-- repository; superseded_at is set when a real NAOKIFILE blob lands.

CREATE TABLE virtual_naokifiles (
    repository_id UUID PRIMARY KEY REFERENCES vcs_repositories (id) ON DELETE CASCADE,
    content       BYTEA NOT NULL,
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    superseded_at TIMESTAMPTZ
);

ALTER TABLE virtual_naokifiles ENABLE ROW LEVEL SECURITY;
