import { useCallback, useEffect, useState } from "react";

export type AsyncListStatus = "idle" | "loading" | "ok" | "err";

type UseAsyncListOptions<T> = {
  /** When false, clears items and stays idle without fetching. */
  enabled: boolean;
  load: () => Promise<T[]>;
};

/** Shared fetch + list state for guided app tables (orgs, projects, …). */
export function useAsyncList<T>({ enabled, load }: UseAsyncListOptions<T>) {
  const [items, setItems] = useState<T[]>([]);
  const [status, setStatus] = useState<AsyncListStatus>("idle");
  const [error, setError] = useState("");

  const refresh = useCallback(async () => {
    if (!enabled) {
      setItems([]);
      setStatus("idle");
      setError("");
      return;
    }
    setStatus("loading");
    setError("");
    try {
      const next = await load();
      setItems(next);
      setStatus("ok");
    } catch (err) {
      setItems([]);
      setStatus("err");
      setError(err instanceof Error ? err.message : String(err));
    }
  }, [enabled, load]);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  return {
    items,
    setItems,
    status,
    error,
    refresh,
    loading: status === "loading",
  };
}
