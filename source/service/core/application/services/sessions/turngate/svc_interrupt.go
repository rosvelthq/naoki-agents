package turngate

func (s *service) Interrupt(ticketID string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	entry, ok := s.turns[ticketID]
	s.mu.Unlock()
	if !ok || entry.cancel == nil {
		return false
	}
	entry.cancel()
	return true
}
