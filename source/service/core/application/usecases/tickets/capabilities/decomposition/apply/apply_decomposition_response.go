package apply

import (
	"naokiagents/service/core/application/interfaces"
	decompjoboutcome "naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/library/joboutcome"
)

// MaxDecompositionDepth caps ancestor decompositions before execution fallback.
// 1 = only root tickets may split; children of a decomposed ticket execute as units.
const MaxDecompositionDepth = 1

// DepthExceededNote is re-exported for audit rows and tests.
const DepthExceededNote = decompjoboutcome.DepthExceededNote

// ExecuteAsUnitNote is recorded when the LLM returns no children.
const ExecuteAsUnitNote = decompjoboutcome.ExecuteAsUnitNote

// Response is the apply outcome.
type Response struct {
	interfaces.UseCaseBaseResponse
	DecompositionID   string
	ChildTicketIDs    []string
	EnqueuedJobIDs    []string
	DepthExceeded     bool
	FallbackExecution bool
}
