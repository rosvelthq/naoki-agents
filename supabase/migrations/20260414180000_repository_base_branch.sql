-- Default branch is per repository, not per project.

ALTER TABLE repositories
 ADD COLUMN base_branch TEXT NOT NULL DEFAULT 'main';

UPDATE repositories r
SET base_branch = p.base_branch
FROM projects p
WHERE r.project_id = p.id;

ALTER TABLE projects
    DROP COLUMN base_branch;
