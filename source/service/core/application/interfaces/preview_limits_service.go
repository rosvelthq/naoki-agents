package interfaces

import "context"

// PreviewUsage is the resource usage shown with preview entitlements.
// CPU is in millicores so fractional NAOKIFILE requests add up exactly.
type PreviewUsage struct {
	ConcurrentCPUMillis int64
	ConcurrentMemoryMiB int64
	VCPUSeconds         float64
}

// PreviewLimitsService admits preview boots by reserved resources and stops
// previews of orgs over their monthly compute after a grace period.
type PreviewLimitsService interface {
	// CheckBoot runs once the boot's resources are resolved; environmentID is
	// the environment being booted, left out of the concurrent sum.
	CheckBoot(ctx context.Context, organizationID, environmentID string, cpuMillis, memoryMiB int) error
	Usage(ctx context.Context, organizationID string) (PreviewUsage, error)
	// Sweep runs on the reaper tick across every org with running previews.
	Sweep(ctx context.Context) error
}
