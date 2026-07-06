package ticketeventappend

import (
	"context"
	"fmt"
	"time"

	"naokiagents/service/core/application/interfaces"
	broadcastutil "naokiagents/service/core/application/library/broadcast"
	"naokiagents/service/core/domain/ticketevent"
)

func (s *service) Append(ctx context.Context, requests ...interfaces.TicketEventAppendRequest) ([]string, error) {
	if s.events == nil {
		return nil, fmt.Errorf("ticket event append: repository unavailable")
	}
	if len(requests) == 0 {
		return nil, fmt.Errorf("ticket event append: no requests")
	}

	out := make([]string, 0, len(requests))
	for _, req := range requests {
		if req == nil {
			return nil, fmt.Errorf("ticket event append: nil request")
		}
		ticketID := req.RequestTicketID()
		if ticketID == "" {
			return nil, fmt.Errorf("ticket event append: empty ticket id for %T", req)
		}
		payload, err := req.PayloadBytes()
		if err != nil {
			return nil, fmt.Errorf("ticket event append: marshal %T payload: %w", req, err)
		}
		ev := ticketevent.Event{
			TicketID: ticketID,
			JobID:    req.RequestJobID(),
			Kind:     req.Kind(),
			Status:   req.RequestStatus(),
			Payload:  payload,
		}
		id, err := s.events.Append(ctx, ev)
		if err != nil {
			return nil, fmt.Errorf("ticket event append: persist %s: %w", req.Kind(), err)
		}
		out = append(out, id)
		if s.broadcast != nil {
			_ = s.broadcast.Publish(ctx, broadcastutil.TicketEventAppended{
				TicketID:       ticketID,
				AppendRecordID: id,
				EventKind:      string(ev.Kind),
				Status:         string(ev.Status),
				JobID:          ev.JobID,
				CreatedAt:      time.Now().UTC().Format(time.RFC3339Nano),
				Payload:        payload,
			})
		}
	}
	return out, nil
}
