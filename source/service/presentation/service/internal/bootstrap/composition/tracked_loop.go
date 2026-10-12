package composition

import (
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	agentloophatsu "naokiagents/service/core/application/services/agentloop/engines/hatsu"
	"naokiagents/service/core/ports/output"
)

// newTrackedAgentLoop builds a hatsu engine with mandatory LLM usage metering.
func newTrackedAgentLoop(cfg agentloophatsu.Config, logger output.Logger, usage output.LLMUsageRepository, pricing output.LLMPricingCatalog, limits agentloopsvc.MonthlyLimitChecker) agentloopsvc.AgentLoop {
	return agentloopsvc.MonthlyLimit(agentloopsvc.TrackUsage(agentloophatsu.New(cfg, logger), usage, pricing, logger), limits)
}
