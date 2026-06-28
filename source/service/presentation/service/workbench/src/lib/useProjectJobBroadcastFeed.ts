import { useCallback, useState } from "react";

import {
  BROADCAST_KIND_PROJECT_JOB_CLAIMED,
  BROADCAST_KIND_PROJECT_JOB_FINISHED,
  BROADCAST_KIND_PROJECT_JOB_UPDATE,
  type BroadcastProjectJobEnvelopeData,
} from "@/lib/broadcastEvents";

export type ProjectJobBroadcastEntry = {
  broadcastId: string;
  kind:
    | typeof BROADCAST_KIND_PROJECT_JOB_CLAIMED
    | typeof BROADCAST_KIND_PROJECT_JOB_UPDATE
    | typeof BROADCAST_KIND_PROJECT_JOB_FINISHED;
  receivedAt: string;
  jobId: string;
  jobKind: string;
  result?: string;
};

export type RunningProjectJob = {
  jobId: string;
  jobKind: string;
  claimedAt: string;
};

const JOB_KINDS: readonly string[] = [
  BROADCAST_KIND_PROJECT_JOB_CLAIMED,
  BROADCAST_KIND_PROJECT_JOB_UPDATE,
  BROADCAST_KIND_PROJECT_JOB_FINISHED,
];

export function isProjectJobBroadcastKind(kind: string): boolean {
  return JOB_KINDS.includes(kind);
}

export function useProjectJobBroadcastFeed() {
  const [entries, setEntries] = useState<ProjectJobBroadcastEntry[]>([]);
  // Repository initialization and naokifile evaluation can be in flight at the
  // same time, so we track every running job rather than just one.
  const [runningJobs, setRunningJobs] = useState<RunningProjectJob[]>([]);

  const ingest = useCallback(
    (
      kind: string,
      data: BroadcastProjectJobEnvelopeData,
      broadcastId: string,
    ): boolean => {
      if (!isProjectJobBroadcastKind(kind)) {
        return false;
      }
      const receivedAt = new Date().toISOString();
      const eventKind = kind as ProjectJobBroadcastEntry["kind"];

      setEntries((prev) => {
        if (prev.some((e) => e.broadcastId === broadcastId)) {
          return prev;
        }
        const next: ProjectJobBroadcastEntry = {
          broadcastId,
          kind: eventKind,
          receivedAt,
          jobId: data.jobId,
          jobKind: data.jobKind,
          result: data.result,
        };
        return [next, ...prev];
      });

      if (kind === BROADCAST_KIND_PROJECT_JOB_CLAIMED) {
        setRunningJobs((prev) =>
          prev.some((r) => r.jobId === data.jobId)
            ? prev
            : [
                { jobId: data.jobId, jobKind: data.jobKind, claimedAt: receivedAt },
                ...prev,
              ],
        );
      } else if (kind === BROADCAST_KIND_PROJECT_JOB_FINISHED) {
        setRunningJobs((prev) => prev.filter((r) => r.jobId !== data.jobId));
      }

      return true;
    },
    [],
  );

  // seed hydrates the running-jobs list from a server snapshot (e.g. on page
  // load) so a job that is still executing on the backend keeps showing as
  // running across a reload. It merges by jobId and never clobbers jobs the
  // live broadcast feed is already tracking; a later FINISHED broadcast still
  // removes a seeded job because they share the same jobId.
  const seed = useCallback((jobs: RunningProjectJob[]) => {
    if (jobs.length === 0) {
      return;
    }
    setRunningJobs((prev) => {
      const known = new Set(prev.map((r) => r.jobId));
      const additions = jobs.filter((j) => !known.has(j.jobId));
      return additions.length > 0 ? [...additions, ...prev] : prev;
    });
  }, []);

  const clear = useCallback(() => {
    setEntries([]);
    setRunningJobs([]);
  }, []);

  return { entries, runningJobs, ingest, seed, clear };
}
