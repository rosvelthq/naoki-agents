import { useEffect, useRef } from "react";

type UsePollingOptions = {
  enabled?: boolean;
  /** Skip ticks while the tab is hidden. Default true. */
  pauseWhenHidden?: boolean;
};

/** Runs `tick` on a fixed interval while `enabled`. */
export function usePolling(
  tick: () => void | Promise<void>,
  intervalMs: number,
  { enabled = true, pauseWhenHidden = true }: UsePollingOptions = {},
): void {
  const tickRef = useRef(tick);
  tickRef.current = tick;

  useEffect(() => {
    if (!enabled || intervalMs <= 0) {
      return;
    }

    let cancelled = false;

    const runTick = () => {
      if (cancelled) {
        return;
      }
      if (pauseWhenHidden && document.visibilityState === "hidden") {
        return;
      }
      void tickRef.current();
    };

    const timer = window.setInterval(runTick, intervalMs);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
    };
  }, [enabled, intervalMs, pauseWhenHidden]);
}
