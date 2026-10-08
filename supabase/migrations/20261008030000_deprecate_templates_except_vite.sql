-- Only the Vite + React starter stays offered. The other templates are
-- deprecated (hidden from the catalog and from "latest" lookups), not
-- deleted: clearing deprecated_at brings one back.

UPDATE vcs_templates
   SET deprecated_at = now(),
       updated_at = now()
 WHERE package_id <> 'vite-react'
   AND deprecated_at IS NULL;
