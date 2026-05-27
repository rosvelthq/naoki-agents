/**
 * Workbench Impersonate autocomplete row (dev: from `idn_accounts` + optional `auth.users.email`).
 */
export type WorkbenchSeedUser = {
  /** Email used for Supabase/API login. */
  email: string;
  /** Display name (`idn_accounts.name`). */
  label: string;
};
