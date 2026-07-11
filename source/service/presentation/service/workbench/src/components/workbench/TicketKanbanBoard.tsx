import { useCallback, useMemo, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { useNavigate } from "react-router-dom";

import type { TicketSummaryRow } from "@/app/types";
import { cn } from "@/lib/utils";
import { displayAgentic, displaySubStatus } from "@/lib/ticketStateDisplay";
import {
  TICKET_KANBAN_COLUMNS,
  allowedTransitionTargets,
  canTransitionTicket,
  canonicalTicketStatus,
} from "@/lib/ticketWorkflow";

const DRAG_THRESHOLD_PX = 5;

type Props = {
  tickets: TicketSummaryRow[];
  /** Path prefix before `/tickets/:id` */
  ticketBasePath: string;
  pendingTicketIds?: ReadonlySet<string>;
  onTransition: (ticketId: string, targetStatus: string) => void | Promise<void>;
};

type PointerDragSession = {
  ticket: TicketSummaryRow;
  pointerId: number;
  startX: number;
  startY: number;
  offsetX: number;
  offsetY: number;
  width: number;
  active: boolean;
  removeListeners: () => void;
};

type DragOverlay = {
  ticketId: string;
  x: number;
  y: number;
  width: number;
};

function groupByStatus(tickets: TicketSummaryRow[]): Map<string, TicketSummaryRow[]> {
  const groups = new Map<string, TicketSummaryRow[]>();
  for (const status of TICKET_KANBAN_COLUMNS) {
    groups.set(status, []);
  }
  for (const ticket of tickets) {
    const key = canonicalTicketStatus(ticket.status);
    if (!groups.has(key)) {
      groups.set(key, []);
    }
    groups.get(key)!.push(ticket);
  }
  return groups;
}

function ticketShortRef(id: string): string {
  return id.replace(/-/g, "").slice(0, 8);
}

function formatComplexity(value: string): string {
  return value.charAt(0) + value.slice(1).toLowerCase();
}

function columnAtPoint(clientX: number, clientY: number): string | null {
  const target = document.elementFromPoint(clientX, clientY);
  const column = target?.closest("[data-kanban-column]");
  return column?.getAttribute("data-kanban-column") ?? null;
}

function KanbanCardBody({ ticket }: { ticket: TicketSummaryRow }) {
  const sub = displaySubStatus(ticket.status, ticket.subStatus);
  const agentic = displayAgentic(ticket.agentic);
  const complexity = ticket.complexity?.trim();
  const confidence = typeof ticket.confidence === "number" ? ticket.confidence : null;

  return (
    <>
      <div className="wb-kanban-card-top">
        <span className="wb-kanban-card-ref">{ticketShortRef(ticket.id)}</span>
        {ticket.kind === "INTERACTIVE" ? (
          <span className="wb-kanban-chip wb-kanban-chip-accent">SESSION</span>
        ) : null}
      </div>
      <p className="wb-kanban-card-title">{ticket.name}</p>
      <div className="wb-kanban-card-meta">
        {ticket.priority > 0 ? (
          <span className="wb-kanban-chip wb-kanban-chip-priority" data-priority={ticket.priority}>
            P{ticket.priority}
          </span>
        ) : null}
        {sub !== "—" ? <span className="wb-kanban-chip">{sub}</span> : null}
        {agentic !== "—" ? (
          <span className="wb-kanban-chip wb-kanban-chip-accent">{agentic}</span>
        ) : null}
        {complexity ? <span className="wb-kanban-chip">{formatComplexity(complexity)}</span> : null}
        {confidence !== null ? (
          <span className="wb-kanban-chip wb-kanban-chip-muted">{confidence}%</span>
        ) : null}
      </div>
    </>
  );
}

export function TicketKanbanBoard({
  tickets,
  ticketBasePath,
  pendingTicketIds,
  onTransition,
}: Props) {
  const navigate = useNavigate();
  const dragSessionRef = useRef<PointerDragSession | null>(null);
  const suppressClickRef = useRef(false);

  const [draggingId, setDraggingId] = useState<string | null>(null);
  const [dragOverlay, setDragOverlay] = useState<DragOverlay | null>(null);
  const [overColumn, setOverColumn] = useState<string | null>(null);

  const groups = useMemo(() => groupByStatus(tickets), [tickets]);

  const draggingTicket = useMemo(
    () => (draggingId ? tickets.find((t) => t.id === draggingId) : undefined),
    [draggingId, tickets],
  );

  const validDropColumns = useMemo(() => {
    if (!draggingTicket) {
      return new Set<string>();
    }
    const from = canonicalTicketStatus(draggingTicket.status);
    return new Set(allowedTransitionTargets(from, draggingTicket.kind));
  }, [draggingTicket]);

  const extraColumns = useMemo(() => {
    const known = new Set<string>(TICKET_KANBAN_COLUMNS);
    return Array.from(groups.keys()).filter((key) => !known.has(key));
  }, [groups]);

  const columns = [...TICKET_KANBAN_COLUMNS, ...extraColumns];

  const finishDrag = useCallback(
    (clientX: number, clientY: number) => {
      const session = dragSessionRef.current;
      if (!session) {
        return;
      }

      session.removeListeners();
      dragSessionRef.current = null;
      setDragOverlay(null);
      setDraggingId(null);
      setOverColumn(null);

      if (!session.active) {
        return;
      }

      suppressClickRef.current = true;
      window.setTimeout(() => {
        suppressClickRef.current = false;
      }, 0);

      const targetColumn = columnAtPoint(clientX, clientY);
      if (!targetColumn) {
        return;
      }
      const from = canonicalTicketStatus(session.ticket.status);
      const to = canonicalTicketStatus(targetColumn);
      if (canTransitionTicket(from, to, session.ticket.kind)) {
        void onTransition(session.ticket.id, to);
      }
    },
    [onTransition],
  );

  const handlePointerDown = useCallback(
    (e: React.PointerEvent<HTMLElement>, ticket: TicketSummaryRow) => {
      if (pendingTicketIds?.has(ticket.id) || e.button !== 0) {
        return;
      }

      dragSessionRef.current?.removeListeners();

      const rect = e.currentTarget.getBoundingClientRect();
      const pointerId = e.pointerId;

      const onWindowMove = (ev: PointerEvent) => {
        if (ev.pointerId !== pointerId) {
          return;
        }
        const session = dragSessionRef.current;
        if (!session) {
          return;
        }

        if (!session.active) {
          const moved = Math.hypot(ev.clientX - session.startX, ev.clientY - session.startY);
          if (moved < DRAG_THRESHOLD_PX) {
            return;
          }
          session.active = true;
          setDraggingId(session.ticket.id);
        }

        setDragOverlay({
          ticketId: session.ticket.id,
          x: ev.clientX - session.offsetX,
          y: ev.clientY - session.offsetY,
          width: session.width,
        });
        setOverColumn(columnAtPoint(ev.clientX, ev.clientY));
      };

      const onWindowEnd = (ev: PointerEvent) => {
        if (ev.pointerId !== pointerId) {
          return;
        }
        finishDrag(ev.clientX, ev.clientY);
      };

      const removeListeners = () => {
        window.removeEventListener("pointermove", onWindowMove);
        window.removeEventListener("pointerup", onWindowEnd);
        window.removeEventListener("pointercancel", onWindowEnd);
      };

      window.addEventListener("pointermove", onWindowMove);
      window.addEventListener("pointerup", onWindowEnd);
      window.addEventListener("pointercancel", onWindowEnd);

      dragSessionRef.current = {
        ticket,
        pointerId,
        startX: e.clientX,
        startY: e.clientY,
        offsetX: e.clientX - rect.left,
        offsetY: e.clientY - rect.top,
        width: rect.width,
        active: false,
        removeListeners,
      };
    },
    [finishDrag, pendingTicketIds],
  );

  const openTicket = useCallback(
    (ticketId: string) => {
      if (suppressClickRef.current) {
        return;
      }
      const row = tickets.find((t) => t.id === ticketId);
      const segment = row?.kind === "INTERACTIVE" ? "sessions" : "tickets";
      navigate(`${ticketBasePath}/${segment}/${encodeURIComponent(ticketId)}`);
    },
    [navigate, ticketBasePath, tickets],
  );

  const isDragging = draggingId !== null;

  return (
    <div className={cn("wb-kanban-shell", isDragging && "wb-kanban-shell--dragging")}>
      <div className={cn("wb-kanban", isDragging && "wb-kanban--dragging")} role="region" aria-label="Ticket board">
        {columns.map((status) => {
          const items = groups.get(status) ?? [];
          const isOver = overColumn === status;
          const canDrop = Boolean(draggingTicket && validDropColumns.has(status));
          const dropKind =
            isDragging && isOver
              ? canDrop
                ? "valid"
                : "invalid"
              : isDragging && canDrop
                ? "target"
                : null;

          return (
            <div
              key={status}
              className={cn("wb-kanban-col", dropKind && `wb-kanban-col--drop-${dropKind}`)}
              data-kanban-column={status}
            >
              <header className="wb-kanban-col-header">
                <span className="wb-kanban-col-title">{canonicalTicketStatus(status)}</span>
                <span className="wb-kanban-col-count">{items.length}</span>
              </header>
              <ul className="wb-kanban-cards">
                {items.map((ticket) => {
                  const pending = pendingTicketIds?.has(ticket.id) ?? false;
                  const isSource = draggingId === ticket.id;

                  return (
                    <li key={ticket.id}>
                      <article
                        tabIndex={0}
                        role="button"
                        aria-label={`${ticket.name}. Drag to change status, click to open.`}
                        aria-grabbed={isSource}
                        className={cn(
                          "wb-kanban-card",
                          pending && "wb-kanban-card-pending",
                          isSource && "wb-kanban-card-source",
                        )}
                        onPointerDown={(e) => handlePointerDown(e, ticket)}
                        onClick={() => openTicket(ticket.id)}
                        onKeyDown={(e) => {
                          if (e.key === "Enter" || e.key === " ") {
                            e.preventDefault();
                            openTicket(ticket.id);
                          }
                        }}
                      >
                        <div className={cn("wb-kanban-card-inner", isSource && "wb-kanban-card-inner-hidden")}>
                          <KanbanCardBody ticket={ticket} />
                          {pending ? (
                            <span className="wb-kanban-card-saving wb-kanban-card-saving-inline">Saving…</span>
                          ) : null}
                        </div>
                      </article>
                    </li>
                  );
                })}
                {isDragging && isOver && canDrop ? (
                  <li aria-hidden className="wb-kanban-drop-slot" />
                ) : null}
                {items.length === 0 && !(isDragging && isOver && canDrop) ? (
                  <li className="wb-kanban-empty">
                    {isDragging && canDrop ? "Drop to move here" : null}
                  </li>
                ) : null}
              </ul>
            </div>
          );
        })}
      </div>

      {dragOverlay && draggingTicket && typeof document !== "undefined"
        ? createPortal(
            <div
              className="wb-kanban-drag-overlay"
              style={{
                width: dragOverlay.width,
                transform: `translate3d(${dragOverlay.x}px, ${dragOverlay.y}px, 0)`,
              }}
            >
              <article className="wb-kanban-card wb-kanban-card-ghost">
                <KanbanCardBody ticket={draggingTicket} />
              </article>
            </div>,
            document.body,
          )
        : null}
    </div>
  );
}
