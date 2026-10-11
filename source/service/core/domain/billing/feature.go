package billing

// Feature is one of the entitlement dimensions. The set is closed.
type Feature string

const (
	FeatureSeats            Feature = "seats"
	FeatureProjects         Feature = "projects"
	FeatureRepositories     Feature = "repositories"
	FeatureTickets          Feature = "tickets"
	FeatureThreadsPerTicket Feature = "threads_per_ticket"
	FeatureMCPServers       Feature = "mcp_servers"
	FeatureCustomLLMKeys    Feature = "custom_llm_keys"
)

// AllFeatures returns the known keys in catalog order.
func AllFeatures() []Feature {
	return []Feature{
		FeatureSeats,
		FeatureProjects,
		FeatureRepositories,
		FeatureTickets,
		FeatureThreadsPerTicket,
		FeatureMCPServers,
		FeatureCustomLLMKeys,
	}
}

// IsValid reports whether f is one of the six known features.
func (f Feature) IsValid() bool {
	switch f {
	case FeatureSeats, FeatureProjects, FeatureRepositories, FeatureTickets, FeatureThreadsPerTicket, FeatureMCPServers, FeatureCustomLLMKeys:
		return true
	}
	return false
}

func (f Feature) String() string { return string(f) }
