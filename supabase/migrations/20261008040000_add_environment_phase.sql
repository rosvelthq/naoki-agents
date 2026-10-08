-- Boot progress caption: what the in-flight boot is doing right now (empty when not booting).
ALTER TABLE orc_environments ADD COLUMN IF NOT EXISTS phase TEXT NULL;

COMMENT ON COLUMN orc_environments.phase IS
  'Current boot step while status is BOOTING; NULL when no boot is in flight.';
