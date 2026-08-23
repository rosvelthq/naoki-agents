package turngate

func (s *service) Active(ticketID string) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.turns[ticketID]
	return ok
}
