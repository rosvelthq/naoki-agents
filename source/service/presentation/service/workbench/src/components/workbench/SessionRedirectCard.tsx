import { useEffect } from "react";

import { WbButton } from "@/components/workbench/WbButton";
import type { SessionRedirectCard as SessionRedirectCardModel } from "@/lib/chatCards";

type Props = {
  card: SessionRedirectCardModel;
  onOpen: (projectId: string, trackerId: string, ticketId: string) => void;
};

/**
 * SessionRedirectCard drops the user straight into the interactive session the
 * assistant just created (one-shot build). It navigates automatically on mount
 * and also offers a manual button as a fallback.
 */
export function SessionRedirectCard({ card, onOpen }: Props) {
  useEffect(() => {
    onOpen(card.projectId, card.trackerId, card.ticketId);
  }, [card.projectId, card.trackerId, card.ticketId, onOpen]);

  return (
    <div className="wb-chat-canvas wb-chat-canvas-done" role="group" aria-label="Session ready">
      <p className="wb-chat-canvas-done-title">
        {card.name ? `${card.name} is ready` : "Your session is ready"}
      </p>
      <p className="wb-chat-canvas-desc">
        Opening your live session so you can iterate on it.
      </p>
      <div className="wb-chat-canvas-actions">
        <WbButton
          type="button"
          variant="primary"
          onClick={() => onOpen(card.projectId, card.trackerId, card.ticketId)}
        >
          Open session
        </WbButton>
      </div>
    </div>
  );
}
