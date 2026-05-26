import { createClient, type SupabaseClient } from "@supabase/supabase-js";

let client: SupabaseClient | null | undefined;

function supabaseConfig(): { url: string; key: string } | null {
  const url = import.meta.env.VITE_SUPABASE_URL?.trim() ?? "";
  const key = import.meta.env.VITE_SUPABASE_PUBLISHABLE_KEY?.trim() ?? "";
  if (!url || !key) {
    return null;
  }
  return { url, key };
}

export function getSupabaseBrowserClient(): SupabaseClient | null {
  if (client !== undefined) {
    return client;
  }
  const cfg = supabaseConfig();
  if (!cfg) {
    client = null;
    return null;
  }
  client = createClient(cfg.url, cfg.key, {
    auth: {
      persistSession: false,
      autoRefreshToken: false,
      detectSessionInUrl: false,
    },
  });
  return client;
}

export function isSupabaseRealtimeConfigured(): boolean {
  return supabaseConfig() !== null;
}
