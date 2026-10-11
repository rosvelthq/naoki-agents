package billing

import (
	"encoding/json"
	"fmt"
)

// Limits holds the entitlement dimensions for a package or effective snapshot.
type Limits struct {
	Seats                      Limit
	Projects                   Limit
	Repositories               Limit
	Tickets                    Limit
	ThreadsPerTicket           Limit
	MCPServers                 Limit
	CustomLLMKeys              Limit
	PreviewConcurrentVCPU      Limit
	PreviewConcurrentMemoryMiB Limit
	PreviewVCPUHoursMonth      Limit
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
	case FeatureCustomLLMKeys:
		return l.CustomLLMKeys, nil
	case FeaturePreviewConcurrentVCPU:
		return l.PreviewConcurrentVCPU, nil
	case FeaturePreviewConcurrentMemoryMiB:
		return l.PreviewConcurrentMemoryMiB, nil
	case FeaturePreviewVCPUHoursMonth:
		return l.PreviewVCPUHoursMonth, nil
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
	case FeatureCustomLLMKeys:
		l.CustomLLMKeys = limit
	case FeaturePreviewConcurrentVCPU:
		l.PreviewConcurrentVCPU = limit
	case FeaturePreviewConcurrentMemoryMiB:
		l.PreviewConcurrentMemoryMiB = limit
	case FeaturePreviewVCPUHoursMonth:
		l.PreviewVCPUHoursMonth = limit
	default:
		return fmt.Errorf("%w: unknown feature %q", ErrInvalidEntitlement, feature)
	}
	return nil
}

type limitsJSON struct {
	Seats                      Limit `json:"seats"`
	Projects                   Limit `json:"projects"`
	Repositories               Limit `json:"repositories"`
	Tickets                    Limit `json:"tickets"`
	ThreadsPerTicket           Limit `json:"threads_per_ticket"`
	MCPServers                 Limit `json:"mcp_servers"`
	CustomLLMKeys              Limit `json:"custom_llm_keys"`
	PreviewConcurrentVCPU      Limit `json:"preview_concurrent_vcpu"`
	PreviewConcurrentMemoryMiB Limit `json:"preview_concurrent_memory_mib"`
	PreviewVCPUHoursMonth      Limit `json:"preview_vcpu_hours_month"`
}

func (l Limits) MarshalJSON() ([]byte, error) {
	return json.Marshal(limitsJSON(l))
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
	// Preview resource limits were introduced after the original catalog. An
	// operator-owned plan that has not yet been migrated remains unlimited rather
	// than accidentally becoming a zero-resource plan.
	if _, ok := raw[string(FeaturePreviewConcurrentVCPU)]; !ok {
		parsed.PreviewConcurrentVCPU = Unlimited()
	}
	if _, ok := raw[string(FeaturePreviewConcurrentMemoryMiB)]; !ok {
		parsed.PreviewConcurrentMemoryMiB = Unlimited()
	}
	if _, ok := raw[string(FeaturePreviewVCPUHoursMonth)]; !ok {
		parsed.PreviewVCPUHoursMonth = Unlimited()
	}
	*l = Limits(parsed)
	return nil
}
