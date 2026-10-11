package billing

// Feature is one of the entitlement dimensions. The set is closed.
type Feature string

const (
	FeatureSeats                      Feature = "seats"
	FeatureProjects                   Feature = "projects"
	FeatureRepositories               Feature = "repositories"
	FeatureTickets                    Feature = "tickets"
	FeatureThreadsPerTicket           Feature = "threads_per_ticket"
	FeatureMCPServers                 Feature = "mcp_servers"
	FeatureCustomLLMKeys              Feature = "custom_llm_keys"
	FeaturePreviewConcurrentVCPU      Feature = "preview_concurrent_vcpu"
	FeaturePreviewConcurrentMemoryMiB Feature = "preview_concurrent_memory_mib"
	FeaturePreviewVCPUHoursMonth      Feature = "preview_vcpu_hours_month"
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
		FeaturePreviewConcurrentVCPU,
		FeaturePreviewConcurrentMemoryMiB,
		FeaturePreviewVCPUHoursMonth,
	}
}

// IsValid reports whether f is one of the six known features.
func (f Feature) IsValid() bool {
	switch f {
	case FeatureSeats, FeatureProjects, FeatureRepositories, FeatureTickets, FeatureThreadsPerTicket, FeatureMCPServers, FeatureCustomLLMKeys,
		FeaturePreviewConcurrentVCPU, FeaturePreviewConcurrentMemoryMiB, FeaturePreviewVCPUHoursMonth:
		return true
	}
	return false
}

func (f Feature) String() string { return string(f) }

// IsPreviewResource reports the preview compute caps. They are enforced when a
// preview boots (and by the monthly sweep), never as a gate on chat turns.
func (f Feature) IsPreviewResource() bool {
	switch f {
	case FeaturePreviewConcurrentVCPU, FeaturePreviewConcurrentMemoryMiB, FeaturePreviewVCPUHoursMonth:
		return true
	}
	return false
}
