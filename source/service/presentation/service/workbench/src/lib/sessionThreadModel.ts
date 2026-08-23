import type { SessionThreadItem } from "@/lib/sessionContent";
import type { SessionInboundItem } from "@/lib/sessionInbound";

/**
 * Live-turn paint split:
 * - `beforeStream`: items frozen at turn start (baseline ids only).
 * - `claimedUsers`: USER rows published mid-turn (inbound claim) — render *after*
 *   sealed/live stream so they never jump above content already on screen.
 * Mid-turn assistant/tool rows stay out of `items` paint (SSE stream owns them).
 */
export function splitItemsForLiveTurn(
  items: SessionThreadItem[],
  baselineIds: Set<string> | null,
): { beforeStream: SessionThreadItem[]; claimedUsers: SessionThreadItem[] } {
  if (!baselineIds) {
    return { beforeStream: items, claimedUsers: [] };
  }
  const beforeStream: SessionThreadItem[] = [];
  const claimedUsers: SessionThreadItem[] = [];
  for (const item of items) {
    if (baselineIds.has(item.id)) {
      beforeStream.push(item);
      continue;
    }
    if (item.type === "prose" && item.role === "user") {
      claimedUsers.push(item);
    }
  }
  return { beforeStream, claimedUsers };
}

/** Flat list for tests/helpers; live paint uses splitItemsForLiveTurn. */
export function filterItemsForLiveTurn(
  items: SessionThreadItem[],
  baselineIds: Set<string> | null,
): SessionThreadItem[] {
  const { beforeStream, claimedUsers } = splitItemsForLiveTurn(items, baselineIds);
  return [...beforeStream, ...claimedUsers];
}

function paintRank(item: SessionThreadItem): number {
  // Same published_at: speak → tools → tool_result (matches live: talk, then execute).
  switch (item.type) {
    case "prose":
      return 0;
    case "assistant_tools":
      return 1;
    case "tool_result":
      return 2;
    default:
      return 3;
  }
}

/** Agent reading order: published_at only (nulls last), then speak-before-tools, then id. */
export function sortByPublishedAt(items: SessionThreadItem[]): SessionThreadItem[] {
  return [...items].sort((a, b) => {
    const ta = a.publishedAt;
    const tb = b.publishedAt;
    if (ta && tb && ta !== tb) {
      return ta.localeCompare(tb);
    }
    if (ta && !tb) {
      return -1;
    }
    if (!ta && tb) {
      return 1;
    }
    const ra = paintRank(a);
    const rb = paintRank(b);
    if (ra !== rb) {
      return ra - rb;
    }
    return a.id.localeCompare(b.id);
  });
}

export function patchMessagePublishedAt(
  items: SessionThreadItem[],
  messageId: string,
  publishedAt: string,
): SessionThreadItem[] {
  if (!messageId || !publishedAt) {
    return items;
  }
  let changed = false;
  const next = items.map((item) => {
    if (item.id !== messageId) {
      return item;
    }
    if (item.publishedAt === publishedAt) {
      return item;
    }
    changed = true;
    return { ...item, publishedAt };
  });
  return changed ? sortByPublishedAt(next) : items;
}

export function inboundDeliveryLabel(delivery: string): string {
  return delivery === "next_iteration" ? "next iteration" : "after turn";
}

export function inboundStateLabel(row: SessionInboundItem): string {
  return row.delivery === "next_iteration" ? "armed · next iteration" : "queued · after turn";
}
