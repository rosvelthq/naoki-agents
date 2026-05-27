import { useCallback, useState } from "react";

import {
  BROADCAST_KIND_TICKET_JOB_CLAIMED,
  BROADCAST_KIND_TICKET_JOB_FINISHED,
  BROADCAST_KIND_TICKET_JOB_UPDATE,
  type BroadcastTicketJobEnvelopeData,
} from "@/lib/broadcastEvents";

export type TicketJobBroadcastEntry = {
  broadcastId: string;
  kind:
    | typeof BROADCAST_KIND_TICKET_JOB_CLAIMED
    | typeof BROADCAST_KIND_TICKET_JOB_UPDATE
    | typeof BROADCAST_KIND_TICKET_JOB_FINISHED;
  receivedAt: string;
  jobId: string;
  jobKind: string;
  action?: string;
  details?: string;
  result?: string;
};

export type RunningTicketJob = {
  jobId: string;
  jobKind: string;
  lastAction?: string;
  lastDetails?: string;
  claimedAt: string;
};

const JOB_KINDS: readonly string[] = [
  BROADCAST_KIND_TICKET_JOB_CLAIMED,
  BROADCAST_KIND_TICKET_JOB_UPDATE,
  BROADCAST_KIND_TICKET_JOB_FINISHED,
];

export function isTicketJobBroadcastKind(kind: string): boolean {
  return JOB_KINDS.includes(kind);
}

export function useTicketJobBroadcastFeed() {
  const [entries, setEntries] = useState<TicketJobBroadcastEntry[]>([]);
  const [runningJob, setRunningJob] = useState<RunningTicketJob | null>(null);

  const ingest = useCallback(
    (
      kind: string,
      data: BroadcastTicketJobEnvelopeData,
      broadcastId: string,
    ): boolean => {
      if (!isTicketJobBroadcastKind(kind)) {
        return false;
      }
      const receivedAt = new Date().toISOString();
      const eventKind = kind as TicketJobBroadcastEntry["kind"];

      setEntries((prev) => {
        if (prev.some((e) => e.broadcastId === broadcastId)) {
          return prev;
        }
        const next: TicketJobBroadcastEntry = {
          broadcastId,
          kind: eventKind,
          receivedAt,
          jobId: data.jobId,
          jobKind: data.jobKind,
          action: data.action,
          details: data.details,
          result: data.result,
        };
        return [next, ...prev];
      });

      if (kind === BROADCAST_KIND_TICKET_JOB_CLAIMED) {
        setRunningJob({
          jobId: data.jobId,
          jobKind: data.jobKind,
          claimedAt: receivedAt,
        });
      } else if (kind === BROADCAST_KIND_TICKET_JOB_UPDATE) {
        setRunningJob((prev) =>
          prev && prev.jobId === data.jobId
            ? {
                ...prev,
                lastAction: data.action ?? prev.lastAction,
                lastDetails: data.details ?? prev.lastDetails,
              }
            : prev?.jobId === data.jobId
              ? prev
              : {
                  jobId: data.jobId,
                  jobKind: data.jobKind,
                  lastAction: data.action,
                  lastDetails: data.details,
                  claimedAt: receivedAt,
                },
        );
      } else if (kind === BROADCAST_KIND_TICKET_JOB_FINISHED) {
        setRunningJob((prev) => (prev?.jobId === data.jobId ? null : prev));
      }

      return true;
    },
    [],
  );

  const clear = useCallback(() => {
    setEntries([]);
    setRunningJob(null);
  }, []);

  return { entries, runningJob, ingest, clear };
}
