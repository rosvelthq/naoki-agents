package llmcapabilities

import (
	"time"

	"naokiagents/service/core/application/interfaces"
	"naokiagents/service/core/ports/output"
)

var _ interfaces.LLMCapabilitiesService = (*Service)(nil)

type Service struct {
	catalog output.LLMPricingCatalog
}

func NewService(catalog output.LLMPricingCatalog) *Service {
	return &Service{catalog: catalog}
}

func (s *Service) SupportsVision(model string, at time.Time) bool {
	if s == nil || s.catalog == nil {
		return false
	}
	return s.catalog.SupportsVision(model, at)
}
