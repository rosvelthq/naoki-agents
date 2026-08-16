package billing

import (
	"encoding/json"
	"fmt"
)

// Limits holds the six entitlement dimensions for a package or effective snapshot.
type Limits struct {
	Seats            Limit
	Projects         Limit
	Repositories     Limit
	Tickets          Limit
	ThreadsPerTicket Limit
	MCPServers       Limit
}

// For returns the limit for feature.
func (l Limits) For(feature Feature) (Limit, error) {
	switch feature {
	case FeatureSeats:
		return l.Seats, nil
	case FeatureProjects:
		return l.Projects, nil
	case FeatureRepositories:
		return l.Repositories, nil
	case FeatureTickets:
		return l.Tickets, nil
	case FeatureThreadsPerTicket:
		return l.ThreadsPerTicket, nil
	case FeatureMCPServers:
		return l.MCPServers, nil
	default:
		return Limit{}, fmt.Errorf("%w: unknown feature %q", ErrInvalidEntitlement, feature)
	}
}

// Merge replaces dimensions present in overrides. Unknown keys fail.
func (l Limits) Merge(overrides map[Feature]Limit) (Limits, error) {
	out := l
	for feature, limit := range overrides {
		if err := out.set(feature, limit); err != nil {
			return Limits{}, err
		}
	}
	return out, nil
}

func (l *Limits) set(feature Feature, limit Limit) error {
	switch feature {
	case FeatureSeats:
		l.Seats = limit
	case FeatureProjects:
		l.Projects = limit
	case FeatureRepositories:
		l.Repositories = limit
	case FeatureTickets:
		l.Tickets = limit
	case FeatureThreadsPerTicket:
		l.ThreadsPerTicket = limit
	case FeatureMCPServers:
		l.MCPServers = limit
	default:
		return fmt.Errorf("%w: unknown feature %q", ErrInvalidEntitlement, feature)
	}
	return nil
}

type limitsJSON struct {
	Seats            Limit `json:"seats"`
	Projects         Limit `json:"projects"`
	Repositories     Limit `json:"repositories"`
	Tickets          Limit `json:"tickets"`
	ThreadsPerTicket Limit `json:"threads_per_ticket"`
	MCPServers       Limit `json:"mcp_servers"`
}

func (l Limits) MarshalJSON() ([]byte, error) {
	return json.Marshal(limitsJSON{
		Seats:            l.Seats,
		Projects:         l.Projects,
		Repositories:     l.Repositories,
		Tickets:          l.Tickets,
		ThreadsPerTicket: l.ThreadsPerTicket,
		MCPServers:       l.MCPServers,
	})
}

func (l *Limits) UnmarshalJSON(data []byte) error {
	if l == nil {
		return fmt.Errorf("%w: nil limits", ErrInvalidEntitlement)
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("%w: limits must be a JSON object", ErrInvalidEntitlement)
	}
	var parsed limitsJSON
	if err := json.Unmarshal(data, &parsed); err != nil {
		return err
	}
	for key := range raw {
		if !Feature(key).IsValid() {
			return fmt.Errorf("%w: unknown feature %q", ErrInvalidEntitlement, key)
		}
	}
	*l = Limits{
		Seats:            parsed.Seats,
		Projects:         parsed.Projects,
		Repositories:     parsed.Repositories,
		Tickets:          parsed.Tickets,
		ThreadsPerTicket: parsed.ThreadsPerTicket,
		MCPServers:       parsed.MCPServers,
	}
	return nil
}
