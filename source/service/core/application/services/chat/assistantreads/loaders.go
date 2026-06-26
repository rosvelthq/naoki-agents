package assistantreads

import "naokiagents/service/core/application/library/ticketcontext"

// loaders builds ticketcontext.Repos for internal loader calls (LIMIT-REPOS).
// Assistant chat wires explicit ports; this shim exists until ticketcontext accepts discrete ports.
func (s *service) loaders() ticketcontext.Repos {
	return ticketcontext.Repos{
		Tickets:  s.tickets,
		Trackers: s.trackers,
		Projects: s.projects,
		Events:   s.events,
		Log:      s.log,
	}
}
