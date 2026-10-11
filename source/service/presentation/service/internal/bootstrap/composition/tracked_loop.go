package composition

import (
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	domainlog "naokiagents/service/core/domain/log"
	"naokiagents/service/core/ports/output"
	"naokiagents/services/agentruntime"
	agentloophatsu "naokiagents/services/agentruntime/hatsu"
)

// newTrackedAgentLoop builds a hatsu engine with mandatory LLM usage metering.
func newTrackedAgentLoop(cfg agentloophatsu.Config, logger output.Logger, usage output.LLMUsageRepository, pricing output.LLMPricingCatalog) agentloopsvc.AgentLoop {
	traits := agentloopsvc.NaokiToolTraits()
	cfg.ReadOnlyTools = traits.ReadOnlyTools
	cfg.ProductiveTools = traits.ProductiveTools
	cfg.ProductivePathArgs = traits.ProductivePathArgs
	cfg.PinnedTool = traits.PinnedTool
	return agentloopsvc.TrackUsage(agentloophatsu.New(cfg, outputLogger{logger}), usage, pricing, logger)
}

type outputLogger struct{ inner output.Logger }

func (l outputLogger) Warn(msg string, kv ...any) {
	if l.inner != nil {
		l.inner.Log(domainlog.NewWarn(msg, domainlog.Fields(kv...)))
	}
}
func (l outputLogger) Error(msg string, kv ...any) {
	if l.inner != nil {
		l.inner.Log(domainlog.NewError(msg, domainlog.Fields(kv...)))
	}
}

var _ agentruntime.Logger = outputLogger{}
