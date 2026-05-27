import {
  BROADCAST_KIND_REPOSITORY_LINK_CREATED,
  BROADCAST_KIND_REPOSITORY_LINK_DELETED,
  parseBroadcastEnvelope,
  type RepositoryLinkBroadcastData,
} from "@/lib/broadcastEvents";
import { useBroadcastChannel } from "@/lib/useBroadcastChannel";

export type ProjectBroadcastHandler = (
  kind: typeof BROADCAST_KIND_REPOSITORY_LINK_CREATED | typeof BROADCAST_KIND_REPOSITORY_LINK_DELETED,
  data: RepositoryLinkBroadcastData,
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
      const parsed = parseBroadcastEnvelope<RepositoryLinkBroadcastData>(raw, kind);
      if (!parsed) {
        return;
      }
      if (
        kind !== BROADCAST_KIND_REPOSITORY_LINK_CREATED &&
        kind !== BROADCAST_KIND_REPOSITORY_LINK_DELETED
      ) {
        return;
      }
      onBroadcast(kind, parsed.data, parsed.broadcastId);
    },
  });
}
