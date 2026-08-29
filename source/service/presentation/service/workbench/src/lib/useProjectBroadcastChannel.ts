import {
  BROADCAST_KIND_PROJECT_JOB_CLAIMED,
  BROADCAST_KIND_PROJECT_JOB_FINISHED,
  BROADCAST_KIND_REPOSITORY_LINK_CREATED,
  BROADCAST_KIND_REPOSITORY_LINK_DELETED,
  parseBroadcastEnvelope,
  type RepositoryLinkBroadcastData,
} from "@/lib/broadcastEvents";
import { useBroadcastChannel } from "@/lib/useBroadcastChannel";

export type ProjectBroadcastKind =
  | typeof BROADCAST_KIND_REPOSITORY_LINK_CREATED
  | typeof BROADCAST_KIND_REPOSITORY_LINK_DELETED
  | typeof BROADCAST_KIND_PROJECT_JOB_CLAIMED
  | typeof BROADCAST_KIND_PROJECT_JOB_FINISHED;

export type ProjectBroadcastHandler = (
  kind: ProjectBroadcastKind,
  data: RepositoryLinkBroadcastData | null,
  broadcastId: string,
) => void;

export type UseProjectBroadcastChannelOptions = {
  projectId: string;
  accessToken: string;
  enabled?: boolean;
  onBroadcast: ProjectBroadcastHandler;
};

const PROJECT_BROADCAST_KINDS = [
  BROADCAST_KIND_REPOSITORY_LINK_CREATED,
  BROADCAST_KIND_REPOSITORY_LINK_DELETED,
  BROADCAST_KIND_PROJECT_JOB_CLAIMED,
  BROADCAST_KIND_PROJECT_JOB_FINISHED,
] as const;

export function useProjectBroadcastChannel({
  projectId,
  accessToken,
  enabled = true,
  onBroadcast,
}: UseProjectBroadcastChannelOptions): void {
  useBroadcastChannel({
    channelName: `project:${projectId.trim()}`,
    accessToken,
    enabled,
    kinds: PROJECT_BROADCAST_KINDS,
    onBroadcast: (kind, raw) => {
      if (
        kind === BROADCAST_KIND_REPOSITORY_LINK_CREATED ||
        kind === BROADCAST_KIND_REPOSITORY_LINK_DELETED
      ) {
        const parsed = parseBroadcastEnvelope<RepositoryLinkBroadcastData>(raw, kind);
        if (!parsed) {
          return;
        }
        onBroadcast(kind, parsed.data, parsed.broadcastId);
        return;
      }
      if (kind === BROADCAST_KIND_PROJECT_JOB_CLAIMED || kind === BROADCAST_KIND_PROJECT_JOB_FINISHED) {
        onBroadcast(kind, null, "");
      }
    },
  });
}
