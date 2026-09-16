package output

import (
	"time"

	"naokiagents/service/core/domain/appvars"
)

// LLMPricingCatalog is the hot, read-only pricing snapshot consumed by
// metering and model-limit checks. Implementations must be concurrency-safe.
type LLMPricingCatalog interface {
	QuoteLLMUsage(input appvars.PriceInput) (appvars.PriceQuote, error)
	ModelLimits(model string, at time.Time) (int, error)
	SupportsVision(model string, at time.Time) bool
	// ModelCapabilities is fail-soft: miss/inactive → empty policy.
	ModelCapabilities(model string, at time.Time) appvars.ModelCapabilities
}
