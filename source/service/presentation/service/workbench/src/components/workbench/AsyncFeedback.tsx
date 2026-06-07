import type { ReactNode } from "react";

import { Callout } from "@/components/workbench/Callout";
import type { AsyncListStatus } from "@/lib/useAsyncList";

type AsyncFeedbackProps = {
  status: AsyncListStatus;
  error?: string;
  /** Shown when status is ok and the list is empty. */
  empty?: ReactNode;
  /** When false, show gate instead of fetch feedback. */
  canLoad: boolean;
  gate?: ReactNode;
  className?: string;
};

/** Inline loading/error/empty/gate states for list panels. */
export function AsyncFeedback({
  status,
  error,
  empty,
  canLoad,
  gate,
  className,
}: AsyncFeedbackProps) {
  if (!canLoad) {
    return gate ? <div className={className}>{gate}</div> : null;
  }

  if (status === "err" && error) {
    return (
      <Callout tone="warning" title="Request failed" className={className}>
        {error}
      </Callout>
    );
  }

  if (status === "ok" && empty) {
    return <div className={className}>{empty}</div>;
  }

  return null;
}
