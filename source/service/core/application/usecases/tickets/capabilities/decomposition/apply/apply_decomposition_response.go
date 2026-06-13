package apply

import (
	"naokiagents/service/core/application/interfaces"
	decompjoboutcome "naokiagents/service/core/application/usecases/tickets/capabilities/decomposition/library/joboutcome"
)

// MaxDecompositionDepth caps ancestor decompositions before refusal.
const MaxDecompositionDepth = 2

// DepthExceededNote is re-exported for audit rows and tests.
const DepthExceededNote = decompjoboutcome.DepthExceededNote

// Response is the apply outcome.
type Response struct {
	interfaces.UseCaseBaseResponse
	DecompositionID string
	ChildTicketIDs  []string
	EnqueuedJobIDs  []string
	DepthExceeded   bool
}
