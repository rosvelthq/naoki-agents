package composition

import (
	agentloopsvc "naokiagents/service/core/application/services/agentloop"
	agentloophatsu "naokiagents/service/core/application/services/agentloop/engines/hatsu"
	"naokiagents/service/core/ports/output"
)

// newTrackedAgentLoop builds a hatsu engine with mandatory LLM usage metering
// and, when a trace store is configured, exchange traceability.
//
// Either nesting order works, and that is a property worth naming rather than
// luck: both decorators forward RunEvents by copying the struct whole, so
// neither can swallow a callback the other installed. Each of them has a test
// that pins that, because the order-independence lives there and not here — the
// day one of them goes back to enumerating the fields it forwards, this
// composition breaks silently and that test is what catches it.
//
// A nil tracer returns the metered loop untouched, which is what "tracing off"
// means here: no wrapper, no callback, no payload ever assembled.
func newTrackedAgentLoop(
	cfg agentloophatsu.Config,
	logger output.Logger,
	usage output.LLMUsageRepository,
	pricing output.LLMPricingCatalog,
	tracer output.LLMExchangeRecorder,
) agentloopsvc.AgentLoop {
	metered := agentloopsvc.TrackUsage(agentloophatsu.New(cfg, logger), usage, pricing, logger)
	return agentloopsvc.TraceExchanges(metered, tracer, logger)
}
