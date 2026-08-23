package turngate

import "context"

func (s *service) Begin(parent context.Context, ticketID string) (ctx context.Context, end func()) {
	if s == nil {
		return parent, func() {}
	}
	ctx, cancel := context.WithCancel(parent)
	s.mu.Lock()
	if prev, ok := s.turns[ticketID]; ok {
		prev.cancel()
	}
	s.seq++
	seq := s.seq
	s.turns[ticketID] = turnEntry{cancel: cancel, seq: seq}
	s.mu.Unlock()
	return ctx, func() {
		s.mu.Lock()
		if cur, ok := s.turns[ticketID]; ok && cur.seq == seq {
			delete(s.turns, ticketID)
		}
		s.mu.Unlock()
		cancel()
	}
}
